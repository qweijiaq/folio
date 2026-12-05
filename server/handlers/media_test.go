package handlers_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"folio/server/handlers"

	"github.com/gin-gonic/gin"
)

// minimalPNG 是最小合法 PNG 头（含 IHDR chunk），足以让 http.DetectContentType 判成 image/png。
var minimalPNG = []byte{
	0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
	0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4, 0x89,
}

// uploadMedia 用带真实 MIME 的多媒体表单上传，返回状态与响应。
// 与 api_test.go 的 uploadTo 不同，这里显式设置文件 part 的 Content-Type，
// 以便验证各资源类型的 MIME 白名单。
func (s *testAPI) uploadMedia(t *testing.T, token, assetType, filename, mimeType string, content []byte, fields map[string]string) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	header := make(map[string][]string)
	header["Content-Disposition"] = []string{fmt.Sprintf(`form-data; name="file"; filename="%s"`, filename)}
	header["Content-Type"] = []string{mimeType}
	part, err := writer.CreatePart(header)
	if err != nil {
		t.Fatalf("创建上传 part 失败: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("写入上传内容失败: %v", err)
	}
	_ = writer.WriteField("assetType", assetType)
	for k, v := range fields {
		_ = writer.WriteField(k, v)
	}
	writer.Close()

	req := httptest.NewRequest("POST", "/api/media", &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	out := map[string]any{}
	if rec.Body.Len() > 0 {
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
	}
	return rec.Code, out
}

func TestMediaUploadAndDedupe(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "root")
	adminToken := s.promoteAdmin(t, ownerToken, "writer")
	// 新注册的普通用户（未提权）用于验证写接口 403。
	readerToken, _ := s.register(t, "reader")

	// 非管理员上传应 403。
	if status, _ := s.uploadMedia(t, readerToken, "image", "a.png", "image/png", minimalPNG, nil); status != http.StatusForbidden {
		t.Fatalf("普通用户上传媒体应 403，实际 %d", status)
	}

	status, created := s.uploadMedia(t, adminToken, "image", "a.png", "image/png", minimalPNG, map[string]string{
		"title": "手绘作品", "tags": "手绘,作品", "width": "1", "height": "1",
	})
	if status != http.StatusCreated {
		t.Fatalf("上传图片失败: %d %v", status, created)
	}
	asset := obj(created, "asset")
	if asset["assetType"] != "image" || asset["title"] != "手绘作品" {
		t.Fatalf("上传返回字段异常: %v", asset)
	}

	// 同一文件再传：应去重，对象不增加，deduped=true。
	status, dup := s.uploadMedia(t, adminToken, "image", "a-copy.png", "image/png", minimalPNG, nil)
	if status != http.StatusOK || dup["deduped"] != true {
		t.Fatalf("重复上传应返回 200 且 deduped=true，实际 %d %v", status, dup)
	}
	if number(obj(dup, "asset")["id"]) != number(asset["id"]) {
		t.Fatalf("重复上传应返回既有记录 id=%v，实际 %v", asset["id"], obj(dup, "asset")["id"])
	}

	// 非法 assetType 应 400。
	if status, _ := s.uploadMedia(t, adminToken, "unknown", "x.png", "image/png", minimalPNG, nil); status != http.StatusBadRequest {
		t.Fatalf("非法 assetType 应 400，实际 %d", status)
	}

	// MIME 不在白名单（比如给 video 传 png）应 400。
	if status, _ := s.uploadMedia(t, adminToken, "video", "v.png", "image/png", minimalPNG, nil); status != http.StatusBadRequest {
		t.Fatalf("类型不匹配应 400，实际 %d", status)
	}

	// 非法 extra（非 JSON）应 400。
	if status, _ := s.uploadMedia(t, adminToken, "image", "b.png", "image/png", append(minimalPNG, 1), map[string]string{"extra": "{not json"}); status != http.StatusBadRequest {
		t.Fatalf("非法 extra 应 400，实际 %d", status)
	}
}

func TestMediaListDetailDownload(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "root")
	adminToken := s.promoteAdmin(t, ownerToken, "writer")

	// 两类资源各一份。
	if status, _ := s.uploadMedia(t, adminToken, "image", "a.png", "image/png", minimalPNG, map[string]string{"title": "图一", "tags": "手绘"}); status != http.StatusCreated {
		t.Fatalf("上传图一失败")
	}
	// 用不同的字节确保不是同一哈希（尾部追加垃圾字节不影响 PNG 嗅探）。
	other := append([]byte{}, minimalPNG...)
	other = append(other, 0x00, 0x01, 0x02)
	status, created := s.uploadMedia(t, adminToken, "sticker", "s.png", "image/png", other, map[string]string{"title": "表情一"})
	if status != http.StatusCreated {
		t.Fatalf("上传表情失败: %d", status)
	}
	stickerID := uint(number(obj(created, "asset")["id"]))

	// 全量列表两类型都在。
	_, all := s.do(t, "GET", "/api/media", "", nil)
	if len(list(all, "items")) != 2 {
		t.Fatalf("全部媒体应为 2 条，实际 %d", len(list(all, "items")))
	}

	// type 过滤。
	_, images := s.do(t, "GET", "/api/media?type=image", "", nil)
	if len(list(images, "items")) != 1 {
		t.Fatalf("image 过滤应 1 条，实际 %d", len(list(images, "items")))
	}
	// 非法 type 应 400。
	if status, _ := s.do(t, "GET", "/api/media?type=bogus", "", nil); status != http.StatusBadRequest {
		t.Fatalf("非法 type 应 400，实际 %d", status)
	}

	// 详情 viewCount +1。
	status, detail := s.do(t, "GET", "/api/media/"+itoa(stickerID), "", nil)
	if status != http.StatusOK || number(obj(detail, "asset")["viewCount"]) != 1 {
		t.Fatalf("详情应返回 viewCount=1，实际 %d %v", status, obj(detail, "asset")["viewCount"])
	}

	// 下载 downloadCount +1 且返回 fileURL。
	status, dl := s.do(t, "POST", "/api/media/"+itoa(stickerID)+"/download", "", nil)
	if status != http.StatusOK || number(dl["downloadCount"]) != 1 {
		t.Fatalf("下载应 +1，实际 %d %v", status, dl["downloadCount"])
	}
	if dl["fileURL"] == "" {
		t.Fatalf("下载应返回 fileURL")
	}

	// 删除：作者本人可以删。
	status, _ = s.do(t, "DELETE", "/api/media/"+itoa(stickerID), adminToken, nil)
	if status != http.StatusOK {
		t.Fatalf("作者删除应成功，实际 %d", status)
	}
	if status, _ := s.do(t, "GET", "/api/media/"+itoa(stickerID), "", nil); status != http.StatusNotFound {
		t.Fatalf("删除后详情应 404，实际 %d", status)
	}
}

// TestMediaUpdate 验证后台编辑元数据：改标题/排序/隐藏后再查列表的表现。
func TestMediaUpdate(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "root")
	adminToken := s.promoteAdmin(t, ownerToken, "writer")

	status, created := s.uploadMedia(t, adminToken, "wallpaper", "w.png", "image/png", minimalPNG, map[string]string{"title": "旧标题"})
	if status != http.StatusCreated {
		t.Fatalf("上传壁纸失败: %d %v", status, created)
	}
	id := uint(number(obj(created, "asset")["id"]))
	path := "/api/media/" + itoa(id)

	// 匿名改元数据应 401。
	if status, _ := s.do(t, "PUT", path, "", map[string]any{"title": "x"}); status != http.StatusUnauthorized {
		t.Fatalf("匿名编辑应 401，实际 %d", status)
	}
	// 空标题应 400。
	if status, _ := s.do(t, "PUT", path, adminToken, map[string]any{"title": "  "}); status != http.StatusBadRequest {
		t.Fatalf("空标题应 400，实际 %d", status)
	}
	// 非法状态应 400。
	if status, _ := s.do(t, "PUT", path, adminToken, map[string]any{"status": "bogus"}); status != http.StatusBadRequest {
		t.Fatalf("非法状态应 400，实际 %d", status)
	}
	// 非法 extra 应 400。
	if status, _ := s.do(t, "PUT", path, adminToken, map[string]any{"extra": "{not json"}); status != http.StatusBadRequest {
		t.Fatalf("非法 extra 应 400，实际 %d", status)
	}

	status, updated := s.do(t, "PUT", path, adminToken, map[string]any{
		"title": "新标题", "description": "说明", "tags": []string{"壁纸", "壁纸"}, "sort": 7,
	})
	if status != http.StatusOK {
		t.Fatalf("编辑失败: %d %v", status, updated)
	}
	asset := obj(updated, "asset")
	if asset["title"] != "新标题" || number(asset["sort"]) != 7 {
		t.Fatalf("编辑后字段异常: %v", asset)
	}
	// 标签去重由 normalizeTags 负责。
	if tags, ok := asset["tags"].([]any); !ok || len(tags) != 1 {
		t.Fatalf("标签应去重成 1 个，实际 %v", asset["tags"])
	}

	// 隐藏后公共列表看不到，带 status=all 时管理员能看到。
	if status, _ := s.do(t, "PUT", path, adminToken, map[string]any{"status": "hidden"}); status != http.StatusOK {
		t.Fatalf("隐藏失败: %d", status)
	}
	_, public := s.do(t, "GET", "/api/media?type=wallpaper", "", nil)
	if n := len(list(public, "items")); n != 0 {
		t.Fatalf("隐藏后公共列表应为 0 条，实际 %d", n)
	}
	if status, _ := s.do(t, "GET", "/api/media?status=all", "", nil); status != http.StatusForbidden {
		t.Fatalf("匿名查全部应 403，实际 %d", status)
	}
	_, adminList := s.do(t, "GET", "/api/media?status=all&type=wallpaper", adminToken, nil)
	if n := len(list(adminList, "items")); n != 1 {
		t.Fatalf("管理员应看到 1 条隐藏项，实际 %d", n)
	}
}

// TestBodyLimitAllowsMediaUpload 验证 /api/media 走媒体上限而不是 2MB 的 JSON 上限：
// 否则视频/音频上传会在中间件就被 413 截断，handler 里的 MaxVideoMB 校验永远触发不到。
func TestBodyLimitAllowsMediaUpload(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(handlers.BodyLimit(10, 200))
	for _, path := range []string{"/api/media", "/api/media/1/download", "/api/docs"} {
		p := path
		engine.POST(p, func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	}
	// 5MB 的请求体：媒体接口放行（上限 200MB），普通接口仍按 2MB 拒绝。
	probe := func(path string) int {
		body := bytes.Repeat([]byte("x"), 5<<20)
		req := httptest.NewRequest("POST", path, bytes.NewReader(body))
		req.ContentLength = int64(len(body))
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := probe("/api/media"); code != http.StatusOK {
		t.Fatalf("/api/media 应放行 5MB 请求体，实际 %d", code)
	}
	if code := probe("/api/media/1/download"); code != http.StatusOK {
		t.Fatalf("/api/media/:id/download 应放行 5MB 请求体，实际 %d", code)
	}
	if code := probe("/api/docs"); code != http.StatusRequestEntityTooLarge {
		t.Fatalf("/api/docs 应 413，实际 %d", code)
	}
}

// TestMediaDeletePermission 验证非作者、非超管删除应 403。
func TestMediaDeletePermission(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "root")
	adminAToken := s.promoteAdmin(t, ownerToken, "alpha")
	adminBToken := s.promoteAdmin(t, ownerToken, "beta")

	status, created := s.uploadMedia(t, adminAToken, "image", "a.png", "image/png", minimalPNG, nil)
	if status != http.StatusCreated {
		t.Fatalf("上传失败: %d", status)
	}
	id := uint(number(obj(created, "asset")["id"]))
	if status, _ := s.do(t, "DELETE", "/api/media/"+itoa(id), adminBToken, nil); status != http.StatusForbidden {
		t.Fatalf("他人删除应 403，实际 %d", status)
	}
}
