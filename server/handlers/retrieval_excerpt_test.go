package handlers

import (
	"strings"
	"testing"
)

// 第 10 条：证据摘要以前在 plainText 内部硬截到 120 字，命中句在 121 字之后就被整段砍掉，
// 模型只能回答「资料里没提到」。这里锁住「按调用方长度截断」的新口径。
func TestPlainTextHonorsRequestedLimit(t *testing.T) {
	long := strings.Repeat("前", 150) + "命中句在这里"
	got := plainText(long, 900)
	if !strings.Contains(got, "命中句在这里") {
		t.Fatalf("限额 900 时应保留 120 字之后的内容，实际尾部被截断：%q", tail(got, 20))
	}

	// 摘要仍按 120 截，且带省略号。
	short := plainText(long, plainTextLimit)
	if strings.Contains(short, "命中句在这里") {
		t.Fatalf("摘要限额 120 不应包含 150 字之后的内容")
	}
	if !strings.HasSuffix(short, "…") {
		t.Fatalf("截断后应有省略号：%q", tail(short, 5))
	}

	// max<=0 表示不截断。
	full := plainText(long, 0)
	if full != strings.TrimSpace(long) {
		t.Fatalf("max=0 应保留全文，实际长度 %d", len([]rune(full)))
	}
}

func tail(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[len(r)-n:])
}
