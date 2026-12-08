package handlers

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// 外链作品：卡片指向站外（图解长文 / 精读报告托管在七牛），folio 只存元数据。
// 与 media_assets 不同，这里没有文件、没有上传；与 Project 不同，语义是
// 「在别处发布的作品」而不是「我做的项目」。

type workInput struct {
	Channel   string   `json:"channel"`
	Title     string   `json:"title"`
	Summary   string   `json:"summary"`
	SourceURL string   `json:"sourceURL"`
	CoverURL  string   `json:"coverURL"`
	Origin    string   `json:"origin"`
	Tags      []string `json:"tags"`
	DedupeKey string   `json:"dedupeKey"`
	// 指针字段：nil 表示本次没提，不改。
	Visible     *bool  `json:"visible"`
	Sort        *int   `json:"sort"`
	PublishedAt string `json:"publishedAt"` // RFC3339，空表示不设置
}

const (
	workSummaryLimit = 500
	workOriginLimit  = 200
)

// normalizeWorkInput 校验并清洗入参：频道必须合法，标题非空，
// 外链必须是 http(s)（拒绝 javascript:、data: 等可执行协议）。
func normalizeWorkInput(in *workInput) error {
	in.Channel = strings.ToLower(trim(in.Channel))
	if !models.IsWorkChannel(in.Channel) {
		return errBadInput("未知的作品频道")
	}
	in.Title = trim(in.Title)
	if runeLen(in.Title) < 1 || runeLen(in.Title) > 200 {
		return errBadInput("标题长度需在 1-200 个字符之间")
	}
	in.Summary = clipRunesStr(trim(in.Summary), workSummaryLimit)
	in.Origin = clipRunesStr(trim(in.Origin), workOriginLimit)
	// 外链与封面只接受 http/https 绝对地址；cleanLink 对其它协议返回空串。
	in.SourceURL = cleanLink(in.SourceURL)
	in.Tags = normalizeTags(in.Tags)
	if in.SourceURL == "" {
		return errBadInput("请填写有效的作品外链（http/https）")
	}
	in.CoverURL = cleanLink(in.CoverURL)
	return nil
}

type badInputError string

func (e badInputError) Error() string { return string(e) }
func errBadInput(msg string) error    { return badInputError(msg) }

// findWorks 统一读作品列表。参数是所有读接口共用的过滤条件：
//   - visibleOnly：公开列表只回可见项；后台列表传 false。
//   - channel：空串=全部频道。
//   - tag：按标签粗筛，空串=不筛。
//
// 先走常规 Find；若因某行 tags 不是合法 JSON 而反序列化失败，就改用全新查询
// （Table 显式解绑 ExternalWork 模型、tags 当字符串读）兜底：坏值降级成按空白/逗号
// 切分，并顺手回写成合法 JSON。这样一行脏数据不会让整面作品墙 500。
func (a *API) findWorks(visibleOnly bool, channel, tag, order string) ([]models.ExternalWork, error) {
	build := func(db *gorm.DB) *gorm.DB {
		q := db
		if visibleOnly {
			q = q.Where("visible = ?", true)
		}
		if channel != "" {
			q = q.Where("channel = ?", channel)
		}
		if tag != "" {
			q = q.Where(`tags LIKE ? ESCAPE '!'`, tagPattern(tag))
		}
		return q.Order(order)
	}

	var items []models.ExternalWork
	if err := build(a.DB.Model(&models.ExternalWork{})).Find(&items).Error; err == nil {
		return items, nil
	}

	type row struct {
		ID          uint
		Channel     string
		Title       string
		Summary     string
		SourceURL   string
		CoverURL    string
		Origin      string
		DedupeKey   string
		TagsRaw     *string
		Visible     bool
		Sort        int
		PublishedAt *time.Time
		CreatedAt   time.Time
	}
	var rows []row
	// 全新 Table 查询：没有 ExternalWork 模型绑定，Scan 到自定义 row 不走 serializer。
	scan := build(a.DB.Table("external_works")).Select(
		"id, channel, title, summary, source_url, cover_url, origin, dedupe_key, " +
			"NULLIF(tags, '') AS tags_raw, visible, sort, published_at, created_at",
	).Scan(&rows)
	if scan.Error != nil {
		return nil, scan.Error
	}
	items = make([]models.ExternalWork, 0, len(rows))
	for _, r := range rows {
		raw := ""
		if r.TagsRaw != nil {
			raw = *r.TagsRaw
		}
		tags := tolerantTags(raw)
		items = append(items, models.ExternalWork{
			Base:        models.Base{ID: r.ID, CreatedAt: r.CreatedAt},
			Channel:     r.Channel,
			Title:       r.Title,
			Summary:     r.Summary,
			SourceURL:   r.SourceURL,
			CoverURL:    r.CoverURL,
			Origin:      r.Origin,
			Tags:        tags,
			DedupeKey:   r.DedupeKey,
			Visible:     r.Visible,
			Sort:        r.Sort,
			PublishedAt: r.PublishedAt,
		})
		if fixed, err := json.Marshal(tags); err == nil && string(fixed) != raw {
			a.DB.Table("external_works").Where("id = ?", r.ID).UpdateColumn("tags", string(fixed))
		}
	}
	return items, nil
}

// tolerantTags 把可能不是合法 JSON 数组的 tags 文本降级成 []string：
// 合法数组直接解析；否则按空白/逗号切成标签；空值返回空切片。
func tolerantTags(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return []string{}
	}
	var arr []string
	if json.Unmarshal([]byte(raw), &arr) == nil {
		return normalizeTags(arr)
	}
	return normalizeTags(strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == '，' || r == ' ' || r == '\t'
	}))
}

// WorkList 公开列表：按频道过滤，只回 visible，置顶排序（sort 小在前）与发布时间倒序。
func (a *API) WorkList(c *gin.Context) {
	channel := strings.ToLower(trim(c.Query("channel")))
	if channel != "" && !models.IsWorkChannel(channel) {
		bad(c, "未知的作品频道")
		return
	}
	items, err := a.findWorks(true, channel, trim(c.Query("tag")),
		"sort ASC, COALESCE(published_at, created_at) DESC, id DESC")
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取作品失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// AdminWorkList 后台列表：含隐藏项，按频道可选过滤。
func (a *API) AdminWorkList(c *gin.Context) {
	channel := strings.ToLower(trim(c.Query("channel")))
	if channel != "" && !models.IsWorkChannel(channel) {
		bad(c, "未知的作品频道")
		return
	}
	items, err := a.findWorks(false, channel, "",
		"channel ASC, sort ASC, COALESCE(published_at, created_at) DESC, id DESC")
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取作品失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *API) WorkCreate(c *gin.Context) {
	var in workInput
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	if err := normalizeWorkInput(&in); err != nil {
		bad(c, err.Error())
		return
	}
	work := models.ExternalWork{
		Channel:   in.Channel,
		Title:     in.Title,
		Summary:   in.Summary,
		SourceURL: in.SourceURL,
		CoverURL:  in.CoverURL,
		Origin:    in.Origin,
		Tags:      in.Tags,
		DedupeKey: sanitizeWorkKey(in.DedupeKey),
		Visible:   true,
	}
	if in.Visible != nil {
		work.Visible = *in.Visible
	}
	if in.Sort != nil {
		work.Sort = *in.Sort
	}
	work.PublishedAt = parseWorkTime(in.PublishedAt)
	if err := a.DB.Create(&work).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存作品失败")
		return
	}
	a.logAction(c, "新增作品", "work", work.ID, work.Title)
	c.JSON(http.StatusCreated, gin.H{"work": work})
}

func (a *API) WorkUpdate(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var work models.ExternalWork
	if err := a.DB.First(&work, id).Error; err != nil {
		fail(c, http.StatusNotFound, "作品不存在")
		return
	}
	var in workInput
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	// 更新时频道与标题允许沿用旧值：前端编辑若没带这两个字段，不该被误判为空。
	if trim(in.Channel) == "" {
		in.Channel = work.Channel
	}
	if trim(in.Title) == "" {
		in.Title = work.Title
	}
	if trim(in.SourceURL) == "" {
		in.SourceURL = work.SourceURL
	}
	if err := normalizeWorkInput(&in); err != nil {
		bad(c, err.Error())
		return
	}
	updates := map[string]any{
		"channel":    in.Channel,
		"title":      in.Title,
		"summary":    in.Summary,
		"source_url": in.SourceURL,
		"cover_url":  in.CoverURL,
		"origin":     in.Origin,
		"tags":       in.Tags,
	}
	if in.Visible != nil {
		updates["visible"] = *in.Visible
	}
	if in.Sort != nil {
		updates["sort"] = *in.Sort
	}
	if in.PublishedAt != "" {
		updates["published_at"] = parseWorkTime(in.PublishedAt)
	}
	if err := a.DB.Model(&work).Updates(updates).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存作品失败")
		return
	}
	a.DB.First(&work, id)
	a.logAction(c, "更新作品", "work", work.ID, work.Title)
	c.JSON(http.StatusOK, gin.H{"work": work})
}

func (a *API) WorkDelete(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var work models.ExternalWork
	if err := a.DB.First(&work, id).Error; err != nil {
		fail(c, http.StatusNotFound, "作品不存在")
		return
	}
	if err := a.DB.Delete(&work).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除作品失败")
		return
	}
	a.logAction(c, "删除作品", "work", work.ID, work.Title)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// WorkPublish 是给 illustrated-book 推送用的幂等入口（StaffOnly）：
// 带 dedupeKey 时按它 upsert，重复发布同一作品只更新元数据。
func (a *API) WorkPublish(c *gin.Context) {
	var in workInput
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	if err := normalizeWorkInput(&in); err != nil {
		bad(c, err.Error())
		return
	}
	key := sanitizeWorkKey(in.DedupeKey)
	if key == "" {
		// 没给 dedupeKey 时用 sourceURL 兜底去重，避免同一链接被反复推成多张卡。
		key = sanitizeWorkKey(in.Channel + ":" + in.SourceURL)
	}
	var existing models.ExternalWork
	if err := a.DB.Where("dedupe_key = ?", key).First(&existing).Error; err == nil {
		// tags 是 serializer:json 的 text 列：map 形式 Updates 不触发序列化器，
		// 直接塞 []string 会把裸值（如「测试」）写进列，下次读取反序列化失败 → 整墙 500。
		// 这里像 docs.go 处理 Collection.items 那样手动 marshal。空标签写成 "[]"，不写 NULL。
		tagsPayload, err := json.Marshal(normalizeTags(in.Tags))
		if err != nil {
			fail(c, http.StatusInternalServerError, "保存作品失败")
			return
		}
		updates := map[string]any{
			"channel":    in.Channel,
			"title":      in.Title,
			"summary":    in.Summary,
			"source_url": in.SourceURL,
			"cover_url":  in.CoverURL,
			"origin":     in.Origin,
			"tags":       string(tagsPayload),
		}
		if t := parseWorkTime(in.PublishedAt); t != nil {
			updates["published_at"] = t
		}
		if err := a.DB.Model(&existing).Updates(updates).Error; err != nil {
			fail(c, http.StatusInternalServerError, "保存作品失败")
			return
		}
		a.DB.First(&existing, existing.ID)
		c.JSON(http.StatusOK, gin.H{"work": existing, "updated": true})
		return
	}
	work := models.ExternalWork{
		Channel:     in.Channel,
		Title:       in.Title,
		Summary:     in.Summary,
		SourceURL:   in.SourceURL,
		CoverURL:    in.CoverURL,
		Origin:      in.Origin,
		Tags:        in.Tags,
		DedupeKey:   key,
		Visible:     in.Visible == nil || *in.Visible,
		PublishedAt: parseWorkTime(in.PublishedAt),
	}
	if in.Sort != nil {
		work.Sort = *in.Sort
	}
	if err := a.DB.Create(&work).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存作品失败")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"work": work, "created": true})
}

// sanitizeWorkKey 把去重键收敛成安全字符，避免外部值里的奇怪内容进索引。
func sanitizeWorkKey(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range raw {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == ':', r == '/', r == '.':
			b.WriteRune(r)
		}
	}
	out := b.String()
	if len(out) > 128 {
		out = out[:128]
	}
	return out
}

// parseWorkTime 解析 RFC3339（含小数秒）时间串；空串或非法值返回 nil。
func parseWorkTime(raw string) *time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return nil
	}
	return &t
}
