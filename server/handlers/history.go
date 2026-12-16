package handlers

import (
	"net/http"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// recordHistory 记录或更新用户的阅读历史。
func (a *API) recordHistory(userID, docID uint) {
	if userID == 0 || docID == 0 {
		return
	}
	now := time.Now()
	a.DB.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "doc_id"}},
		DoUpdates: clause.Assignments(map[string]any{"updated_at": now}),
	}).Create(&models.ViewHistory{
		Base:   models.Base{CreatedAt: now, UpdatedAt: now},
		UserID: userID,
		DocID:  docID,
	})
}

// MyHistory 返回当前用户的阅读历史。
func (a *API) MyHistory(c *gin.Context) {
	me := currentUser(c)
	page, size := pageParams(c)
	// 计数与取页共用同一份过滤条件：已下架/未发布的内容不该占分页槽位，
	// 否则 total 偏大、按 total 算出的最后几页永远是空的。
	base := a.DB.Model(&models.ViewHistory{}).
		Joins("JOIN documents ON documents.id = view_histories.doc_id").
		Where("view_histories.user_id = ? AND documents.status = ?", me.ID, models.StatusPublished)
	base = filterReading(c, base)
	if hidden := a.hiddenDocIDs(me); len(hidden) > 0 {
		base = base.Where("view_histories.doc_id NOT IN ?", hidden)
	}
	var total int64
	if err := base.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	var rows []models.ViewHistory
	if err := base.Select("view_histories.*").Order("view_histories.updated_at DESC, view_histories.id DESC").
		Offset((page - 1) * size).Limit(size).Find(&rows).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}

	ids := make([]uint, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.DocID)
	}
	docsByID := map[uint]models.Document{}
	if len(ids) > 0 {
		var docs []models.Document
		if err := readingDocuments(a.DB).Preload("Author", func(db *gorm.DB) *gorm.DB {
			return db.Select("id", "username", "nickname", "bio", "role", "created_at")
		}).Where("id IN ? AND status = ?", ids, models.StatusPublished).Find(&docs).Error; err != nil {
			fail(c, http.StatusInternalServerError, "读取失败")
			return
		}
		for _, doc := range docs {
			docsByID[doc.ID] = doc
		}
	}

	items := make([]gin.H, 0, len(rows))
	for _, row := range rows {
		doc, ok := docsByID[row.DocID]
		if !ok {
			continue
		}
		items = append(items, gin.H{"doc": doc, "viewedAt": row.UpdatedAt})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

// ClearHistory 清空当前用户的阅读历史。
func (a *API) ClearHistory(c *gin.Context) {
	me := currentUser(c)
	if err := a.DB.Where("user_id = ?", me.ID).Delete(&models.ViewHistory{}).Error; err != nil {
		fail(c, http.StatusInternalServerError, "清空失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// 收藏和历史都在计数和分页前筛选，避免跨页漏项。
func filterReading(c *gin.Context, q *gorm.DB) *gorm.DB {
	q = q.Where("documents.kind IN ?", models.CoreKinds())
	if kind := c.Query("kind"); models.IsCoreKind(kind) {
		q = q.Where("documents.kind = ?", kind)
	}
	if text := trim(c.Query("q")); text != "" {
		like := likePattern(text)
		q = q.Where("(documents.title LIKE ? ESCAPE '!' OR documents.abstract LIKE ? ESCAPE '!')", like, like)
	}
	return q
}

func readingDocuments(db *gorm.DB) *gorm.DB {
	return db.Omit("Content", "Attachments", "DraftTitle", "DraftContent", "DraftAbstract", "DraftTags", "DraftUpdatedAt", "DraftUpdatedBy").
		Preload("Category")
}
