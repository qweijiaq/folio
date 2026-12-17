package models

import (
	"reflect"
	"testing"
)

func TestWikiTitles(t *testing.T) {
	text := "[[手册#纸张|查看]] 和 [[手册|原文]]、[[手册]]；[[ C# ]]，[[Go]]、[[go#模块]]"
	if got := WikiTitles(text); !reflect.DeepEqual(got, []string{"手册", "C#", "Go"}) {
		t.Fatalf("反链标题错误 %v", got)
	}
	if got := WikiLabels("[[手册#纸张|查看]] [[手册]]"); got != "查看 手册" {
		t.Fatalf("摘要没有使用双链别名 %q", got)
	}
}
