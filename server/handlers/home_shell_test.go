package handlers

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestRenderHomeShellFacade 锁定单屏门面的直出契约：
// 标语、山水插画、三个出口（读文章 / 翻手册 / GitHub）。
// 作者介绍类内容（身份行/简介）与旧模块（eyebrow、统计、列表）不得回潮。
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
		"读到的、写下的",
		`class="hero-kicker"`,
		"知微 · 文章与手册",
		`class="home-art"`,
		`href="/articles"`,
		`href="/docs"`,
		`href="https://github.com/qweijiaq"`,
	} {
		if !strings.Contains(shell, want) {
			t.Fatalf("门面直出缺少 %q: %s", want, shell)
		}
	}
	for _, dead := range []string{"hero-identity", "hero-lede", "eyebrow", "hero-stats", "hero-feature", "doc-grid", "一个人的知识花园", "hero-accent"} {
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

// TestHomeArtMatchesComponent 插画是壳与 Vue 双写：
// 锁几个关键几何标记，防止只改一侧导致首屏与水合后跳形。
func TestHomeArtMatchesComponent(t *testing.T) {
	for _, marker := range []string{`class="art-sun"`, `class="art-ridges"`, `class="art-skiff"`} {
		if !strings.Contains(homeArt, marker) {
			t.Fatalf("壳山水插画缺少关键标记 %q", marker)
		}
	}
}
