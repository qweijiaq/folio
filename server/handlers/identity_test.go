package handlers

import "testing"

// TestCleanAboutPathRejectsProtocolRelative 覆盖"关于我"问答链接的清洗规则：
// 该字段会直接进 RouterLink 的 to，所以只留站内路由。
// "//evil.com" 是协议相对 URL，外链；"/\evil.com" 在浏览器里与它等价（反斜杠按斜杠规范化），
// 两者都必须清空——这是修复前的实现漏掉的绕过口子。
func TestCleanAboutPathRejectsProtocolRelative(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"//evil.com", ""},
		{`/\evil.com`, ""},
		{"/ok", "/ok"},
	}
	for _, c := range cases {
		if got := cleanAboutPath(c.raw); got != c.want {
			t.Fatalf("cleanAboutPath(%q) = %q，期望 %q", c.raw, got, c.want)
		}
	}
}

// TestCleanAboutDateRejectsImpossibleDay 覆盖「此刻在做」更新日期的清洗规则：
// 正则只管形状，2026-02-30 与 2026-99-99 都是形状匹配但不存在的日子，
// 必须被 time.Parse 挡掉并清空；合法日期原样保留。
func TestCleanAboutDateRejectsImpossibleDay(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"2026-02-30", ""},
		{"2026-99-99", ""},
		{"2026-12-04", "2026-12-04"},
	}
	for _, c := range cases {
		if got := cleanAboutDate(c.raw); got != c.want {
			t.Fatalf("cleanAboutDate(%q) = %q，期望 %q", c.raw, got, c.want)
		}
	}
}
