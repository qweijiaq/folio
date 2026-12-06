package handlers_test

import (
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"folio/server/config"
	"folio/server/handlers"

	"github.com/gin-gonic/gin"
)

// TestStaticMIMETypes 锁定 §C6③：.webmanifest 必须是 application/manifest+json，
// .ico 与常见图片类型不得回落成 octet-stream。缺这些注册时浏览器把 manifest
// 当下载文件，PWA 安装提示不出现。
func TestStaticMIMETypes(t *testing.T) {
	handlers.EnsureStaticMIMETypes()
	cases := map[string]string{
		".webmanifest": "application/manifest+json",
		".ico":         "image/x-icon",
		".json":        "application/json",
		".svg":         "image/svg+xml",
		".woff2":       "font/woff2",
	}
	for ext, want := range cases {
		got := mime.TypeByExtension(ext)
		if got == "" {
			t.Errorf("%s 的 MIME 未注册", ext)
			continue
		}
		// 标准库可能带 charset 之类参数，比对媒体类型部分即可。
		if parsed, _, err := mime.ParseMediaType(got); err == nil {
			got = parsed
		}
		if got != want {
			t.Errorf("%s 的 MIME 应为 %s，实际 %s", ext, want, got)
		}
	}
}

// TestStaticAssetsServesManifest 验证 /assets 下的 .webmanifest 真的以正确类型发出。
func TestStaticAssetsServesManifest(t *testing.T) {
	dir := t.TempDir()
	dir = filepath.Join(dir, "assets")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("建目录失败: %v", err)
	}
	file := filepath.Join(dir, "manifest.webmanifest")
	if err := os.WriteFile(file, []byte(`{"name":"知微"}`), 0o644); err != nil {
		t.Fatalf("写文件失败: %v", err)
	}
	handlers.EnsureStaticMIMETypes()

	engine := gin.New()
	engine.GET("/assets/*filepath", handlers.StaticAssets(dir))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/assets/manifest.webmanifest", nil)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("manifest 应 200，实际 %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/manifest+json" {
		t.Fatalf("manifest 的 Content-Type 应为 application/manifest+json，实际 %q", ct)
	}
}

// TestSecurityHeadersSingleSource 断言安全头出现且值唯一——
// 中间件之外没有第二处在加同样的头（部署层已移交应用，见 deploy/Caddyfile）。
// 注意：newTestAPI 的 Routes(r) 只注册 API 路由，安全头中间件在 main.go 挂载，
// 所以这里自己拼一个最小引擎来挂 SecurityHeaders。
func TestSecurityHeadersSingleSource(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(handlers.SecurityHeaders(config.Config{SiteURL: "https://example.com"}))
	engine.GET("/api/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/api/health", nil)
	req.Host = "example.com"
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health 应 200，实际 %d", rec.Code)
	}
	headers := rec.Header()
	for _, key := range []string{
		"X-Content-Type-Options",
		"X-Frame-Options",
		"Referrer-Policy",
		"Permissions-Policy",
		"Content-Security-Policy",
	} {
		values := headers.Values(key)
		if len(values) == 0 {
			t.Errorf("缺少安全头 %s", key)
			continue
		}
		if len(values) != 1 {
			t.Errorf("安全头 %s 应只有一条，实际 %d 条: %v", key, len(values), values)
		}
	}
	// HSTS 只在 TLS 或 X-Forwarded-Proto=https 时下发。
	if hsts := headers.Get("Strict-Transport-Security"); hsts != "" {
		t.Errorf("明文请求不应下发 HSTS，实际 %q", hsts)
	}
	// 模拟反向代理透传 https：这时必须带 HSTS。
	rec = httptest.NewRecorder()
	req = httptest.NewRequest("GET", "/api/health", nil)
	req.Host = "example.com"
	req.Header.Set("X-Forwarded-Proto", "https")
	engine.ServeHTTP(rec, req)
	if rec.Header().Get("Strict-Transport-Security") == "" {
		t.Error("X-Forwarded-Proto=https 时应下发 HSTS")
	}
}
