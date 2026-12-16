package handlers

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestRenderHomeShellFacade 锁定首页直出契约：
// 无口号与装饰摆件，仅保留同构容器、站名与核心入口（/articles / /docs / GitHub）。
func TestRenderHomeShellFacade(t *testing.T) {
	payload := gin.H{
		"site": gin.H{
			"name":        "知微",
			"description": "d",
			"owner":       gin.H{"name": "维嘉", "github": "https://github.com/qweijiaq"},
		},
	}
	shell := string(renderHomeShell(payload))

	for _, want := range []string{
		`class="page home-page"`,
		`class="frontpage-lead-title"`,
		"FOLIO",
		`href="/articles"`,
		`href="/docs"`,
		`href="https://github.com/qweijiaq"`,
	} {
		if !strings.Contains(shell, want) {
			t.Fatalf("门面直出缺少 %q: %s", want, shell)
		}
	}
	for _, dead := range []string{"读到的、写下的", "home-art", "hero-identity", "hero-lede", "eyebrow", "一个人的知识花园"} {
		if strings.Contains(shell, dead) {
			t.Fatalf("壳不应再包含 %q: %s", dead, shell)
		}
	}

	// GitHub 未配置时按钮消失，不出空链接。
	shell = string(renderHomeShell(gin.H{"site": gin.H{"description": "d", "owner": gin.H{"name": "维嘉"}}}))
	if strings.Contains(shell, "GitHub") {
		t.Fatalf("未配置 github 不应渲染 GitHub 按钮: %s", shell)
	}
}
