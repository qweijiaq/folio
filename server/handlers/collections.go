package handlers

import (
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// collectionItemKinds 是策展允许引用的资源 kind 白名单。
var collectionItemKinds = map[string]bool{"article": true, "doc": true, "media": true}

// cleanCollectionItems 校验条目 kind 白名单与去重（同 kind+id 只留一个），note 截断。
func cleanCollectionItems(items []models.CollectionItem) []models.CollectionItem {
	out := make([]models.CollectionItem, 0, len(items))
	seen := map[string]bool{}
	for _, it := range items {
		if !collectionItemKinds[it.Kind] || it.ID == 0 {
			continue
		}
		key := it.Kind + ":" + itoaUint(it.ID)
		if seen[key] {
			continue
		}
		seen[key] = true
		note := strings.TrimSpace(it.Note)
		if utf8.RuneCountInString(note) > 200 {
			note = string([]rune(note)[:200])
		}
		out = append(out, models.CollectionItem{Kind: it.Kind, ID: it.ID, Note: note})
		if len(out) == 100 {
			break
		}
	}
	return out
}

func itoaUint(id uint) string {
	if id == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for id > 0 {
		i--
		buf[i] = byte('0' + id%10)
		id /= 10
	}
	return string(buf[i:])
}

// collectionPayload 组装列表项（不含 items 详情，详情接口才解析）。
func collectionPayload(c models.Collection) gin.H {
	return gin.H{
		"id":          c.ID,
		"title":       c.Title,
		"description": c.Description,
		"ownerID":     c.OwnerID,
		"owner":       toBrief(c.Owner),
		"official":    c.Official,
		"visibility":  c.Visibility,
		"status":      c.Status,
		"tags":        c.Tags,
		// 审核结果对作者可见：被驳回时要能看到理由，知道改了什么才能重投。
		"reason":    c.Reason,
		"handledAt": c.HandledAt,
		"itemCount": len(c.Items),
		"createdAt":   c.CreatedAt,
		"updatedAt":   c.UpdatedAt,
	}
}

// CollectionList 公开列表：只返回 visibility=public 且已过审的合集；owner 可用用户名过滤。
// 读者自建合集默认 pending，审核通过前不进公开列表（作者自己的详情页仍可打开）。
func (a *API) CollectionList(c *gin.Context) {
	page, size := pageParams(c)
	q := a.DB.Model(&models.Collection{}).
		Where("visibility = ? AND status = ?", "public", models.ModerationApproved)
	if owner := trim(c.Query("owner")); owner != "" {
		au, err := a.userByName(owner)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{"items": []gin.H{}, "total": 0, "page": page, "pageSize": size})
			return
		}
		// 主页上的合集卡片同样只算已过审的：待审合集在审核队列里处理，
		// 作者要从「我的」看到自己的待审状态（避免公开面出现作者自己都没审的内容）。
		q = q.Where("owner_id = ?", au.ID)
	}
	var total int64
	q.Count(&total)
	var cols []models.Collection
	if err := q.Preload("Owner", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Order("official DESC, updated_at DESC, id DESC").Offset((page - 1) * size).Limit(size).Find(&cols).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取合集失败")
		return
	}
	items := make([]gin.H, 0, len(cols))
	for _, col := range cols {
		items = append(items, collectionPayload(col))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

// resolveCollectionItems 批量解析条目，避免 N+1：按 kind 分组各查一次 IN。
// 返回带标题/封面的条目；资源不存在（已删除）的条目跳过，不报错。
func (a *API) resolveCollectionItems(items []models.CollectionItem) []gin.H {
	var docIDs, mediaIDs []uint
	for _, it := range items {
		switch it.Kind {
		case models.KindArticle, models.KindDoc:
			docIDs = append(docIDs, it.ID)
		case "media":
			mediaIDs = append(mediaIDs, it.ID)
		}
	}
	docsByID := map[uint]models.Document{}
	if len(docIDs) > 0 {
		var docs []models.Document
		a.DB.Select("id", "kind", "title", "abstract", "status").
			Where("id IN ? AND status = ?", docIDs, models.StatusPublished).Find(&docs)
		for _, d := range docs {
			docsByID[d.ID] = d
		}
	}
	mediaByID := map[uint]models.MediaAsset{}
	if len(mediaIDs) > 0 {
		var medias []models.MediaAsset
		a.DB.Select("id", "asset_type", "title", "thumb_url", "file_url").
			Where("id IN ? AND status = ?", mediaIDs, models.MediaStatusPublished).Find(&medias)
		for _, m := range medias {
			mediaByID[m.ID] = m
		}
	}
	out := make([]gin.H, 0, len(items))
	for _, it := range items {
		switch it.Kind {
		case models.KindArticle, models.KindDoc:
			d, ok := docsByID[it.ID]
			if !ok {
				continue
			}
			section := "articles"
			if d.Kind == models.KindDoc {
				section = "docs"
			}
			out = append(out, gin.H{
				"kind": it.Kind, "id": d.ID, "title": d.Title, "abstract": d.Abstract,
				"note": it.Note, "url": "/" + section + "/" + itoaUint(d.ID),
			})
		case "media":
			m, ok := mediaByID[it.ID]
			if !ok {
				continue
			}
			out = append(out, gin.H{
				"kind": "media", "id": m.ID, "title": m.Title, "assetType": m.AssetType,
				"cover": m.ThumbURL, "note": it.Note, "url": "/media/" + m.AssetType,
			})
		}
	}
	return out
}

// CollectionDetail 返回详情：逐项解析 kind+id（批量查询）。
// 私有合集仅作者与管理员可见。
func (a *API) CollectionDetail(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var col models.Collection
	if err := a.DB.Preload("Owner", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).First(&col, id).Error; err != nil {
		fail(c, http.StatusNotFound, "合集不存在或已被删除")
		return
	}
	viewer := currentUser(c)
	if col.Visibility != "public" && (viewer == nil || (viewer.ID != col.OwnerID && !isStaff(viewer))) {
		fail(c, http.StatusNotFound, "合集为私有，或你无权查看")
		return
	}
	// 待审的公开合集只有作者与管理员能打开：分享链接在过审前不带内容。
	if col.Status != models.ModerationApproved && (viewer == nil || (viewer.ID != col.OwnerID && !isStaff(viewer))) {
		fail(c, http.StatusNotFound, "合集还在审核中，暂未公开")
		return
	}
	payload := collectionPayload(col)
	payload["items"] = a.resolveCollectionItems(col.Items)
	c.JSON(http.StatusOK, gin.H{"collection": payload})
}

type collectionInput struct {
	Title       string                  `json:"title"`
	Description string                  `json:"description"`
	Official    *bool                   `json:"official"`
	Visibility  string                  `json:"visibility"`
	Items       []models.CollectionItem `json:"items"`
	Tags        []string                `json:"tags"`
}

// CollectionCreate 创建合集：普通用户只能建私有/公开的个人合集，official 仅 StaffOnly 可设。
// 读者建的公开合集默认 pending，与留言墙/提问箱共用统一审核队列，过审后才出现在公开列表；
// 官方策展与私有合集没有公开面，直接 approved（私有只对作者可见，无需审）。
func (a *API) CollectionCreate(c *gin.Context) {
	u := currentUser(c)
	var in collectionInput
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	title := trim(in.Title)
	if title == "" || utf8.RuneCountInString(title) > 200 {
		bad(c, "标题不能为空且不超过 200 字")
		return
	}
	official := false
	if in.Official != nil && *in.Official {
		if !isStaff(u) {
			fail(c, http.StatusForbidden, "只有管理员可以创建官方策展")
			return
		}
		official = true
	}
	// 读者策展限流防灌水；官方策展由站主自己维护，不受读者配额约束。
	if !official {
		if ok, retry := a.Limiter.Allow(userRateKey("collection", u.ID), 10, 24*time.Hour); !ok {
			tooMany(c, retry)
			return
		}
	}
	visibility := "public"
	if in.Visibility == "private" {
		visibility = "private"
	}
	status := models.ModerationApproved
	if visibility == "public" && !official {
		status = models.ModerationPending
	}
	col := models.Collection{
		Title:       title,
		Description: clipRunesStr(trim(in.Description), 1000),
		OwnerID:     u.ID,
		Official:    official,
		Visibility:  visibility,
		Status:      status,
		Items:       cleanCollectionItems(in.Items),
		Tags:        normalizeTags(in.Tags),
	}
	if err := a.DB.Create(&col).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存合集失败")
		return
	}
	a.DB.Preload("Owner").First(&col, col.ID)
	c.JSON(http.StatusCreated, gin.H{"collection": collectionPayload(col), "pending": status == models.ModerationPending})
}

// CollectionUpdate 更新合集：普通用户只能改自己的；official 变更仅 StaffOnly。
func (a *API) CollectionUpdate(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	u := currentUser(c)
	var col models.Collection
	if err := a.DB.First(&col, id).Error; err != nil {
		fail(c, http.StatusNotFound, "合集不存在")
		return
	}
	if col.OwnerID != u.ID && !isStaff(u) {
		fail(c, http.StatusForbidden, "没有编辑权限")
		return
	}
	var in collectionInput
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	title := trim(in.Title)
	if title == "" || utf8.RuneCountInString(title) > 200 {
		bad(c, "标题不能为空且不超过 200 字")
		return
	}
	official := col.Official
	if in.Official != nil {
		if !isStaff(u) && *in.Official != col.Official {
			fail(c, http.StatusForbidden, "只有管理员可以设置官方策展")
			return
		}
		official = *in.Official
	}
	visibility := "public"
	if in.Visibility == "private" {
		visibility = "private"
	}
	updates := map[string]any{
		"title":       title,
		"description": clipRunesStr(trim(in.Description), 1000),
		"official":    official,
		"visibility":  visibility,
	}
	// tags 只在本次带了才改：编辑时不传 tags 不应把已有标签清空。
	if in.Tags != nil {
		updates["tags"] = normalizeTags(in.Tags)
	}
	// 状态跟可见面一致：改成官方或私有就没有「读者投稿」这一层了，直接视为过审；
	// 读者把私有合集改成公开则重新回到待审，避免用「先存私有再改公开」绕过审核。
	if official || visibility == "private" {
		updates["status"] = models.ModerationApproved
	} else if !isStaff(u) && (col.Status == models.ModerationRejected || (col.Visibility == "private" && visibility == "public")) {
		// 被驳回的合集此前是死路：作者怎么改都停在 rejected，永远回不到审核队列。
		// 读者把公开合集内容改过之后重新进入待审；作者同时清空上一轮的驳回理由与处理人。
		updates["status"] = models.ModerationPending
		updates["reason"] = ""
		updates["handled_by"] = 0
		updates["handled_at"] = nil
	}
	if in.Items != nil {
		updates["items"] = cleanCollectionItems(in.Items)
	}
	if err := a.DB.Model(&col).Updates(updates).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存合集失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// CollectionDelete 删除合集：仅作者与管理员。
func (a *API) CollectionDelete(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	u := currentUser(c)
	var col models.Collection
	if err := a.DB.First(&col, id).Error; err != nil {
		fail(c, http.StatusNotFound, "合集不存在")
		return
	}
	if col.OwnerID != u.ID && !isStaff(u) {
		fail(c, http.StatusForbidden, "没有删除权限")
		return
	}
	if err := a.DB.Delete(&col).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ---------------- 策展审核（StaffOnly） ----------------

// ModerationCollectionList 管理端查看全部合集（含 pending），供审核队列。
func (a *API) ModerationCollectionList(c *gin.Context) {
	page, size := pageParams(c)
	q := a.DB.Model(&models.Collection{})
	switch trim(c.Query("status")) {
	case models.ModerationPending, models.ModerationApproved, models.ModerationRejected:
		q = q.Where("status = ?", trim(c.Query("status")))
	}
	var total int64
	q.Count(&total)
	var cols []models.Collection
	if err := q.Preload("Owner", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&cols).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取合集失败")
		return
	}
	items := make([]gin.H, 0, len(cols))
	for _, col := range cols {
		items = append(items, collectionPayload(col))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

// ModerationCollection 审核合集：approve|reject。与留言墙/勘误/提问箱同一入口语义。
func (a *API) ModerationCollection(c *gin.Context) {
	action := c.Param("action")
	id, ok := paramID(c)
	if !ok {
		return
	}
	var col models.Collection
	if err := a.DB.First(&col, id).Error; err != nil {
		fail(c, http.StatusNotFound, "合集不存在")
		return
	}
	reason := ""
	switch action {
	case "approve":
		col.Status = models.ModerationApproved
	case "reject":
		col.Status = models.ModerationRejected
		reason = readRejectReason(c)
	default:
		bad(c, "未知操作")
		return
	}
	now := time.Now()
	if err := a.DB.Model(&col).Updates(map[string]any{
		"status":     col.Status,
		"handled_by": currentUser(c).ID,
		"handled_at": &now,
		"reason":     reason,
	}).Error; err != nil {
		fail(c, http.StatusInternalServerError, "操作失败")
		return
	}
	a.logAction(c, moderationLogAction(action, "策展"), "moderation", col.ID, col.Title)
	a.notifyModeration(c, col.OwnerID, currentUser(c).ID, moderationReasonText(moderationText(action, "策展"), reason))
	c.JSON(http.StatusOK, gin.H{"ok": true, "status": col.Status})
}
