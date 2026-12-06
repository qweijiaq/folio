package handlers_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"folio/server/config"
	"folio/server/models"
	foliostorage "folio/server/storage"
)

// memStorage 是迁移测试用的内存存储：记录被 Put 的 key，返回固定域名 URL。
type memStorage struct{ keys []string }

func (m *memStorage) Provider() string { return "qiniu" }
func (m *memStorage) Put(_ context.Context, key string, _ []byte, _ string) (foliostorage.Object, error) {
	m.keys = append(m.keys, key)
	return foliostorage.Object{Provider: "qiniu", Key: key, URL: "https://cdn.example.com/" + key}, nil
}
func (m *memStorage) Delete(context.Context, string) error { return nil }
func (m *memStorage) URL(key string) string                { return "https://cdn.example.com/" + key }

// 迁移核心行为：把本地文件按原 key 上传七牛、改库为 provider=qiniu、
// 把正文里的 /uploads/<key> 改写成七牛 URL。用假上传端点，不联网。
func TestStorageMigrationMovesFilesAndRewritesContent(t *testing.T) {
	s := newTestAPI(t, func(cfg *config.Config) {
		cfg.StorageProvider = "qiniu"
		cfg.QiniuAccessKey = "ak"
		cfg.QiniuSecretKey = "sk"
		cfg.QiniuBucket = "bucket"
		cfg.QiniuDomain = "cdn.example.com"
		cfg.QiniuRegion = "z0"
		cfg.QiniuPrefix = "folio"
	})
	token, uid := s.register(t, "migrateowner")

	// 注入内存目标存储，避免联网；它记录所有被迁移的 key。
	target := &memStorage{}
	s.api.SetMigrateTarget(target)

	// 造一条本地图片记录 + 文件，并让正文引用它。
	key := "images/2026/12/abc.png"
	full := filepath.Join(s.uploadDir, filepath.FromSlash(key))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	if err := os.WriteFile(full, minimalPNG, 0o644); err != nil {
		t.Fatalf("写文件失败: %v", err)
	}
	img := models.Image{UserID: uid, Filename: "a.png", Provider: "local", Path: key, URL: "/uploads/" + key, MIME: "image/png", Size: int64(len(minimalPNG)), Hash: "h1"}
	if err := s.api.DB.Create(&img).Error; err != nil {
		t.Fatalf("建图片记录失败: %v", err)
	}

	status, created := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "article", "title": "带图文章",
		"content": "正文引用 ![图](/uploads/" + key + ") 结束", "status": "published",
	})
	if status != 201 {
		t.Fatalf("建文章失败: %d %v", status, created)
	}
	docID := uint(number(obj(created, "doc")["id"]))

	// 启动迁移（staff-only 用超管令牌；第一个注册用户即超管）。
	status, started := s.do(t, "POST", "/api/admin/storage/migrate", token, map[string]any{"scope": "all"})
	if status != 202 {
		t.Fatalf("启动迁移应 202，实际 %d %v", status, started)
	}

	// 轮询直到结束（测试内最多 5 秒）。
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		_, st := s.do(t, "GET", "/api/admin/storage/migrate/status", token, nil)
		job, _ := st["job"].(map[string]any)
		if job != nil && job["running"] == false {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	// 图片记录已切到七牛，url 指向 cdn。
	var got models.Image
	s.api.DB.First(&got, img.ID)
	if got.Provider != "qiniu" {
		t.Fatalf("迁移后 provider 应为 qiniu，实际 %q", got.Provider)
	}
	if got.URL == "" || got.URL[:5] != "https" {
		t.Fatalf("迁移后 url 应为七牛地址，实际 %q", got.URL)
	}

	// 正文里的 /uploads/<key> 已改写成七牛 URL。
	var doc models.Document
	s.api.DB.Select("id", "content").First(&doc, docID)
	if containsStr(doc.Content, "/uploads/"+key) {
		t.Fatalf("正文仍残留本地 /uploads 路径: %s", doc.Content)
	}
	if !containsStr(doc.Content, "cdn.example.com") {
		t.Fatalf("正文未改写成七牛地址: %s", doc.Content)
	}

	// 迁移确实调用了目标存储。
	if len(target.keys) == 0 {
		t.Fatal("迁移没有调用目标存储")
	}
}

func containsStr(hay, needle string) bool {
	return len(hay) >= len(needle) && (len(needle) == 0 || indexOfStr(hay, needle) >= 0)
}

func indexOfStr(hay, needle string) int {
	for i := 0; i+len(needle) <= len(hay); i++ {
		if hay[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}
