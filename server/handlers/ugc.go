package handlers

import (
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// notifyModeration 给 UGC 作者推送审核/回答结果通知（走现有通知通道，尊重用户设置）。
func (a *API) notifyModeration(c *gin.Context, userID uint, content string) {
	if userID == 0 {
		return
	}
	n := models.Notification{UserID: userID, Type: models.NotifyModeration, Content: content}
	if err := a.DB.Create(&n).Error; err != nil {
		return
	}
	a.Hub.send([]uint{userID}, gin.H{
		"type":    "notification",
		"payload": gin.H{"id": n.ID, "userID": n.UserID, "type": n.Type, "content": n.Content, "read": n.Read},
	})
}

// clipRunesStr 复用 clipRunes 的语义，但独立命名避免与 media.go 的 clipRunes 语义耦合。
func clipRunesStr(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// ---------------- 留言墙 ----------------

// ShoutList 只返回 status=approved 的留言，按创建时间倒序。内容纯文本。
func (a *API) ShoutList(c *gin.Context) {
	page, size := pageParams(c)
	q := a.DB.Model(&models.Shout{}).Where("status = ?", models.ModerationApproved)
	var total int64
	q.Count(&total)
	var shouts []models.Shout
	if err := q.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&shouts).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取留言失败")
		return
	}
	items := make([]gin.H, 0, len(shouts))
	for _, s := range shouts {
		items = append(items, gin.H{
			"id":        s.ID,
			"content":   s.Content,
			"createdAt": s.CreatedAt,
			"user":      toBrief(s.User),
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

// ShoutCreate 创建留言：默认 pending；30 分钟内同用户限 3 条（user_id + IP 双维度）。
func (a *API) ShoutCreate(c *gin.Context) {
	u := currentUser(c)
	var in struct {
		Content string `json:"content"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	content := trim(in.Content)
	if content == "" || utf8.RuneCountInString(content) > 500 {
		bad(c, "留言内容需在 1-500 字之间")
		return
	}
	if ok, retry := a.Limiter.Allow(userRateKey("shout", u.ID), 3, 30*time.Minute); !ok {
		tooMany(c, retry)
		return
	}
	if ip := c.ClientIP(); ip != "" {
		if ok, retry := a.Limiter.Allow("shout-ip:"+ip, 10, 30*time.Minute); !ok {
			tooMany(c, retry)
			return
		}
	}
	shout := models.Shout{UserID: u.ID, Content: content, Status: models.ModerationPending, IP: c.ClientIP()}
	if err := a.DB.Create(&shout).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存留言失败")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"shout": gin.H{"id": shout.ID, "content": shout.Content, "status": shout.Status}, "pending": true})
}

// ---------------- 勘误 ----------------

// ErratumList 返回某篇文章的勘误：fixed 公开可见，open 仅管理员（与调用方鉴权配合）。
func (a *API) ErratumList(c *gin.Context) {
	docIDStr := trim(c.Query("documentID"))
	docID, err := strconv.ParseUint(docIDStr, 10, 64)
	if err != nil || docID == 0 {
		bad(c, "缺少文章 ID")
		return
	}
	q := a.DB.Model(&models.Erratum{}).Where("document_id = ?", uint(docID))
	if !isStaff(currentUser(c)) {
		q = q.Where("status = ?", models.ErratumFixed)
	}
	var items []models.Erratum
	if err := q.Order("id DESC").Limit(100).Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取勘误失败")
		return
	}
	out := make([]gin.H, 0, len(items))
	for _, e := range items {
		// 不暴露报告人身份：即便实名也只显示“一位读者”。
		row := gin.H{
			"id":        e.ID,
			"excerpt":   e.Excerpt,
			"content":   e.Content,
			"status":    e.Status,
			"fixedAt":   e.FixedAt,
			"createdAt": e.CreatedAt,
		}
		if isStaff(currentUser(c)) {
			row["documentID"] = e.DocumentID
		}
		out = append(out, row)
	}
	c.JSON(http.StatusOK, gin.H{"items": out, "count": len(out)})
}

// ErratumCreate 读者报告错误：status=open，excerpt 截断 300 字。
func (a *API) ErratumCreate(c *gin.Context) {
	u := currentUser(c)
	var in struct {
		DocumentID uint   `json:"documentID"`
		Excerpt    string `json:"excerpt"`
		Content    string `json:"content"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	if in.DocumentID == 0 {
		bad(c, "缺少文章 ID")
		return
	}
	var doc models.Document
	if err := a.DB.Select("id", "kind", "status").First(&doc, in.DocumentID).Error; err != nil || doc.Status != models.StatusPublished || !models.IsCoreKind(doc.Kind) {
		fail(c, http.StatusNotFound, "文章不存在")
		return
	}
	content := trim(in.Content)
	if content == "" || utf8.RuneCountInString(content) > 1000 {
		bad(c, "反馈内容需在 1-1000 字之间")
		return
	}
	if ok, retry := a.Limiter.Allow(userRateKey("erratum", u.ID), 10, 30*time.Minute); !ok {
		tooMany(c, retry)
		return
	}
	errata := models.Erratum{
		DocumentID: in.DocumentID,
		UserID:     u.ID,
		Excerpt:    clipRunesStr(trim(in.Excerpt), 300),
		Content:    content,
		Status:     models.ErratumOpen,
	}
	if err := a.DB.Create(&errata).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存勘误失败")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"erratum": gin.H{"id": errata.ID, "status": errata.Status}, "ok": true})
}

// ---------------- 提问箱 ----------------

// questionPayload 组装公开/管理员可见的提问。匿名对公众匿名（user=null），但管理员可见 userID。
func questionPayload(q models.Question, staff bool) gin.H {
	row := gin.H{
		"id":         q.ID,
		"content":    q.Content,
		"answer":     q.Answer,
		"status":     q.Status,
		"answeredAt": q.AnsweredAt,
		"createdAt":  q.CreatedAt,
		"anonymous":  q.Anonymous,
	}
	if q.Anonymous && !staff {
		row["user"] = nil
	} else {
		row["user"] = toBrief(q.User)
	}
	return row
}

// QuestionList 公开列表只返回 answered && public 的提问。
func (a *API) QuestionList(c *gin.Context) {
	page, size := pageParams(c)
	viewer := currentUser(c)
	staff := isStaff(viewer)
	q := a.DB.Model(&models.Question{}).Where("status = ? AND public = ?", models.QuestionAnswered, true)
	var total int64
	q.Count(&total)
	var items []models.Question
	if err := q.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Order("answered_at DESC, id DESC").Offset((page - 1) * size).Limit(size).Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取提问失败")
		return
	}
	out := make([]gin.H, 0, len(items))
	for _, item := range items {
		out = append(out, questionPayload(item, staff))
	}
	c.JSON(http.StatusOK, gin.H{"items": out, "total": total, "page": page, "pageSize": size})
}

// QuestionCreate 提交提问：默认 pending，匿名仅对公众匿名、user_id 仍落库防刷。
func (a *API) QuestionCreate(c *gin.Context) {
	u := currentUser(c)
	var in struct {
		Content   string `json:"content"`
		Anonymous bool   `json:"anonymous"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	content := trim(in.Content)
	if content == "" || utf8.RuneCountInString(content) > 1000 {
		bad(c, "提问内容需在 1-1000 字之间")
		return
	}
	if ok, retry := a.Limiter.Allow(userRateKey("question", u.ID), 5, 30*time.Minute); !ok {
		tooMany(c, retry)
		return
	}
	question := models.Question{UserID: u.ID, Anonymous: in.Anonymous, Content: content, Status: models.QuestionPending}
	if err := a.DB.Create(&question).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存提问失败")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"question": gin.H{"id": question.ID, "status": question.Status}, "pending": true})
}

// ---------------- 审核队列（StaffOnly） ----------------

// ModerationShout 审核留言：approve|reject。
func (a *API) ModerationShout(c *gin.Context) {
	action := c.Param("action")
	id, ok := paramID(c)
	if !ok {
		return
	}
	var shout models.Shout
	if err := a.DB.First(&shout, id).Error; err != nil {
		fail(c, http.StatusNotFound, "留言不存在")
		return
	}
	switch action {
	case "approve":
		shout.Status = models.ModerationApproved
	case "reject":
		shout.Status = models.ModerationRejected
	default:
		bad(c, "未知操作")
		return
	}
	if err := a.DB.Model(&shout).UpdateColumn("status", shout.Status).Error; err != nil {
		fail(c, http.StatusInternalServerError, "操作失败")
		return
	}
	a.notifyModeration(c, shout.UserID, moderationText(action, "留言"))
	c.JSON(http.StatusOK, gin.H{"ok": true, "status": shout.Status})
}

// ModerationErratum 处理勘误：fix|reject。
func (a *API) ModerationErratum(c *gin.Context) {
	action := c.Param("action")
	id, ok := paramID(c)
	if !ok {
		return
	}
	var erratum models.Erratum
	if err := a.DB.First(&erratum, id).Error; err != nil {
		fail(c, http.StatusNotFound, "勘误不存在")
		return
	}
	switch action {
	case "fix":
		erratum.Status = models.ErratumFixed
		now := time.Now()
		erratum.FixedAt = &now
	case "reject":
		erratum.Status = models.ErratumRejected
	default:
		bad(c, "未知操作")
		return
	}
	if err := a.DB.Model(&erratum).Updates(map[string]any{"status": erratum.Status, "fixed_at": erratum.FixedAt}).Error; err != nil {
		fail(c, http.StatusInternalServerError, "操作失败")
		return
	}
	a.notifyModeration(c, erratum.UserID, moderationText(action, "勘误"))
	c.JSON(http.StatusOK, gin.H{"ok": true, "status": erratum.Status})
}

// ModerationErratumList 管理端查看全部勘误（含 open），供审核队列。
func (a *API) ModerationErratumList(c *gin.Context) {
	page, size := pageParams(c)
	status := trim(c.Query("status"))
	q := a.DB.Model(&models.Erratum{})
	if status == models.ErratumOpen || status == models.ErratumFixed || status == models.ErratumRejected {
		q = q.Where("status = ?", status)
	}
	var total int64
	q.Count(&total)
	var items []models.Erratum
	if err := q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取勘误失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

// ModerationQuestion 回答提问：body 含 answer + public。
func (a *API) ModerationQuestion(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var in struct {
		Answer string `json:"answer"`
		Public *bool  `json:"public"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	answer := trim(in.Answer)
	if answer == "" {
		bad(c, "请填写回答")
		return
	}
	var question models.Question
	if err := a.DB.First(&question, id).Error; err != nil {
		fail(c, http.StatusNotFound, "提问不存在")
		return
	}
	now := time.Now()
	public := true
	if in.Public != nil {
		public = *in.Public
	}
	updates := map[string]any{
		"answer":      answer,
		"status":      models.QuestionAnswered,
		"answered_at": &now,
		"public":      public,
	}
	if err := a.DB.Model(&question).Updates(updates).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存回答失败")
		return
	}
	a.notifyModeration(c, question.UserID, "你的提问已被回答")
	c.JSON(http.StatusOK, gin.H{"ok": true, "status": models.QuestionAnswered})
}

// ModerationRejectQuestion 拒绝提问。
func (a *API) ModerationRejectQuestion(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var question models.Question
	if err := a.DB.First(&question, id).Error; err != nil {
		fail(c, http.StatusNotFound, "提问不存在")
		return
	}
	if err := a.DB.Model(&question).UpdateColumn("status", models.QuestionRejected).Error; err != nil {
		fail(c, http.StatusInternalServerError, "操作失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "status": models.QuestionRejected})
}

// ModerationQuestionList 管理端查看提问（含 pending）。
func (a *API) ModerationQuestionList(c *gin.Context) {
	page, size := pageParams(c)
	status := trim(c.Query("status"))
	q := a.DB.Model(&models.Question{})
	if status == models.QuestionPending || status == models.QuestionAnswered || status == models.QuestionRejected {
		q = q.Where("status = ?", status)
	}
	var total int64
	q.Count(&total)
	var items []models.Question
	if err := q.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取提问失败")
		return
	}
	out := make([]gin.H, 0, len(items))
	for _, item := range items {
		out = append(out, questionPayload(item, true))
	}
	c.JSON(http.StatusOK, gin.H{"items": out, "total": total, "page": page, "pageSize": size})
}

// ModerationShoutList 管理端查看留言（含 pending）。
func (a *API) ModerationShoutList(c *gin.Context) {
	page, size := pageParams(c)
	status := trim(c.Query("status"))
	q := a.DB.Model(&models.Shout{})
	if status == models.ModerationPending || status == models.ModerationApproved || status == models.ModerationRejected {
		q = q.Where("status = ?", status)
	}
	var total int64
	q.Count(&total)
	var items []models.Shout
	if err := q.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取留言失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

// moderationText 生成审核结果文案。
func moderationText(action, noun string) string {
	switch action {
	case "approve":
		return "你的" + noun + "已通过审核"
	case "reject":
		return "你的" + noun + "未通过审核"
	case "fix":
		return "你的" + noun + "反馈已被采纳并修复，感谢"
	}
	return noun + "状态已更新"
}
