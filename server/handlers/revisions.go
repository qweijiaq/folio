package handlers

import (
	"net/http"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (a *API) saveRevision(doc *models.Document, editor *models.User) error {
	editorName := ""
	editorID := uint(0)
	if editor != nil {
		editorName = editor.Nickname
		editorID = editor.ID
	}
	return a.DB.Create(&models.DocumentRevision{
		DocID:        doc.ID,
		EditorID:     editorID,
		EditorName:   editorName,
		Title:        doc.Title,
		Abstract:     doc.Abstract,
		Content:      doc.Content,
		Tags:         append([]string{}, doc.Tags...),
		Status:       doc.Status,
		PublishAt:    doc.PublishAt,
		Private:      doc.Private,
		SearchHidden: doc.SearchHidden,
		ParentID:     doc.ParentID,
		CategoryID:   doc.CategoryID,
		SeriesID:     doc.SeriesID,
		SeriesOrder:  doc.SeriesOrder,
		Pinned:       doc.Pinned,
		OpenComment:  doc.OpenComment,
		Sort:         doc.Sort,
	}).Error
}

func sameUintPtr(a, b *uint) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func sameTimePtr(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

func sameTags(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (a *API) documentChanged(doc *models.Document, in docInput, abstract string, categoryID *uint) bool {
	if doc.Title != in.Title || doc.Abstract != abstract || doc.Content != in.Content ||
		doc.Status != in.Status || !sameTimePtr(doc.PublishAt, in.PublishAt) || !sameUintPtr(doc.ParentID, in.ParentID) ||
		!sameUintPtr(doc.CategoryID, categoryID) || doc.Sort != in.Sort ||
		!sameTags(doc.Tags, normalizeTags(in.Tags)) {
		return true
	}
	if in.Pinned != nil && doc.Pinned != *in.Pinned {
		return true
	}
	if in.OpenComment != nil && doc.OpenComment != *in.OpenComment {
		return true
	}
	if doc.Kind == models.KindDoc && in.Private != nil && doc.Private != *in.Private {
		return true
	}
	if doc.Kind == models.KindDoc && in.SearchHidden != nil && doc.SearchHidden != *in.SearchHidden {
		return true
	}
	if doc.Kind == models.KindArticle && (!sameUintPtr(doc.SeriesID, in.SeriesID) || doc.SeriesOrder != maxInt(0, in.SeriesOrder)) {
		return true
	}
	return false
}

// DocTimeline 是公开只读的版本时间轴：只返回元数据（时间、编辑者昵称、标题/摘要是否变化），
// 绝不返回正文或 diff。正文 diff 仍限 staff 走 /revisions。可见性复用 visibleDoc。
func (a *API) DocTimeline(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	doc, ok := a.visibleDoc(c, id)
	if !ok {
		return
	}
	var revisions []models.DocumentRevision
	// 取足够多条用于对比「相对上一版是否变化」，但只输出有限窗口。
	a.DB.Select("id", "created_at", "title", "abstract", "editor_name").
		Where("doc_id = ?", doc.ID).Order("id DESC").Limit(60).Find(&revisions)
	items := make([]gin.H, 0, len(revisions))
	for i, revision := range revisions {
		// 与上一版（数组中更晚的一条 = 更早的版本）比较，判断标题/摘要是否变化。
		var titleChanged, abstractChanged bool
		if i+1 < len(revisions) {
			prev := revisions[i+1]
			titleChanged = prev.Title != revision.Title
			abstractChanged = prev.Abstract != revision.Abstract
		}
		items = append(items, gin.H{
			"id":              revision.ID,
			"createdAt":       revision.CreatedAt,
			"title":           revision.Title,
			"abstract":        revision.Abstract,
			"editorName":      revision.EditorName,
			"titleChanged":    titleChanged,
			"abstractChanged": abstractChanged,
		})
		if len(items) >= 30 {
			break
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *API) RevisionList(c *gin.Context) {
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
		fail(c, http.StatusForbidden, "没有查看历史的权限")
		return
	}
	var revisions []models.DocumentRevision
	a.DB.Where("doc_id = ?", doc.ID).Order("id DESC").Limit(50).Find(&revisions)
	items := make([]gin.H, 0, len(revisions))
	for _, revision := range revisions {
		items = append(items, gin.H{
			"id":         revision.ID,
			"title":      revision.Title,
			"status":     revision.Status,
			"editorID":   revision.EditorID,
			"editorName": revision.EditorName,
			"createdAt":  revision.CreatedAt,
			"excerpt":    clipText(plainText(revision.Content), 120),
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *API) RevisionDetail(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	revisionID, ok := parseParam(c, "revisionID")
	if !ok {
		return
	}
	var doc models.Document
	if err := a.DB.First(&doc, id).Error; err != nil {
		fail(c, http.StatusNotFound, "内容不存在")
		return
	}
	if !canEdit(currentUser(c), &doc) {
		fail(c, http.StatusForbidden, "没有查看历史的权限")
		return
	}
	var revision models.DocumentRevision
	if err := a.DB.Where("id = ? AND doc_id = ?", revisionID, doc.ID).First(&revision).Error; err != nil {
		fail(c, http.StatusNotFound, "历史版本不存在")
		return
	}
	c.JSON(http.StatusOK, gin.H{"revision": revision})
}

func (a *API) RevisionRestore(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	revisionID, ok := parseParam(c, "revisionID")
	if !ok {
		return
	}
	var doc models.Document
	if err := a.DB.First(&doc, id).Error; err != nil {
		fail(c, http.StatusNotFound, "内容不存在")
		return
	}
	editor := currentUser(c)
	if !canEdit(editor, &doc) {
		fail(c, http.StatusForbidden, "没有恢复历史的权限")
		return
	}
	var revision models.DocumentRevision
	if err := a.DB.Where("id = ? AND doc_id = ?", revisionID, doc.ID).First(&revision).Error; err != nil {
		fail(c, http.StatusNotFound, "历史版本不存在")
		return
	}
	// 恢复历史版本也要过一遍与保存新版本相同的校验，
	// 否则旧快照里的 parent_id / category_id / series_id 能造出非法结构。
	if err := a.checkParent(doc.Kind, revision.ParentID, doc.ID, doc.AuthorID, isSuperAdmin(editor)); err != nil {
		bad(c, err.Error())
		return
	}
	if _, err := a.resolveCategory(doc.Kind, revision.CategoryID); err != nil {
		bad(c, err.Error())
		return
	}
	if _, err := a.resolveSeries(doc.Kind, revision.SeriesID, editor); err != nil {
		bad(c, err.Error())
		return
	}
	if err := a.saveRevision(&doc, editor); err != nil {
		fail(c, http.StatusInternalServerError, "保存当前版本失败")
		return
	}
	doc.Title = revision.Title
	doc.Abstract = revision.Abstract
	doc.Content = revision.Content
	doc.Tags = append([]string{}, revision.Tags...)
	doc.Status = revision.Status
	doc.PublishAt = revision.PublishAt
	doc.Private = revision.Private
	doc.SearchHidden = revision.SearchHidden
	doc.ParentID = revision.ParentID
	doc.CategoryID = revision.CategoryID
	doc.SeriesID = revision.SeriesID
	doc.SeriesOrder = revision.SeriesOrder
	doc.Pinned = revision.Pinned
	doc.OpenComment = revision.OpenComment
	doc.Sort = revision.Sort
	fields := []string{"title", "abstract", "content", "tags", "status", "publish_at", "private", "search_hidden", "parent_id", "category_id", "series_id", "series_order", "pinned", "open_comment", "sort"}
	if doc.Status == models.StatusPublished && doc.PublishedAt == nil {
		now := time.Now()
		doc.PublishedAt = &now
		fields = append(fields, "published_at")
	}
	if err := a.DB.Model(&doc).Select(fields).Updates(&doc).Error; err != nil {
		fail(c, http.StatusInternalServerError, "恢复历史版本失败")
		return
	}
	a.DB.Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Preload("Category").First(&doc, doc.ID)
	a.logAction(c, "恢复版本", doc.Kind, doc.ID, doc.Title)
	a.rebuildDocReferences(&doc)
	a.invalidateVisibility()
	c.JSON(http.StatusOK, gin.H{"doc": doc})
}
