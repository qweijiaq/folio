package handlers

import (
	"encoding/json"
	"folio/server/models"
	"net/http"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// docAndDescendants 收集文档及其全部子孙文档 ID。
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

// deleteDocumentsTx 在事务中删除文档及关联数据。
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

// deleteDocuments 批量删除文档并清理缓存。
func (a *API) deleteDocuments(ids []uint) error {
	err := a.DB.Transaction(func(tx *gorm.DB) error {
		return deleteDocumentsTx(tx, ids)
	})
	if err == nil {
		a.invalidateVisibility()
	}
	return err
}

// DocDelete 删除指定文档。
func (a *API) DocDelete(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var doc models.Document
	if err := a.DB.Where("kind IN ?", models.ContentKinds()).First(&doc, id).Error; err != nil {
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

// MyDocs 分页返回当前用户的文档。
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

// MyFavorites 分页返回当前用户收藏的文档。
func (a *API) MyFavorites(c *gin.Context) {
	u := currentUser(c)
	page, size := pageParams(c)
	q := a.DB.Model(&models.Favorite{}).Where("user_id = ?", u.ID)
	if hidden := a.hiddenDocIDs(u); len(hidden) > 0 {
		q = q.Where("doc_id NOT IN ?", hidden)
	}
	// 计数与列表同口径：只算"已发布或本人作者"的收藏对象。若只在 items 查询里过滤，
	// 他人收藏转草稿后 total 仍计它，会出现角标数≠列表条数、翻页翻到空页。
	visibleDocs := a.DB.Model(&models.Document{}).Select("id").
		Where("status = ? OR author_id = ?", models.StatusPublished, u.ID)
	q = q.Where("doc_id IN (?)", filterReading(c, visibleDocs))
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
		if err := readingDocuments(a.DB).Preload("Author", func(db *gorm.DB) *gorm.DB {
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
				items = append(items, d)
			}
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

// maxInt 返回两个整数中的较大值。
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
