package handlers

import "strings"

// likeMatchWhere 为每个检索词在指定列上生成 LIKE 条件（词间 OR、列间 OR），
// 返回带外层括号的 SQL 与按顺序展开的参数，调用方必须把条件作为独立 WHERE 传入。
func likeMatchWhere(terms []string, cols ...string) (string, []any) {
	if len(terms) == 0 || len(cols) == 0 {
		return "", nil
	}
	colConds := make([]string, len(cols))
	for i, col := range cols {
		colConds[i] = col + " LIKE ? ESCAPE '!'"
	}
	orGroup := "(" + strings.Join(colConds, " OR ") + ")"
	parts := make([]string, len(terms))
	args := make([]any, 0, len(terms)*len(cols))
	for i, term := range terms {
		parts[i] = orGroup
		like := likePattern(term)
		for range cols {
			args = append(args, like)
		}
	}
	return "(" + strings.Join(parts, " OR ") + ")", args
}
