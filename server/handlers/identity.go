package handlers

import (
	"regexp"
	"strings"
	"time"

	"folio/server/models"
)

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

// 「关于我」强化字段的入库上限。条数先于长度判断：超条数是表单层面的错误，
// 文案要让作者一眼看懂该删几行。
const (
	aboutIntroLimit          = 3000
	aboutStatusLimit         = 200
	aboutQALimit             = 8
	aboutQuestionLimit       = 80
	aboutAnswerLimit         = 400
	aboutMilestonesLimit     = 12
	aboutMilestoneAtLimit    = 16
	aboutMilestoneTitleLimit = 40
	aboutMilestoneNoteLimit  = 160
	aboutNowLimit            = 5
	aboutNowItemLimit        = 80
	// aboutLinkLimit 与前端问答链接输入的 maxlength=200 对齐：这个字段最终是
	// RouterLink 的 to，超长路径没有展示价值，按"清洗为空"处理而不报 400
	// （密码管理器/粘贴整段 URL 是常见输入，不该卡住整张表单）。
	aboutLinkLimit = 200
)

var aboutDatePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// cleanAboutPath 把问答里的链接收敛成站内路由：只接受 "/" 开头的站内路径，
// "//evil.com" 这种协议相对 URL 与整条外链一样清空——该字段会直接进 RouterLink 的 to，
// 留着外链要么失效要么把站内导航变成外部跳转。
// "/\\evil.com" 同样清空：浏览器与 URL 规范化会把反斜杠当斜杠，等于 //evil.com。
// 超过 aboutLinkLimit 个字符也清空，与前端 maxlength=200 同口径。
func cleanAboutPath(raw string) string {
	link := trim(raw)
	if link == "" || !strings.HasPrefix(link, "/") ||
		strings.HasPrefix(link, "//") || strings.HasPrefix(link, `/\`) {
		return ""
	}
	if runeLen(link) > aboutLinkLimit {
		return ""
	}
	return link
}

// cleanAboutQA 清洗问答：去首尾空白、丢掉整行空白、链接不规范就清空。
// 返回的第二个值是要给作者看的中文提示，空串表示通过，由调用方回 400。
// 先过滤空行再数条数：后台表单删掉内容但没删行是最常见的误操作，不该报"最多 8 条"。
func cleanAboutQA(items []models.AboutQAItem) ([]models.AboutQAItem, string) {
	cleaned := make([]models.AboutQAItem, 0, len(items))
	for _, item := range items {
		question := trim(item.Question)
		answer := trim(item.Answer)
		link := cleanAboutPath(item.Link)
		if question == "" && answer == "" && link == "" {
			continue
		}
		if runeLen(question) > aboutQuestionLimit {
			return nil, "问题最多 80 个字符"
		}
		if runeLen(answer) > aboutAnswerLimit {
			return nil, "回答最多 400 个字符"
		}
		cleaned = append(cleaned, models.AboutQAItem{Question: question, Answer: answer, Link: link})
	}
	if len(cleaned) > aboutQALimit {
		return nil, "问答最多 8 条"
	}
	return cleaned, ""
}

// cleanAboutMilestones 清洗里程碑：At 是展示用字符串（"2021"/"2026-12"），
// 三种字段全空的行直接丢掉，长度上限与模型注释保持一致。
func cleanAboutMilestones(items []models.AboutMilestone) ([]models.AboutMilestone, string) {
	cleaned := make([]models.AboutMilestone, 0, len(items))
	for _, item := range items {
		at := trim(item.At)
		title := trim(item.Title)
		note := trim(item.Note)
		if at == "" && title == "" && note == "" {
			continue
		}
		if runeLen(at) > aboutMilestoneAtLimit {
			return nil, "里程碑时间最多 16 个字符"
		}
		if runeLen(title) > aboutMilestoneTitleLimit {
			return nil, "里程碑标题最多 40 个字符"
		}
		if runeLen(note) > aboutMilestoneNoteLimit {
			return nil, "里程碑说明最多 160 个字符"
		}
		cleaned = append(cleaned, models.AboutMilestone{At: at, Title: title, Note: note})
	}
	if len(cleaned) > aboutMilestonesLimit {
		return nil, "里程碑最多 12 条"
	}
	return cleaned, ""
}

// cleanAboutNow 清洗「此刻在做」清单：空白条目丢掉，条数与单条长度都要在入库前拦住。
func cleanAboutNow(items []string) ([]string, string) {
	cleaned := make([]string, 0, len(items))
	for _, item := range items {
		text := trim(item)
		if text == "" {
			continue
		}
		if runeLen(text) > aboutNowItemLimit {
			return nil, "此刻在做单条最多 80 个字符"
		}
		cleaned = append(cleaned, text)
	}
	if len(cleaned) > aboutNowLimit {
		return nil, "此刻在做最多 5 条"
	}
	return cleaned, ""
}

// cleanAboutDate 只接受 2026-12-04 这种 ISO 日期；格式或日期不成立（2026-99-99）
// 就清空而不是报错，这个字段是手工填的标注，写错日期不该卡住整张表单的保存。
func cleanAboutDate(raw string) string {
	value := trim(raw)
	if value == "" || !aboutDatePattern.MatchString(value) {
		return ""
	}
	// 正则只管形状，2026-99-99 / 2026-02-30 这种还要 time.Parse 挡一遍：
	// 日期会直接展示给访客，宁可清空也不能把不存在的日子存进库。
	if _, err := time.Parse("2006-01-02", value); err != nil {
		return ""
	}
	return value
}
