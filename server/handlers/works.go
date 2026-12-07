package handlers

import (
	"net/http"
	"strings"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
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

// WorkList 公开列表：按频道过滤，只回 visible，置顶排序（sort 小在前）与发布时间倒序。
func (a *API) WorkList(c *gin.Context) {
	channel := strings.ToLower(trim(c.Query("channel")))
	q := a.DB.Model(&models.ExternalWork{}).Where("visible = ?", true)
	if channel != "" {
		if !models.IsWorkChannel(channel) {
			bad(c, "未知的作品频道")
			return
		}
		q = q.Where("channel = ?", channel)
	}
	if tag := trim(c.Query("tag")); tag != "" {
		q = q.Where(`tags LIKE ? ESCAPE '!'`, tagPattern(tag))
	}
	var items []models.ExternalWork
	if err := q.Order("sort ASC, COALESCE(published_at, created_at) DESC, id DESC").Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取作品失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// AdminWorkList 后台列表：含隐藏项，按频道可选过滤。
func (a *API) AdminWorkList(c *gin.Context) {
	channel := strings.ToLower(trim(c.Query("channel")))
	q := a.DB.Model(&models.ExternalWork{})
	if channel != "" {
		if !models.IsWorkChannel(channel) {
			bad(c, "未知的作品频道")
			return
		}
		q = q.Where("channel = ?", channel)
	}
	var items []models.ExternalWork
	if err := q.Order("channel ASC, sort ASC, COALESCE(published_at, created_at) DESC, id DESC").Find(&items).Error; err != nil {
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
		updates := map[string]any{
			"channel":    in.Channel,
			"title":      in.Title,
			"summary":    in.Summary,
			"source_url": in.SourceURL,
			"cover_url":  in.CoverURL,
			"origin":     in.Origin,
			"tags":       in.Tags,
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
