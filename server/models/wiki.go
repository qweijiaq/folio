package models

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var wikiLinks = regexp.MustCompile(`\[\[([^\[\]\r\n]{1,600})\]\]`)

// WikiLabels 供自动摘要取出双链可见文字，避免输出标记和内部目标。
func WikiLabels(content string) string {
	return wikiLinks.ReplaceAllStringFunc(content, func(raw string) string {
		path, alias, _ := strings.Cut(raw[2:len(raw)-2], "|")
		if strings.TrimSpace(alias) != "" {
			return strings.TrimSpace(alias)
		}
		return strings.TrimSpace(path)
	})
}

// WikiTitles 对 [[标题#章节|别名]] 仅索引目标标题。保留 C# 等以井号结尾的标题。
func WikiTitles(content string) []string {
	seen := make(map[string]bool)
	var titles []string
	for _, match := range wikiLinks.FindAllStringSubmatch(content, 200) {
		path, _, _ := strings.Cut(match[1], "|")
		title := strings.TrimSpace(path)
		if i := strings.IndexByte(title, '#'); i > 0 && i < len(title)-1 {
			title = strings.TrimSpace(title[:i])
		}
		key := strings.ToLower(title)
		if title == "" || seen[key] || utf8.RuneCountInString(title) > 200 {
			continue
		}
		seen[key] = true
		titles = append(titles, title)
	}
	return titles
}
