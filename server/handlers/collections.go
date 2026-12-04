package handlers

import (
	"net/http"
	"strings"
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
		"itemCount":   len(c.Items),
		"createdAt":   c.CreatedAt,
		"updatedAt":   c.UpdatedAt,
	}
}

// CollectionList 公开列表：只返回 visibility=public；owner 可用用户名过滤。
func (a *API) CollectionList(c *gin.Context) {
	page, size := pageParams(c)
	q := a.DB.Model(&models.Collection{}).Where("visibility = ?", "public")
	if owner := trim(c.Query("owner")); owner != "" {
		au, err := a.userByName(owner)
		if err != nil {
			c.JSON(http.StatusOK, gin.H{"items": []gin.H{}, "total": 0, "page": page, "pageSize": size})
			return
		}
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
		fail(c, http.StatusNotFound, "合集不存在")
		return
	}
	viewer := currentUser(c)
	if col.Visibility != "public" && (viewer == nil || (viewer.ID != col.OwnerID && !isStaff(viewer))) {
		fail(c, http.StatusNotFound, "合集不存在")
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
}

// CollectionCreate 创建合集：普通用户只能建私有/公开的个人合集，official 仅 StaffOnly 可设。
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
	visibility := "public"
	if in.Visibility == "private" {
		visibility = "private"
	}
	col := models.Collection{
		Title:       title,
		Description: clipRunesStr(trim(in.Description), 1000),
		OwnerID:     u.ID,
		Official:    official,
		Visibility:  visibility,
		Items:       cleanCollectionItems(in.Items),
	}
	if err := a.DB.Create(&col).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存合集失败")
		return
	}
	a.DB.Preload("Owner").First(&col, col.ID)
	c.JSON(http.StatusCreated, gin.H{"collection": collectionPayload(col)})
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
