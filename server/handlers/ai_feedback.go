package handlers

import (
	"net/http"
	"strings"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (a *API) AIFeedback(c *gin.Context) {
	me := currentUser(c)
	// 反馈表只进不出，按用户限流，避免高频刷接口把库撑大。
	if ok, retry := a.Limiter.Allow(userRateKey("ai-feedback", me.ID), 30, 10*time.Minute); !ok {
		tooMany(c, retry)
		return
	}
	var in struct {
		Provider string `json:"provider"`
		Model    string `json:"model"`
		Question string `json:"question"`
		Answer   string `json:"answer"`
		Helpful  bool   `json:"helpful"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	in.Provider = trim(in.Provider)
	in.Model = trim(in.Model)
	in.Question = trim(in.Question)
	in.Answer = trim(in.Answer)
	if in.Provider == "" || in.Model == "" || in.Question == "" || in.Answer == "" {
		bad(c, "反馈内容不完整")
		return
	}
	feedback := models.AIFeedback{
		UserID:   me.ID,
		Provider: clipText(in.Provider, 32),
		Model:    clipText(in.Model, 100),
		Question: clipText(in.Question, 500),
		Answer:   clipText(in.Answer, 800),
		Helpful:  in.Helpful,
	}
	if err := a.DB.Create(&feedback).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存反馈失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// 列表折叠态的摘要长度。question/answer 本身在写入时已 clipText 到 500/800，
// 所以列表里给的是可展开的全文，另附 *Excerpt 供后台列表默认折叠显示。
const (
	adminFeedbackQuestionClip = 120
	adminFeedbackAnswerClip   = 160
)

// AdminAIFeedback 让「AI 反馈」从只写名单变成可读的后台列表：
// 分页列表（带提问者昵称）+ 有用/无用/总量与按 provider 分组的汇总，供运营判断检索质量。
func (a *API) AdminAIFeedback(c *gin.Context) {
	page, size := pageParams(c)

	// 列表按 helpful 过滤；summary 始终是全量口径，方便对比「只看无用」与整体有用率。
	filtered := a.DB.Model(&models.AIFeedback{})
	if raw := trim(c.Query("helpful")); raw != "" {
		switch strings.ToLower(raw) {
		case "true", "1":
			filtered = filtered.Where("ai_feedback.helpful = ?", true)
		case "false", "0":
			filtered = filtered.Where("ai_feedback.helpful = ?", false)
		default:
			bad(c, "helpful 只接受 true 或 false")
			return
		}
	}

	var total int64
	if err := filtered.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取 AI 反馈失败")
		return
	}

	var rows []struct {
		models.AIFeedback
		Username string
		Nickname string
	}
	// 反馈者昵称走 LEFT JOIN：用户被删后反馈仍在，列表不能因为 JOIN 不到人就整页消失。
	if err := filtered.Session(&gorm.Session{}).
		Select("ai_feedback.*, users.username AS username, users.nickname AS nickname").
		Joins("LEFT JOIN users ON users.id = ai_feedback.user_id").
		Order("ai_feedback.id DESC").
		Offset((page - 1) * size).Limit(size).
		Scan(&rows).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取 AI 反馈失败")
		return
	}

	summary, err := a.aiFeedbackSummary()
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取 AI 反馈汇总失败")
		return
	}

	items := make([]gin.H, 0, len(rows))
	for _, row := range rows {
		items = append(items, gin.H{
			"id":       row.ID,
			"userID":   row.UserID,
			"username": row.Username,
			"nickname": row.Nickname,
			"provider": row.Provider,
			"model":    row.Model,
			// question/answer 给全文（写入时已截到 500/800），*Excerpt 给折叠态摘要，
			// 后台列表默认显示摘要，点开某条再展示全文。
			"question":        row.Question,
			"answer":          row.Answer,
			"questionExcerpt": clipText(row.Question, adminFeedbackQuestionClip),
			"answerExcerpt":   clipText(row.Answer, adminFeedbackAnswerClip),
			"helpful":         row.Helpful,
			"createdAt":       row.CreatedAt,
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"items":    items,
		"total":    total,
		"page":     page,
		"pageSize": size,
		"summary":  summary,
	})
}

// aiFeedbackSummary 汇总全量反馈：总数、有用数、无用数、有用率与按 provider 的分组计数。
func (a *API) aiFeedbackSummary() (gin.H, error) {
	var total, helpful int64
	// 用 SUM(CASE) 而不是两次 Count：SQLite/MySQL 都支持，且数据量小不必拆查询。
	if err := a.DB.Model(&models.AIFeedback{}).
		Select("COUNT(*) AS total, COALESCE(SUM(CASE WHEN helpful THEN 1 ELSE 0 END), 0) AS helpful").
		Row().Scan(&total, &helpful); err != nil {
		return nil, err
	}
	var groups []struct {
		Provider string
		Total    int64
		Helpful  int64
	}
	if err := a.DB.Model(&models.AIFeedback{}).
		Select("provider, COUNT(*) AS total, COALESCE(SUM(CASE WHEN helpful THEN 1 ELSE 0 END), 0) AS helpful").
		Group("provider").
		Order("total DESC").
		Scan(&groups).Error; err != nil {
		return nil, err
	}
	byProvider := make([]gin.H, 0, len(groups))
	for _, group := range groups {
		byProvider = append(byProvider, gin.H{
			"provider":  group.Provider,
			"total":     group.Total,
			"helpful":   group.Helpful,
			"unhelpful": group.Total - group.Helpful,
		})
	}
	var rate float64
	if total > 0 {
		rate = float64(helpful) / float64(total)
	}
	return gin.H{
		"total":       total,
		"helpful":     helpful,
		"unhelpful":   total - helpful,
		"helpfulRate": rate,
		"byProvider":  byProvider,
	}, nil
}
