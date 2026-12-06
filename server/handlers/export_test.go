package handlers_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// readZip 把导出响应体解成「文件名 → 内容」，便于逐项断言归档结构。
func readZip(t *testing.T, body []byte) map[string][]byte {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		t.Fatalf("解 zip 失败: %v", err)
	}
	files := map[string][]byte{}
	for _, file := range reader.File {
		handle, err := file.Open()
		if err != nil {
			t.Fatalf("打开 zip 内文件 %s 失败: %v", file.Name, err)
		}
		data, err := io.ReadAll(handle)
		handle.Close()
		if err != nil {
			t.Fatalf("读取 zip 内文件 %s 失败: %v", file.Name, err)
		}
		files[file.Name] = data
	}
	return files
}

func mustPrefix(files map[string][]byte, prefix string) []string {
	names := make([]string, 0)
	for name := range files {
		if strings.HasPrefix(name, prefix) {
			names = append(names, name)
		}
	}
	return names
}

// TestExportFullArchive 覆盖「导出不再是假全站备份」：
// 所有内容型 kind + 策展 + 项目 + 媒体清单 + manifest 都要在包里，条数与库一致，非 staff 403。
func TestExportFullArchive(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "expowner")
	adminToken := s.promoteAdmin(t, ownerToken, "expwriter")
	readerToken, _ := s.register(t, "expreaDer")

	create := func(token string, payload map[string]any) {
		t.Helper()
		if status, out := s.do(t, "POST", "/api/docs", token, payload); status != http.StatusCreated {
			t.Fatalf("创建内容失败: %d %v", status, out)
		}
	}
	// 五类内容各至少一条，带上分类与标签，验证 frontmatter 一并写出。
	create(adminToken, map[string]any{
		"kind": "article", "title": "归档文章", "abstract": "摘要", "content": "文章正文",
		"status": "published", "tags": []string{"go", "备份"},
	})
	create(adminToken, map[string]any{
		"kind": "doc", "title": "归档文档", "content": "文档正文", "status": "published",
	})
	create(adminToken, map[string]any{
		"kind": "faq", "title": "如何部署？", "content": "跑 docker compose 即可。", "status": "published",
	})
	create(adminToken, map[string]any{
		"kind": "reading", "title": "《置身事内》", "content": "好书", "status": "published",
		"tags": []string{"type:book"},
	})
	create(adminToken, map[string]any{
		"kind": "report", "title": "2026 年 12 月报告", "content": "月报正文", "status": "published",
	})

	// 策展：官方公开合集，引用刚建的文章。
	_, articleList := s.do(t, "GET", "/api/admin/docs?kind=article", adminToken, nil)
	articleID := uint(number(list(articleList, "items")[0].(map[string]any)["id"]))
	status, created := s.do(t, "POST", "/api/collections", adminToken, map[string]any{
		"title": "备份精选", "official": true, "visibility": "public",
		"items": []map[string]any{{"kind": "article", "id": articleID, "note": "必读"}},
	})
	if status != http.StatusCreated {
		t.Fatalf("建策展失败: %d %v", status, created)
	}

	// 项目：一条可见项目。
	if status, out := s.do(t, "POST", "/api/admin/projects", adminToken, map[string]any{
		"title": "Folio", "summary": "个人站点", "visible": true,
	}); status != http.StatusCreated && status != http.StatusOK {
		t.Fatalf("建项目失败: %d %v", status, out)
	}

	// 媒体：直接落库一条资产（上传文件需要 multipart，这里只验清单口径）。
	asset := struct {
		AssetType string
		Title     string
		FileURL   string
		Path      string
		MIMEType  string
		Size      int64
		Status    string
	}{"image", "封面原图", "/uploads/abc.png", "2026/12/abc.png", "image/png", 2048, "published"}
	if err := s.api.DB.Exec(
		"INSERT INTO media_assets (created_at, updated_at, asset_type, title, file_url, path, mime_type, size, status) VALUES (datetime('now'), datetime('now'), ?, ?, ?, ?, ?, ?, ?)",
		asset.AssetType, asset.Title, asset.FileURL, asset.Path, asset.MIMEType, asset.Size, asset.Status,
	).Error; err != nil {
		t.Fatalf("插入媒体资产失败: %v", err)
	}

	// 普通读者 403。
	if status, _, _ := s.raw(t, "GET", "/api/admin/export", readerToken); status != http.StatusForbidden {
		t.Fatalf("读者导出应 403, 实际 %d", status)
	}

	code, headers, body := s.raw(t, "GET", "/api/admin/export", adminToken)
	if code != http.StatusOK {
		t.Fatalf("导出应 200, 实际 %d %s", code, body)
	}
	if !strings.Contains(headers.Get("Content-Type"), "application/zip") {
		t.Fatalf("Content-Type 应为 zip, 实际 %s", headers.Get("Content-Type"))
	}
	if !strings.Contains(headers.Get("Content-Disposition"), "folio-export-") {
		t.Fatalf("Content-Disposition 丢失: %s", headers.Get("Content-Disposition"))
	}

	files := readZip(t, []byte(body))

	// 目录齐全：五类内容 + 策展。
	for _, prefix := range []string{"articles/", "docs/", "faq/", "reading/", "reports/", "collections/"} {
		if names := mustPrefix(files, prefix); len(names) == 0 {
			t.Fatalf("归档缺少 %s 目录，实有文件: %v", prefix, mapKeys(files))
		}
	}
	for _, name := range []string{"projects.json", "manifest.json", "media_manifest.json", "README.md"} {
		if _, ok := files[name]; !ok {
			t.Fatalf("归档缺少 %s，实有文件: %v", name, mapKeys(files))
		}
	}

	// frontmatter 带分类与标签。
	articleName := mustPrefix(files, "articles/")[0]
	articleMD := string(files[articleName])
	if !strings.Contains(articleMD, "kind: article") || !strings.Contains(articleMD, "tags:") {
		t.Fatalf("文章 frontmatter 缺 kind/tags: %s", articleMD)
	}
	if !strings.Contains(articleMD, `"go"`) || !strings.Contains(articleMD, `"备份"`) {
		t.Fatalf("文章 frontmatter 应写入标签: %s", articleMD)
	}
	if !strings.Contains(articleMD, "文章正文") {
		t.Fatalf("文章正文缺失: %s", articleMD)
	}

	// manifest：条数与库一致，schema 版本存在。
	var manifest struct {
		Site          string         `json:"site"`
		SchemaVersion int            `json:"schemaVersion"`
		Counts        map[string]int `json:"counts"`
		TotalContent  int            `json:"totalContent"`
		Collections   int            `json:"collections"`
		Projects      int            `json:"projects"`
		Media         int            `json:"media"`
	}
	if err := json.Unmarshal(files["manifest.json"], &manifest); err != nil {
		t.Fatalf("manifest.json 解析失败: %v", err)
	}
	if manifest.SchemaVersion != 1 {
		t.Fatalf("manifest schemaVersion 应为 1, 实际 %d", manifest.SchemaVersion)
	}
	if manifest.Site == "" {
		t.Fatalf("manifest 应带站点名")
	}
	wantCounts := map[string]int{"article": 1, "doc": 1, "faq": 1, "reading": 1, "report": 1}
	for kind, want := range wantCounts {
		if manifest.Counts[kind] != want {
			t.Fatalf("manifest 中 %s 条数应为 %d, 实际 %d (%v)", kind, want, manifest.Counts[kind], manifest.Counts)
		}
	}
	if manifest.TotalContent != 5 {
		t.Fatalf("manifest totalContent 应为 5, 实际 %d", manifest.TotalContent)
	}
	if manifest.Collections != 1 || manifest.Projects != 1 || manifest.Media != 1 {
		t.Fatalf("manifest 策展/项目/媒体条数不正确: %+v", manifest)
	}
	// 目录内实际文件数应与 manifest 一致（不靠猜）。
	if got := len(mustPrefix(files, "articles/")); got != manifest.Counts["article"] {
		t.Fatalf("articles 目录文件数 %d 与 manifest %d 不一致", got, manifest.Counts["article"])
	}
	if got := len(mustPrefix(files, "collections/")); got != manifest.Collections {
		t.Fatalf("collections 文件数 %d 与 manifest %d 不一致", got, manifest.Collections)
	}

	// 策展含 items。
	collectionName := mustPrefix(files, "collections/")[0]
	var collection struct {
		Title string `json:"title"`
		Items []struct {
			Kind string `json:"kind"`
			ID   uint   `json:"id"`
			Note string `json:"note"`
		} `json:"items"`
	}
	if err := json.Unmarshal(files[collectionName], &collection); err != nil {
		t.Fatalf("策展 JSON 解析失败: %v", err)
	}
	if collection.Title != "备份精选" || len(collection.Items) != 1 || collection.Items[0].Note != "必读" {
		t.Fatalf("策展内容不正确: %+v", collection)
	}

	// 项目 JSON。
	var projects []struct {
		Title string `json:"title"`
	}
	if err := json.Unmarshal(files["projects.json"], &projects); err != nil {
		t.Fatalf("projects.json 解析失败: %v", err)
	}
	if len(projects) != 1 || projects[0].Title != "Folio" {
		t.Fatalf("项目导出不正确: %+v", projects)
	}

	// 媒体清单：条目字段齐全，且 README 明说二进制没打进包。
	var media struct {
		Note  string `json:"note"`
		Count int    `json:"count"`
		Items []struct {
			ID    uint   `json:"id"`
			Type  string `json:"type"`
			Title string `json:"title"`
			URL   string `json:"url"`
			Key   string `json:"key"`
			Size  int64  `json:"size"`
		} `json:"items"`
	}
	if err := json.Unmarshal(files["media_manifest.json"], &media); err != nil {
		t.Fatalf("media_manifest.json 解析失败: %v", err)
	}
	if media.Count != 1 || len(media.Items) != 1 {
		t.Fatalf("媒体清单应 1 条, 实际 %+v", media)
	}
	item := media.Items[0]
	if item.Type != "image" || item.Title != "封面原图" || item.Key != "2026/12/abc.png" || item.Size != 2048 {
		t.Fatalf("媒体清单字段不正确: %+v", item)
	}
	if !strings.Contains(media.Note, "未打进") {
		t.Fatalf("媒体清单应诚实说明二进制未打包: %s", media.Note)
	}

	readme := string(files["README.md"])
	if !strings.Contains(readme, "媒体二进制没有打进这个包") {
		t.Fatalf("README 未说明媒体未备份: %s", readme)
	}
	if strings.Contains(readme, "已备份") {
		t.Fatalf("README 不应暗示媒体已备份: %s", readme)
	}
}

// TestExportWithoutContent 验证空站也能导出合法归档（manifest 全 0），不会产出坏 zip。
func TestExportWithoutContent(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "emptyowner")
	code, _, body := s.raw(t, "GET", "/api/admin/export", ownerToken)
	if code != http.StatusOK {
		t.Fatalf("空站导出应 200, 实际 %d", code)
	}
	files := readZip(t, []byte(body))
	var manifest struct {
		TotalContent int            `json:"totalContent"`
		Counts       map[string]int `json:"counts"`
	}
	if err := json.Unmarshal(files["manifest.json"], &manifest); err != nil {
		t.Fatalf("manifest.json 解析失败: %v", err)
	}
	if manifest.TotalContent != 0 || len(manifest.Counts) != 0 {
		t.Fatalf("空站 manifest 应为空计数, 实际 %+v", manifest)
	}
	if len(mustPrefix(files, "articles/")) != 0 {
		t.Fatalf("空站不应有 articles 目录内容")
	}
}

func mapKeys(files map[string][]byte) []string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	return names
}
