package handlers

import "strings"

// cleanLink 把用户填的链接收敛成可安全渲染的 href：
// 只接受 http(s) 协议，其余（javascript:/data:/ftp: 等）一律存空串而不是报错——
// 这两个字段最终会进 <a href>，脏协议等于给页面开了脚本口子，而作者多半只是手误。
func cleanLink(raw string) string {
	link := trim(raw)
	if link == "" {
		return ""
	}
	lower := strings.ToLower(link)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return ""
	}
	return link
}

// 身份字段的入库上限，必须与 models 里的列宽（size:200 / size:128）逐字一致：
// SQLite 对 VARCHAR(n) 不做长度校验（超宽静默入库），MySQL 8 严格模式则直接
// 1406 Data too long 变成 500。所以两端都得在入库前拦成 400。
const (
	identityLinkLimit  = 200
	identityEmailLimit = 128
)

// validIdentityText 校验短文本字段长度，返回 false 表示超出上限，由调用方回 400。
func validIdentityText(value string, limit int) bool {
	return runeLen(value) <= limit
}

// validOwnerSince 校验"开始写作年份"：0 表示留空（按最早内容自动推断），
// 其余必须是 1900 年之后的一年，避免把 18 或 20211 这类手误写进时间线。
func validOwnerSince(year int) bool {
	return year == 0 || (year >= 1900 && year <= 2100)
}
