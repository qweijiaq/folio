package handlers

import (
	"errors"
	"folio/server/models"
	"log"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type docInput struct {
	Kind         string               `json:"kind"`
	Title        string               `json:"title"`
	Abstract     string               `json:"abstract"`
	Content      string               `json:"content"`
	Tags         []string             `json:"tags"`
	Attachments  *[]models.Attachment `json:"attachments"`
	Status       string               `json:"status"`
	PublishAt    *time.Time           `json:"publishAt"`
	Private      *bool                `json:"private"`
	SearchHidden *bool                `json:"searchHidden"`
	ParentID     *uint                `json:"parentID"`
	CategoryID   *uint                `json:"categoryID"`
	SeriesID     *uint                `json:"seriesID"`
	SeriesOrder  int                  `json:"seriesOrder"`
	Pinned       *bool                `json:"pinned"`
	OpenComment  *bool                `json:"openComment"`
	Sort         int                  `json:"sort"`
	Dedupe       string               `json:"dedupe"`
	// 文章增强字段（仅 article 生效，其它 kind 忽略）。
	// DraftOnly=true：只把改动写进改稿缓冲，线上正文保持原样（已发布内容编辑用）。
	DraftOnly bool `json:"draftOnly"`
	// ExpectedUpdatedAt：客户端最后一次看到的 updatedAt（RFC3339）。
	// 与库里不一致说明别人已经改过，返回 409 而不是静默覆盖。
	ExpectedUpdatedAt string `json:"expectedUpdatedAt"`
}

// sanitizeDedupeKey 校验批量发布的幂等键：仅接受 1-64 位的字母数字和连字符，
// 非法或超长一律忽略（视为未传），避免把任意用户输入写进索引列。
func sanitizeDedupeKey(raw string) string {
	if raw == "" || len(raw) > 64 {
		return ""
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' {
			continue
		}
		return ""
	}
	return raw
}

// mergeDedupePayload 处理 dedupe 命中时的载荷差异：trim 后的标题或正文与已建文档
// 不一致时，按 DocCreate 首发装配的同一字段集（title/abstract/content/tags，
// attachments/open_comment 仅在显式携带时）用本次请求覆盖旧文档；author/kind/parent
// 保持不变。返回是否发生了覆盖写入；载荷非法（标题越界、清空已发布正文等）时不覆盖，
// 维持旧文档，行为与修复前一致。
func (a *API) mergeDedupePayload(doc *models.Document, in docInput) (bool, error) {
	newTitle := trim(in.Title)
	if runeLen(newTitle) < 1 || runeLen(newTitle) > 120 {
		return false, nil
	}
	newContent := in.Content
	if trim(newContent) == "" && (doc.Status == models.StatusPublished || doc.Status == models.StatusScheduled) {
		return false, nil
	}
	if newTitle == trim(doc.Title) && trim(newContent) == trim(doc.Content) {
		return false, nil
	}
	abstract := trim(in.Abstract)
	if abstract == "" {
		abstract = plainText(newContent, plainTextLimit)
	}
	// 摘要列是 varchar(500)：超长在 MySQL 严格模式下会直接写入失败，这里按字符截断。
	if runeLen(abstract) > 500 {
		abstract = string([]rune(abstract)[:500])
	}
	fields := []string{"title", "abstract", "content", "tags"}
	doc.Title = newTitle
	doc.Abstract = abstract
	doc.Content = newContent
	doc.Tags = normalizeTags(in.Tags)
	if in.Attachments != nil {
		attachments, err := normalizeAttachments(*in.Attachments)
		if err != nil {
			log.Printf("dedupe 续传载荷附件非法，跳过覆盖 doc=%d: %v", doc.ID, err)
			return false, nil
		}
		doc.Attachments = attachments
		fields = append(fields, "attachments")
	}
	if in.OpenComment != nil {
		doc.OpenComment = *in.OpenComment
		fields = append(fields, "open_comment")
	}
	// 显式刷新 updated_at：Select 指定字段写入时不依赖 GORM 自动时间戳行为。
	doc.UpdatedAt = time.Now()
	fields = append(fields, "updated_at")
	if err := a.DB.Model(doc).Select(fields).Updates(doc).Error; err != nil {
		return false, err
	}
	return true, nil
}

// validateSchedule 校验定时发布参数与文档状态是否匹配。
func validateSchedule(status string, publishAt, current *time.Time) error {
	if status != models.StatusScheduled {
		return nil
	}
	if publishAt == nil {
		return errors.New("请选择定时发布时间")
	}
	if current != nil && current.Equal(*publishAt) {
		return nil
	}
	if !publishAt.After(time.Now()) {
		return errors.New("定时发布时间需晚于现在")
	}
	return nil
}

var (
	reFence      = regexp.MustCompile("(?s)```.*?```")
	reAnnotation = regexp.MustCompile(`(?m)^[ \t]*\^\^\[[^\n]*\][ \t]*\r?$`)
	reImage      = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	reLink       = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	reHTML       = regexp.MustCompile(`<[^>]+>`)
	reMarks      = regexp.MustCompile("[#>*_`~]+")
	reSpaces     = regexp.MustCompile(`\s+`)
)

// plainTextLimit 是摘要/元描述类调用所用的默认截断长度。
const plainTextLimit = 120

// plainText 把 Markdown 转成纯文本，并按 max 截断。
//
// 这里刻意不内置 120 字硬截断：AI 检索按段落打分，命中的句子常在 120 字之后，
// 若在 plainText 里就砍掉，排第一的证据会变成一段被"腰斩"的残句，模型只好回答
// "资料里没提到"。调用方显式传自己的长度（摘要 120、RAG 证据 900）。
func plainText(md string, max int) string {
	s := reFence.ReplaceAllString(md, " ")
	s = reImage.ReplaceAllString(s, " ")
	s = models.WikiLabels(reAnnotation.ReplaceAllString(s, " "))
	s = reLink.ReplaceAllString(s, "$1")
	s = reHTML.ReplaceAllString(s, " ")
	s = reMarks.ReplaceAllString(s, " ")
	s = reSpaces.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	if max > 0 && utf8.RuneCountInString(s) > max {
		s = string([]rune(s)[:max]) + "…"
	}
	return s
}

// normalizeTags 清理标签并去重限长。
func normalizeTags(tags []string) []string {
	out := make([]string, 0, 6)
	seen := map[string]bool{}
	for _, t := range tags {
		t = strings.TrimSpace(strings.TrimPrefix(t, "#"))
		if t == "" {
			continue
		}
		if utf8.RuneCountInString(t) > 16 {
			t = string([]rune(t)[:16])
		}
		key := strings.ToLower(t)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, t)
		if len(out) == 6 {
			break
		}
	}
	return out
}

// tagPattern 生成用于匹配标签的 SQL 模式。
func tagPattern(s string) string {
	s = strings.ReplaceAll(s, "!", "!!")
	s = strings.ReplaceAll(s, "%", "!%")
	s = strings.ReplaceAll(s, "_", "!_")
	return `%"` + s + `"%`
}

// checkParent 校验父文档是否存在、类型匹配且不形成环。
func (a *API) checkParent(kind string, parentID *uint, selfID uint, authorID uint, isSuper bool) error {
	if kind != models.KindDoc {
		if parentID != nil {
			return errors.New("文章不能设置上级文档")
		}
		return nil
	}
	if parentID == nil {
		return nil
	}
	var parent models.Document
	if err := a.DB.First(&parent, *parentID).Error; err != nil {
		return errors.New("上级文档不存在")
	}
	if parent.Kind != models.KindDoc {
		return errors.New("上级必须是文档")
	}
	// 归属校验：普通用户不能把内容挂到他人文档下（尤其他人私密子树），
	// 否则可见性链上会出现未授权的私密节点，作者自己反而会被索引判为不可见（"自我失踪"）。
	// 超管豁免，与 canEdit 可编辑他人文档的语义保持一致。
	if parent.AuthorID != authorID && !isSuper {
		return errors.New("不能把内容挂到他人文档下")
	}
	if selfID != 0 {
		// 用整棵子树判定环：新上级落在自己的后代里就成环。
		// 只向上走固定层数会在深树里漏判，祖先查询失败也不能当作“校验通过”。
		subtree, err := a.docAndDescendants(selfID)
		if err != nil {
			return errors.New("校验上级文档失败")
		}
		for _, id := range subtree {
			if id == *parentID {
				return errors.New("不能把文档移动到自身或子文档下")
			}
		}
	}
	return nil
}

// userByName 按用户名查询用户。
func (a *API) userByName(username string) (*models.User, error) {
	var u models.User
	if err := a.DB.Where("lower(username) = lower(?)", username).First(&u).Error; err != nil {
		return nil, err
	}
	return &u, nil
}

// resolveCategory 校验分类是否存在且适用于该文档类型。
func (a *API) resolveCategory(kind string, categoryID *uint) (*uint, error) {
	if kind != models.KindArticle || categoryID == nil {
		return nil, nil
	}
	var category models.Category
	if err := a.DB.First(&category, *categoryID).Error; err != nil {
		return nil, errors.New("分类不存在")
	}
	return categoryID, nil
}

// resolveSeries 校验作者是否有权使用指定系列。
func (a *API) resolveSeries(kind string, seriesID *uint, author *models.User) (*uint, error) {
	if kind != models.KindArticle || seriesID == nil {
		return nil, nil
	}
	var series models.Series
	if err := a.DB.First(&series, *seriesID).Error; err != nil {
		return nil, errors.New("合集不存在")
	}
	if author == nil || (series.AuthorID != author.ID && !isSuperAdmin(author)) {
		return nil, errors.New("只能使用自己的合集")
	}
	return seriesID, nil
}

// blankContent 清空文档列表中无权查看的正文内容。
func blankContent(docs []models.Document) {
	for i := range docs {
		docs[i].Content = ""
		docs[i].Attachments = nil
	}
}
