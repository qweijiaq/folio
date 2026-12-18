package handlers

import (
	"fmt"
	"folio/server/models"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DocList 分页列出当前用户可见的文档。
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
	if err := q.Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}

	switch {
	case kind == models.KindArticle && c.Query("sort") == "home":
		q = q.Order(homeArticleOrder).Order("COALESCE(published_at, created_at) DESC, id DESC")
	case c.Query("sort") == "oldest":
		q = q.Order("created_at ASC")
	default:
		q = q.Order("CASE WHEN kind = 'article' THEN pinned ELSE 0 END DESC, COALESCE(published_at, created_at) DESC, id DESC")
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

// DocTree 返回文档树结构。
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

// DocDetail 返回文档详情及权限相关信息。
func (a *API) DocDetail(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var doc models.Document
	if err := a.DB.Preload("Category").Preload("Series").Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Where("kind IN ?", models.ContentKinds()).First(&doc, id).Error; err != nil {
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
			fail(c, http.StatusForbidden, "此文档仅限已获授权的读者访问")
		} else {
			fail(c, http.StatusNotFound, "内容不存在")
		}
		return
	}
	privateDoc := doc.Kind == models.KindDoc && a.docIsPrivate(doc.ID)

	liked, favorited := false, false
	if viewer != nil {
		var n int64
		a.DB.Model(&models.Like{}).Where("user_id = ? AND doc_id = ?", viewer.ID, doc.ID).Count(&n)
		liked = n > 0
		a.DB.Model(&models.Favorite{}).Where("user_id = ? AND doc_id = ?", viewer.ID, doc.ID).Count(&n)
		favorited = n > 0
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

	seriesTotal := int64(0)
	if doc.SeriesID != nil && doc.Kind == models.KindArticle && doc.Status == models.StatusPublished {
		seriesTotal = a.seriesCount(*doc.SeriesID)
	}

	c.JSON(http.StatusOK, gin.H{
		"doc":         doc,
		"liked":       liked,
		"favorited":   favorited,
		"seriesTotal": seriesTotal,
	})
}

// DocEdit 返回编辑页所需的文档完整内容。
func (a *API) DocEdit(c *gin.Context) {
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
		fail(c, http.StatusForbidden, "没有编辑权限")
		return
	}
	c.JSON(http.StatusOK, gin.H{"doc": doc})
}
