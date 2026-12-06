package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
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
	Runnable          *bool  `json:"runnable"`
	RunnableConfig    string `json:"runnableConfig"`
	LiveDoc           *bool  `json:"liveDoc"`
	LiveDocScope      string `json:"liveDocScope"`
}

// sanitizeJSONString 把文章增强的 JSON 配置规范化：空串合法（返回空）；
// 非法 JSON 一律置空（不静默存坏数据）；超过列宽按字节截断到 500。
func sanitizeJSONString(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !json.Valid([]byte(raw)) {
		return ""
	}
	if len(raw) > 500 {
		raw = raw[:500]
	}
	return raw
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
	reFence  = regexp.MustCompile("(?s)```.*?```")
	reImage  = regexp.MustCompile(`!\[[^\]]*\]\([^)]*\)`)
	reLink   = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	reHTML   = regexp.MustCompile(`<[^>]+>`)
	reMarks  = regexp.MustCompile("[#>*_`~]+")
	reSpaces = regexp.MustCompile(`\s+`)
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

func tagPattern(s string) string {
	s = strings.ReplaceAll(s, "!", "!!")
	s = strings.ReplaceAll(s, "%", "!%")
	s = strings.ReplaceAll(s, "_", "!_")
	return `%"` + s + `"%`
}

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

func (a *API) userByName(username string) (*models.User, error) {
	var u models.User
	if err := a.DB.Where("lower(username) = lower(?)", username).First(&u).Error; err != nil {
		return nil, err
	}
	return &u, nil
}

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

func blankContent(docs []models.Document) {
	for i := range docs {
		docs[i].Content = ""
		docs[i].Attachments = nil
	}
}

func (a *API) DocList(c *gin.Context) {
	page, size := pageParams(c)
	viewer := currentUser(c)
	kind := c.Query("kind")
	if kind != "" && kind != models.KindArticle && kind != models.KindDoc {
		bad(c, "未知的内容类型")
		return
	}
	author := trim(c.Query("author"))
	tag := trim(c.Query("tag"))
	keyword := trim(c.Query("q"))
	categoryID := trim(c.Query("categoryID"))
	mine := c.Query("mine") == "1"
	status := c.Query("status")

	if mine && viewer == nil {
		fail(c, http.StatusUnauthorized, "请先登录")
		return
	}
	if mine {
		// mine=1 会打开 includeUnpublished，作者必须只能是查看者本人，
		// 否则就能通过 author 参数列出别人的草稿。
		if author != "" && !strings.EqualFold(author, viewer.Username) {
			bad(c, "只能查看自己的未发布内容")
			return
		}
		author = viewer.Username
	}

	includeUnpublished := false
	if viewer != nil {
		if mine {
			includeUnpublished = true
		} else if author != "" && strings.EqualFold(author, viewer.Username) {
			includeUnpublished = true
		} else if isSuperAdmin(viewer) && status == "all" {
			includeUnpublished = true
		}
	}

	q := a.DB.Model(&models.Document{})
	if author != "" {
		au, err := a.userByName(author)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{"items": []models.Document{}, "total": 0, "page": page, "pageSize": size})
			return
		}
		q = q.Where("author_id = ?", au.ID)
	}
	if kind != "" {
		q = q.Where("kind = ?", kind)
	} else {
		// 无 kind 参数时的混合列表只服务文章+文档；资源型 kind（faq/reading/report）
		// 有自己的列表页，绝不能从这里漏出去。
		q = q.Where("kind IN ?", models.CoreKinds())
	}
	if includeUnpublished {
		if status == models.StatusDraft || status == models.StatusScheduled || status == models.StatusPublished {
			q = q.Where("status = ?", status)
		}
	} else {
		q = q.Where("status = ?", models.StatusPublished)
	}
	if tag != "" {
		q = q.Where(`tags LIKE ? ESCAPE '!'`, tagPattern(tag))
	}
	if keyword != "" {
		like := likePattern(keyword)
		q = q.Where(`(title LIKE ? ESCAPE '!' OR abstract LIKE ? ESCAPE '!' OR content LIKE ? ESCAPE '!' OR tags LIKE ? ESCAPE '!')`, like, like, like, like)
	}
	if categoryID != "" {
		if id, err := strconv.ParseUint(categoryID, 10, 64); err == nil && id > 0 {
			q = q.Where("category_id = ?", uint(id))
		}
	}
	if kind != models.KindArticle {
		if hidden := a.hiddenDocIDs(viewer); len(hidden) > 0 {
			q = q.Where("id NOT IN ?", hidden)
		}
	}
	// 搜索隐藏的目录页只保留在文档树里，不出现在公开的文档列表中；
	// 作者在自己的管理列表里仍然可以看到。混合列表（kind 为空）同样要过滤。
	if kind != models.KindArticle && !mine && !(viewer != nil && isSuperAdmin(viewer) && status == "all") {
		q = q.Where("(kind <> ? OR search_hidden = ?)", models.KindDoc, false)
	}

	var total int64
	q.Count(&total)

	switch c.Query("sort") {
	case "popular":
		q = q.Order("view_count DESC, id DESC")
	case "likes":
		q = q.Order("like_count DESC, id DESC")
	case "oldest":
		q = q.Order("created_at ASC")
	default:
		q = q.Order("pinned DESC, COALESCE(published_at, created_at) DESC, id DESC")
	}

	var docs []models.Document
	if err := q.Preload("Category").Preload("Series").Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Offset((page - 1) * size).Limit(size).Find(&docs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	blankContent(docs)
	c.JSON(http.StatusOK, gin.H{"items": docs, "total": total, "page": page, "pageSize": size})
}

func (a *API) DocTree(c *gin.Context) {
	var docs []models.Document
	// 失败返回 500：读空与"本来就没有"在前端看起来一样，静默会隐藏 DB 故障。
	if err := a.DB.Select("id", "title", "parent_id", "sort", "private", "created_at", "updated_at", "view_count", "like_count").
		Where("kind = ? AND status = ?", models.KindDoc, models.StatusPublished).
		Order("sort ASC, id ASC").Find(&docs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	viewer := currentUser(c)
	hidden := map[uint]bool{}
	for _, id := range a.hiddenDocIDs(viewer) {
		hidden[id] = true
	}
	items := make([]gin.H, 0, len(docs))
	for _, d := range docs {
		if hidden[d.ID] {
			continue
		}
		items = append(items, gin.H{
			"id":        d.ID,
			"title":     d.Title,
			"parentID":  d.ParentID,
			"sort":      d.Sort,
			"private":   d.Private,
			"viewCount": d.ViewCount,
			"likeCount": d.LikeCount,
			"createdAt": d.CreatedAt,
			"updatedAt": d.UpdatedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *API) DocDetail(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var doc models.Document
	if err := a.DB.Preload("Category").Preload("Series").Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).First(&doc, id).Error; err != nil {
		// 硬 404：记录不存在（已删除或从未存在）。与"未发布"分开文案，
		// 分享链接失效时作者能判断是删了还是没发。
		fail(c, http.StatusNotFound, "内容不存在或已被删除")
		return
	}
	viewer := currentUser(c)
	if doc.Status != models.StatusPublished && !canEdit(viewer, &doc) {
		// 软 404 的源头就在这里：以前返回 200 空壳。未发布/已下架对无权限者
		// 必须也是 404，否则 SEO 会把草稿地址当成有效页面收录。
		fail(c, http.StatusNotFound, "内容未发布或已下架")
		return
	}
	if !a.canViewDocument(viewer, &doc) {
		if doc.Kind == models.KindDoc && a.docIsPrivate(doc.ID) {
			fail(c, http.StatusForbidden, "这是一篇私密文档，需要申请阅读")
		} else {
			fail(c, http.StatusNotFound, "内容不存在")
		}
		return
	}
	privateDoc := doc.Kind == models.KindDoc && a.docIsPrivate(doc.ID)

	liked, favorited, following := false, false, false
	if viewer != nil {
		var n int64
		a.DB.Model(&models.Like{}).Where("user_id = ? AND doc_id = ?", viewer.ID, doc.ID).Count(&n)
		liked = n > 0
		a.DB.Model(&models.Favorite{}).Where("user_id = ? AND doc_id = ?", viewer.ID, doc.ID).Count(&n)
		favorited = n > 0
		if viewer.ID != doc.AuthorID {
			a.DB.Model(&models.Follow{}).Where("follower_id = ? AND followee_id = ?", viewer.ID, doc.AuthorID).Count(&n)
			following = n > 0
		}
	}

	if doc.Status == models.StatusPublished && !privateDoc && (viewer == nil || viewer.ID != doc.AuthorID) {
		viewerKey := "anon:" + c.ClientIP()
		if viewer != nil {
			viewerKey = fmt.Sprintf("user:%d", viewer.ID)
		}
		if a.Cache.MarkView(c.Request.Context(), doc.ID, viewerKey, 30*time.Minute) {
			a.DB.Model(&models.Document{}).Where("id = ?", doc.ID).UpdateColumn("view_count", gorm.Expr("view_count + 1"))
			doc.ViewCount++
			now := time.Now()
			stat := models.DocDailyStat{DocID: doc.ID, Day: now.Format("2006-01-02"), Views: 1}
			if err := a.DB.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "doc_id"}, {Name: "day"}},
				DoUpdates: clause.Assignments(map[string]any{"views": gorm.Expr("views + 1"), "updated_at": now}),
			}).Create(&stat).Error; err != nil {
				log.Printf("写入每日阅读统计失败: %v", err)
			}
		}
	}
	if viewer != nil && viewer.ID != doc.AuthorID && doc.Status == models.StatusPublished && !privateDoc {
		a.recordHistory(viewer.ID, doc.ID)
	}

	// 近 24 小时阅读人数（按每日统计的 views 近似，供共读人数为 1 时的回退文案）。
	// 只给已发布且非私密的公开内容算，私密/草稿不暴露任何阅读量。
	recentViews := int64(0)
	if doc.Status == models.StatusPublished && !privateDoc {
		since := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
		a.DB.Model(&models.DocDailyStat{}).Where("doc_id = ? AND day >= ?", doc.ID, since).
			Select("COALESCE(SUM(views), 0)").Scan(&recentViews)
	}

	c.JSON(http.StatusOK, gin.H{
		"doc":             doc,
		"liked":           liked,
		"favorited":       favorited,
		"followingAuthor": following,
		"recentViews":     recentViews,
	})
}

func (a *API) DocEdit(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var doc models.Document
	if err := a.DB.First(&doc, id).Error; err != nil {
		fail(c, http.StatusNotFound, "内容不存在")
		return
	}
	if !canEdit(currentUser(c), &doc) {
		fail(c, http.StatusForbidden, "没有编辑权限")
		return
	}
	c.JSON(http.StatusOK, gin.H{"doc": doc})
}

func (a *API) DocCreate(c *gin.Context) {
	var in docInput
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	u := currentUser(c)
	// 幂等续传：批量发布重试会带同一 dedupe 键，命中则返回已建文档（200 + deduped）；
	// 命中载荷改了标题/正文时先用本次内容覆盖旧文档再返回，避免编辑被静默丢弃。
	// 尽力幂等，见 sanitizeDedupeKey 与 Document.DedupeKey 注释。
	dedupe := sanitizeDedupeKey(in.Dedupe)
	if dedupe != "" {
		var existing models.Document
		if err := a.DB.Where("author_id = ? AND dedupe_key = ?", u.ID, dedupe).First(&existing).Error; err == nil {
			changed, err := a.mergeDedupePayload(&existing, in)
			if err != nil {
				fail(c, http.StatusInternalServerError, "保存失败")
				return
			}
			a.DB.Preload("Author", func(db *gorm.DB) *gorm.DB {
				return db.Select("id", "username", "nickname", "bio", "role", "created_at")
			}).First(&existing, existing.ID)
			if changed {
				a.rebuildDocReferences(&existing)
				a.logAction(c, "更新内容", existing.Kind, existing.ID, existing.Title+"（续传覆盖）")
			}
			c.JSON(http.StatusOK, gin.H{"doc": existing, "deduped": true})
			return
		}
	}
	if in.Kind == "" {
		in.Kind = models.KindArticle
	}
	if !models.IsContentKind(in.Kind) {
		bad(c, "未知的内容类型")
		return
	}
	if in.Status != models.StatusDraft && in.Status != models.StatusScheduled && in.Status != models.StatusPublished {
		in.Status = models.StatusDraft
	}
	if in.Status != models.StatusScheduled {
		in.PublishAt = nil
	}
	in.Title = trim(in.Title)
	if runeLen(in.Title) < 1 || runeLen(in.Title) > 120 {
		bad(c, "标题长度需在 1-120 个字符之间")
		return
	}
	if (in.Status == models.StatusPublished || in.Status == models.StatusScheduled) && trim(in.Content) == "" {
		bad(c, "发布前请先填写正文")
		return
	}
	if err := validateSchedule(in.Status, in.PublishAt, nil); err != nil {
		bad(c, err.Error())
		return
	}
	if err := a.checkParent(in.Kind, in.ParentID, 0, u.ID, isSuperAdmin(u)); err != nil {
		bad(c, err.Error())
		return
	}
	categoryID, err := a.resolveCategory(in.Kind, in.CategoryID)
	if err != nil {
		bad(c, err.Error())
		return
	}
	seriesID, err := a.resolveSeries(in.Kind, in.SeriesID, u)
	if err != nil {
		bad(c, err.Error())
		return
	}
	abstract := trim(in.Abstract)
	if abstract == "" {
		abstract = plainText(in.Content, plainTextLimit)
	}
	// 摘要列是 varchar(500)：超长在 MySQL 严格模式下会直接写入失败，这里按字符截断。
	if runeLen(abstract) > 500 {
		abstract = string([]rune(abstract)[:500])
	}
	var attachments []models.Attachment
	if in.Attachments != nil {
		attachments, err = normalizeAttachments(*in.Attachments)
		if err != nil {
			bad(c, err.Error())
			return
		}
	}
	openComment := true
	if in.OpenComment != nil {
		openComment = *in.OpenComment
	}
	doc := models.Document{
		Kind:         in.Kind,
		Title:        in.Title,
		Abstract:     abstract,
		Content:      in.Content,
		Attachments:  attachments,
		AuthorID:     u.ID,
		ParentID:     in.ParentID,
		CategoryID:   categoryID,
		SeriesID:     seriesID,
		SeriesOrder:  maxInt(0, in.SeriesOrder),
		Tags:         normalizeTags(in.Tags),
		Status:       in.Status,
		PublishAt:    in.PublishAt,
		Private:      in.Kind == models.KindDoc && in.Private != nil && *in.Private,
		SearchHidden: in.Kind == models.KindDoc && in.SearchHidden != nil && *in.SearchHidden,
		OpenComment:  openComment,
		DedupeKey:    dedupe,
		Sort:         in.Sort,
	}
	// 文章增强字段仅对 article 生效；其它 kind 一律忽略，避免污染文档/资源。
	if in.Kind == models.KindArticle {
		if in.Runnable != nil {
			doc.Runnable = *in.Runnable
		}
		doc.RunnableConfig = sanitizeJSONString(in.RunnableConfig)
	}
	// 活文档（读者选中正文问 AI）对文章与文档都成立：两者都有正文渲染面。
	// 书单/报告/问答是清单型内容，不接受该开关。
	if in.Kind == models.KindArticle || in.Kind == models.KindDoc {
		if in.LiveDoc != nil {
			doc.LiveDoc = *in.LiveDoc
		}
		doc.LiveDocScope = sanitizeJSONString(in.LiveDocScope)
	}
	if in.Pinned != nil && *in.Pinned {
		doc.Pinned = true
	}
	if in.Status == models.StatusPublished {
		now := time.Now()
		doc.PublishedAt = &now
	}
	if err := a.DB.Create(&doc).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存失败")
		return
	}
	if !openComment {
		// 带默认值的布尔字段用零值创建时会被数据库默认值覆盖，这里显式落一次关闭状态。
		a.DB.Model(&doc).UpdateColumn("open_comment", false)
		doc.OpenComment = false
	}
	a.DB.Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).First(&doc, doc.ID)
	a.rebuildDocReferences(&doc)
	a.invalidateVisibility()
	a.logAction(c, "创建内容", doc.Kind, doc.ID, doc.Title+"（"+doc.Status+"）")
	c.JSON(http.StatusCreated, gin.H{"doc": doc})
}

func (a *API) DocUpdate(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var doc models.Document
	if err := a.DB.First(&doc, id).Error; err != nil {
		fail(c, http.StatusNotFound, "内容不存在")
		return
	}
	u := currentUser(c)
	if !canEdit(u, &doc) {
		fail(c, http.StatusForbidden, "没有编辑权限")
		return
	}
	var in docInput
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	if in.Kind != "" && in.Kind != doc.Kind {
		bad(c, "不能修改内容类型")
		return
	}
	in.Title = trim(in.Title)
	if runeLen(in.Title) < 1 || runeLen(in.Title) > 120 {
		bad(c, "标题长度需在 1-120 个字符之间")
		return
	}
	// 版本冲突：客户端带回自己看到的 updatedAt，与库里不一致说明期间有人改过。
	// 只在“已发布内容的实际更新”上拦；草稿缓冲（draftOnly）允许多人接力，不拦。
	if !in.DraftOnly && in.ExpectedUpdatedAt != "" {
		// RFC3339Nano：JSON 里的时间带小数秒，用 time.RFC3339 解析会静默失败（布局不含小数），
		// 冲突检测就形同虚设。
		if expected, err := time.Parse(time.RFC3339Nano, in.ExpectedUpdatedAt); err == nil {
			// 容差 2ms：数据库往返可能让同一版本的时间戳舍入略有出入，
		// 但真正的"别人改过"至少差一个写入周期，远大于此。
		if doc.UpdatedAt.Sub(expected).Abs() > 2*time.Millisecond {
				c.JSON(http.StatusConflict, gin.H{
					"error":     "这篇内容在你编辑期间已被更新，请刷新后再改，避免覆盖别人的修改",
					"conflict":  true,
					"updatedAt": doc.UpdatedAt.Format(time.RFC3339),
				})
				return
			}
		}
	}
	if in.Status != models.StatusDraft && in.Status != models.StatusScheduled && in.Status != models.StatusPublished {
		in.Status = doc.Status
	}
	if in.Status == models.StatusScheduled && in.PublishAt == nil {
		in.PublishAt = doc.PublishAt
	}
	if in.Status != models.StatusScheduled {
		in.PublishAt = nil
	}
	if (in.Status == models.StatusPublished || in.Status == models.StatusScheduled) && trim(in.Content) == "" {
		bad(c, "发布前请先填写正文")
		return
	}
	if err := validateSchedule(in.Status, in.PublishAt, doc.PublishAt); err != nil {
		bad(c, err.Error())
		return
	}
	if err := a.checkParent(doc.Kind, in.ParentID, doc.ID, doc.AuthorID, isSuperAdmin(u)); err != nil {
		bad(c, err.Error())
		return
	}
	categoryID, err := a.resolveCategory(doc.Kind, in.CategoryID)
	if err != nil {
		bad(c, err.Error())
		return
	}
	seriesID, err := a.resolveSeries(doc.Kind, in.SeriesID, u)
	if err != nil {
		bad(c, err.Error())
		return
	}
	abstract := trim(in.Abstract)
	if abstract == "" {
		abstract = plainText(in.Content, plainTextLimit)
	}
	// 摘要列是 varchar(500)：超长在 MySQL 严格模式下会直接写入失败，这里按字符截断。
	if runeLen(abstract) > 500 {
		abstract = string([]rune(abstract)[:500])
	}
	var attachments []models.Attachment
	if in.Attachments != nil {
		attachments, err = normalizeAttachments(*in.Attachments)
		if err != nil {
			bad(c, err.Error())
			return
		}
	}
	// 已发布内容的「只写缓冲」：不改线上正文，只把这次的标题/摘要/正文/标签存进
	// Draft* 字段，线上内容读者看到的仍然是原样。零风险地保存改稿。
	if in.DraftOnly {
		now := time.Now()
		if err := a.DB.Model(&models.Document{}).Where("id = ?", doc.ID).Updates(map[string]any{
			"draft_title":      in.Title,
			"draft_abstract":   abstract,
			"draft_content":    in.Content,
			"draft_tags":       normalizeTags(in.Tags),
			"draft_updated_at": &now,
			"draft_updated_by": u.ID,
		}).Error; err != nil {
			fail(c, http.StatusInternalServerError, "保存草稿失败")
			return
		}
		a.DB.First(&doc, doc.ID)
		c.JSON(http.StatusOK, gin.H{"doc": doc, "draftSaved": true})
		return
	}

	changed := a.documentChanged(&doc, in, abstract, categoryID)
	if !changed && in.Attachments != nil && !sameAttachments(doc.Attachments, attachments) {
		changed = true
	}
	if changed {
		if err := a.saveRevision(&doc, u); err != nil {
			fail(c, http.StatusInternalServerError, "保存历史版本失败")
			return
		}
	}
	doc.Title = in.Title
	doc.Abstract = abstract
	doc.Content = in.Content
	doc.Tags = normalizeTags(in.Tags)
	doc.Status = in.Status
	doc.PublishAt = in.PublishAt
	doc.ParentID = in.ParentID
	doc.CategoryID = categoryID
	doc.SeriesID = seriesID
	doc.SeriesOrder = maxInt(0, in.SeriesOrder)
	doc.Sort = in.Sort
	reprivatize := false
	fields := []string{"title", "abstract", "content", "tags", "status", "publish_at", "parent_id", "category_id", "series_id", "series_order", "sort"}
	// 正式保存即视作把缓冲落地：清掉 Draft*，避免旧的未发布稿残留在详情接口里。
	doc.DraftTitle = ""
	doc.DraftAbstract = ""
	doc.DraftContent = ""
	doc.DraftTags = nil
	doc.DraftUpdatedAt = nil
	doc.DraftUpdatedBy = 0
	fields = append(fields, "draft_title", "draft_abstract", "draft_content", "draft_tags", "draft_updated_at", "draft_updated_by")
	if in.Attachments != nil {
		doc.Attachments = attachments
		fields = append(fields, "attachments")
	}
	if doc.Kind == models.KindDoc && in.Private != nil {
		// 需在赋值前留存旧值：只有本次由公开转私密才回收授权。
		reprivatize = !doc.Private && *in.Private
		doc.Private = *in.Private
		fields = append(fields, "private")
	}
	if doc.Kind == models.KindDoc && in.SearchHidden != nil {
		doc.SearchHidden = *in.SearchHidden
		fields = append(fields, "search_hidden")
	}
	if in.OpenComment != nil {
		doc.OpenComment = *in.OpenComment
		fields = append(fields, "open_comment")
	}
	if in.Pinned != nil {
		doc.Pinned = *in.Pinned
		fields = append(fields, "pinned")
	}
	if doc.Kind == models.KindArticle {
		if in.Runnable != nil {
			doc.Runnable = *in.Runnable
			fields = append(fields, "runnable")
		}
		if in.RunnableConfig != "" {
			doc.RunnableConfig = sanitizeJSONString(in.RunnableConfig)
			fields = append(fields, "runnable_config")
		}
	}
	// 活文档开关对文章与文档都生效（与 DocCreate 同口径）。
	if doc.Kind == models.KindArticle || doc.Kind == models.KindDoc {
		if in.LiveDoc != nil {
			doc.LiveDoc = *in.LiveDoc
			fields = append(fields, "live_doc")
		}
		if in.LiveDocScope != "" {
			doc.LiveDocScope = sanitizeJSONString(in.LiveDocScope)
			fields = append(fields, "live_doc_scope")
		}
	}
	if in.Status == models.StatusPublished && doc.PublishedAt == nil {
		now := time.Now()
		doc.PublishedAt = &now
		fields = append(fields, "published_at")
	}
	// 重新私密与撤销授权必须同事务提交，避免出现"已私密但仍持有 approved 行"的窗口。
	var revokedRequests []models.DocAccessRequest
	if err := a.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&doc).Select(fields).Updates(doc).Error; err != nil {
			return err
		}
		if !reprivatize {
			return nil
		}
		if err := tx.Where("doc_id = ? AND status = ?", doc.ID, models.AccessApproved).
			Find(&revokedRequests).Error; err != nil {
			return err
		}
		if len(revokedRequests) == 0 {
			return nil
		}
		requestIDs := make([]uint, 0, len(revokedRequests))
		for _, r := range revokedRequests {
			requestIDs = append(requestIDs, r.ID)
		}
		now := time.Now()
		return tx.Model(&models.DocAccessRequest{}).Where("id IN ?", requestIDs).
			Updates(map[string]any{"status": models.AccessCancelled, "handled_at": now}).Error
	}); err != nil {
		fail(c, http.StatusInternalServerError, "保存失败")
		return
	}
	for _, r := range revokedRequests {
		a.notify(c, r.RequesterID, u.ID, models.NotifyAccessResult, &doc, "文档已重新设为私密，原授权已失效")
	}
	a.DB.Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).First(&doc, doc.ID)
	a.rebuildDocReferences(&doc)
	a.invalidateVisibility()
	a.logAction(c, "更新内容", doc.Kind, doc.ID, doc.Title+"（"+doc.Status+"）")
	c.JSON(http.StatusOK, gin.H{"doc": doc})
}

func (a *API) docAndDescendants(id uint) ([]uint, error) {
	ids := []uint{id}
	frontier := []uint{id}
	for depth := 0; depth < 30 && len(frontier) > 0; depth++ {
		var children []uint
		if err := a.DB.Model(&models.Document{}).Where("parent_id IN ?", frontier).Pluck("id", &children).Error; err != nil {
			return nil, err
		}
		if len(children) == 0 {
			break
		}
		ids = append(ids, children...)
		frontier = children
	}
	return ids, nil
}

func deleteDocumentsTx(tx *gorm.DB, ids []uint) error {
	if len(ids) == 0 {
		return nil
	}
	var commentIDs []uint
	if err := tx.Model(&models.Comment{}).Where("doc_id IN ?", ids).Pluck("id", &commentIDs).Error; err != nil {
		return err
	}
	// GORM 不会因单条语句失败自动回滚，逐个检查错误，避免父表删掉、子表残留。
	if len(commentIDs) > 0 {
		if err := tx.Where("comment_id IN ?", commentIDs).Delete(&models.CommentLike{}).Error; err != nil {
			return err
		}
	}
	for _, model := range []any{
		&models.Comment{}, &models.Like{}, &models.Favorite{}, &models.Notification{},
		&models.DocDailyStat{}, &models.DocumentRevision{}, &models.DocAccessRequest{},
		&models.ViewHistory{},
	} {
		if err := tx.Where("doc_id IN ?", ids).Delete(model).Error; err != nil {
			return err
		}
	}
	// 反向引用表的外键列是 source_id，不在上面的 doc_id 清单里，需单独清理。
	if err := tx.Where("source_id IN ?", ids).Delete(&models.DocReference{}).Error; err != nil {
		return err
	}
	// 针对这些文档的勘误也一并清理，否则后台审核队列里会一直挂着指向已删文章的错误报告。
	if err := tx.Where("document_id IN ?", ids).Delete(&models.Erratum{}).Error; err != nil {
		return err
	}
	if err := tx.Where("id IN ?", ids).Delete(&models.Document{}).Error; err != nil {
		return err
	}
	// 策展条目用 JSON 存在 collections.items 里，没有外键；必须逐条扫描并剔除
	// 被删文档的条目，并把因此变空的合集一并删除，否则公开页会出现点进去 404 的死条目。
	return pruneCollectionItemsTx(tx, ids)
}

// pruneCollectionItemsTx 把引用被删内容的策展条目剔除；整条合集清零时删除该合集。
func pruneCollectionItemsTx(tx *gorm.DB, docIDs []uint) error {
	if len(docIDs) == 0 {
		return nil
	}
	gone := make(map[uint]bool, len(docIDs))
	for _, id := range docIDs {
		gone[id] = true
	}
	var cols []models.Collection
	if err := tx.Select("id", "items").Find(&cols).Error; err != nil {
		return err
	}
	for _, col := range cols {
		kept := make([]models.CollectionItem, 0, len(col.Items))
		changed := false
		for _, item := range col.Items {
			// 只处理 article/doc 条目；media 条目指向媒体资产，不走文档删除。
			if (item.Kind == models.KindArticle || item.Kind == models.KindDoc) && gone[item.ID] {
				changed = true
				continue
			}
			kept = append(kept, item)
		}
		if !changed {
			continue
		}
		if len(kept) == 0 {
			if err := tx.Where("id = ?", col.ID).Delete(&models.Collection{}).Error; err != nil {
				return err
			}
			continue
		}
		// Update/UpdateColumn 都不会触发 serializer:json（只有模型字段赋值才走），
		// 这里手动序列化再写列，否则驱动会报「unsupported type CollectionItem」。
		payload, err := json.Marshal(kept)
		if err != nil {
			return err
		}
		if err := tx.Model(&models.Collection{}).Where("id = ?", col.ID).UpdateColumn("items", string(payload)).Error; err != nil {
			return err
		}
	}
	return nil
}

func (a *API) deleteDocuments(ids []uint) error {
	err := a.DB.Transaction(func(tx *gorm.DB) error {
		return deleteDocumentsTx(tx, ids)
	})
	if err == nil {
		a.invalidateVisibility()
	}
	return err
}

func (a *API) DocDelete(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var doc models.Document
	if err := a.DB.First(&doc, id).Error; err != nil {
		fail(c, http.StatusNotFound, "内容不存在")
		return
	}
	if !canEdit(currentUser(c), &doc) {
		fail(c, http.StatusForbidden, "没有删除权限")
		return
	}
	ids, err := a.docAndDescendants(doc.ID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除失败")
		return
	}
	if err := a.deleteDocuments(ids); err != nil {
		fail(c, http.StatusInternalServerError, "删除失败")
		return
	}
	a.DB.Model(&models.UserSetting{}).Where("featured_doc_id = ?", doc.ID).UpdateColumn("featured_doc_id", nil)
	a.logAction(c, "删除内容", doc.Kind, doc.ID, doc.Title)
	c.JSON(http.StatusOK, gin.H{"ok": true, "deleted": len(ids)})
}

func (a *API) MyDocs(c *gin.Context) {
	u := currentUser(c)
	page, size := pageParams(c)
	kind := c.Query("kind")
	status := c.Query("status")
	q := a.DB.Model(&models.Document{}).Where("author_id = ?", u.ID)
	if models.IsContentKind(kind) {
		q = q.Where("kind = ?", kind)
	} else {
		// 不传或非法 kind 时收敛到文章+文档：资源型 kind 走各自的专用列表，
		// 管理者在 /admin/docs 才有全量视图。
		q = q.Where("kind IN ?", models.CoreKinds())
	}
	if status == models.StatusDraft || status == models.StatusScheduled || status == models.StatusPublished {
		q = q.Where("status = ?", status)
	}
	if kind != models.KindArticle {
		if hidden := a.hiddenDocIDs(u); len(hidden) > 0 {
			q = q.Where("id NOT IN ?", hidden)
		}
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	var docs []models.Document
	if err := q.Preload("Category").Preload("Series").Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Order("updated_at DESC").Offset((page - 1) * size).Limit(size).Find(&docs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	blankContent(docs)
	c.JSON(http.StatusOK, gin.H{"items": docs, "total": total, "page": page, "pageSize": size})
}

func (a *API) MyFavorites(c *gin.Context) {
	u := currentUser(c)
	page, size := pageParams(c)
	folderID := trim(c.Query("folderID"))
	q := a.DB.Model(&models.Favorite{}).Where("user_id = ?", u.ID)
	if folderID != "" {
		if id, err := strconv.ParseUint(folderID, 10, 64); err == nil && id > 0 {
			q = q.Where("folder_id = ?", uint(id))
		}
	}
	if hidden := a.hiddenDocIDs(u); len(hidden) > 0 {
		q = q.Where("doc_id NOT IN ?", hidden)
	}
	// 计数与列表同口径：只算"已发布或本人作者"的收藏对象。若只在 items 查询里过滤，
	// 他人收藏转草稿后 total 仍计它，会出现角标数≠列表条数、翻页翻到空页。
	visibleDocs := a.DB.Model(&models.Document{}).Select("id").
		Where("status = ? OR author_id = ?", models.StatusPublished, u.ID)
	q = q.Where("doc_id IN (?)", visibleDocs)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	var favs []models.Favorite
	if err := q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&favs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	ids := make([]uint, 0, len(favs))
	for _, f := range favs {
		ids = append(ids, f.DocID)
	}
	items := make([]models.Document, 0, len(ids))
	if len(ids) > 0 {
		var docs []models.Document
		// 与 total 同口径：转草稿/下架的他人文档不再展示（点开必 404），
		// 但作者收藏自己的草稿仍可见。
		if err := a.DB.Preload("Category").Preload("Author", func(db *gorm.DB) *gorm.DB {
			return db.Select("id", "username", "nickname", "bio", "role", "created_at")
		}).Where("id IN ? AND (status = ? OR author_id = ?)", ids, models.StatusPublished, u.ID).Find(&docs).Error; err != nil {
			fail(c, http.StatusInternalServerError, "读取失败")
			return
		}
		byID := map[uint]models.Document{}
		for _, d := range docs {
			byID[d.ID] = d
		}
		for _, id := range ids {
			if d, ok := byID[id]; ok {
				d.Content = ""
				items = append(items, d)
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
