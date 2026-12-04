package handlers

import (
	"strings"
	"testing"
)

// TestRenderOwnerLineTrimsName 站主名要与 bio 一样 trim。
// 库里的历史值（迁移来的老数据）可能带首尾空白，而保存接口自己会 trim，
// 所以「带空白的名字」只能出现在库里——壳渲染时再 trim 一遍才与前端
// Home.vue 对 name 做空串兜底再 trim 同口径，不会渲染成「维嘉  · 身份」。
func TestRenderOwnerLineTrimsName(t *testing.T) {
	owner := map[string]any{"github": "https://github.com/qweijiaq"}

	line := renderOwnerLine(owner, "  维嘉  ", "独立开发者")
	if !strings.Contains(line, "维嘉 · 独立开发者") {
		t.Fatalf("站主名应 trim 后再拼接身份行: %s", line)
	}
	if strings.Contains(line, "维嘉  ·") {
		t.Fatalf("站主名首尾空白不得进入身份行: %s", line)
	}

	// 只有空白的名字退化成「只有身份」，不能留下一个孤立的分隔点。
	if line := renderOwnerLine(owner, "   ", "独立开发者"); strings.Contains(line, " · ") {
		t.Fatalf("站主名为空白时不应渲染分隔点: %s", line)
	}
}
