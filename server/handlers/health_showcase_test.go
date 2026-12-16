package handlers_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"folio/server/config"
)

// 健康检查是公开接口：新增字段必须能安全展示给陌生人。
// 这里检查公开 JSON，确保任何路径/凭据类信息都不出现。
func TestHealthPublicFields(t *testing.T) {
	s := newTestAPI(t)
	status, health := s.do(t, "GET", "/api/health", "", nil)
	if status != 200 {
		t.Fatalf("健康检查应 200: %d", status)
	}
	for _, key := range []string{"ok", "db", "dbStatus", "redis", "storage", "uptimeSeconds", "mode"} {
		if _, ok := health[key]; !ok {
			t.Fatalf("健康检查缺少字段 %s: %v", key, health)
		}
	}
	if health["storage"] != "local" {
		t.Fatalf("默认存储应为 local: %v", health["storage"])
	}
	if health["mode"] != "sqlite" {
		t.Fatalf("测试库模式应为 sqlite: %v", health["mode"])
	}
	// 时间戳的小数位可能包含 587。仅排除已验证的时间字段，其他字段继续检查。
	if _, err := time.Parse(time.RFC3339Nano, fmt.Sprint(health["time"])); err != nil {
		t.Fatal(err)
	}
	delete(health, "time")
	payload, err := json.Marshal(health)
	if err != nil {
		t.Fatal(err)
	}
	body := string(payload)
	for _, leak := range []string{".db", "sqlite3", "587", "smtp", "redis://", s.uploadDir, "test-secret"} {
		if strings.Contains(strings.ToLower(body), strings.ToLower(leak)) {
			t.Fatalf("健康检查泄露了内部信息 %q: %s", leak, body)
		}
	}
}

func TestHealthDemoMode(t *testing.T) {
	s := newTestAPI(t, func(cfg *config.Config) { cfg.Demo = true })
	_, health := s.do(t, "GET", "/api/health", "", nil)
	if health["mode"] != "demo" {
		t.Fatalf("演示模式应为 demo: %v", health["mode"])
	}
}

func TestHealthUptimeNonNegative(t *testing.T) {
	s := newTestAPI(t)
	_, health := s.do(t, "GET", "/api/health", "", nil)
	uptime, ok := health["uptimeSeconds"].(float64)
	if !ok || uptime < 0 {
		t.Fatalf("uptimeSeconds 应为非负数: %v", health["uptimeSeconds"])
	}
}

// DemoBootSeconds 只在演示模式透出：正式站即便文件/环境变量被误设也必须是 0。
func TestSiteInfoDemoBootSeconds(t *testing.T) {
	bootFile := filepath.Join(t.TempDir(), "demo-boot")
	if err := os.WriteFile(bootFile, []byte("12"), 0o644); err != nil {
		t.Fatalf("写临时启动文件失败: %v", err)
	}
	os.Setenv("FOLIO_DEMO_BOOT_FILE", bootFile)
	t.Cleanup(func() {
		os.Unsetenv("FOLIO_DEMO_BOOT_FILE")
		os.Unsetenv("FOLIO_DEMO_BOOT_SECONDS")
	})

	s := newTestAPI(t)
	_, home := s.do(t, "GET", "/api/site", "", nil)
	siteInfo, _ := home["site"].(map[string]any)
	if siteInfo == nil {
		raw, _ := json.Marshal(home)
		t.Fatalf("缺少 site 字段: %s", raw)
	}
	if got, _ := siteInfo["demoBootSeconds"].(float64); got != 0 {
		t.Fatalf("非 demo 模式 demoBootSeconds 必须为 0，实得 %v", got)
	}

	demo := newTestAPI(t, func(cfg *config.Config) { cfg.Demo = true })
	_, demoHome := demo.do(t, "GET", "/api/site", "", nil)
	demoSite, _ := demoHome["site"].(map[string]any)
	if got, _ := demoSite["demoBootSeconds"].(float64); got != 12 {
		t.Fatalf("demo 模式应从文件读到 12，实得 %v", got)
	}
}
