package handlers

import (
	"net/http"

	"folio/server/models"

	"github.com/gin-gonic/gin"
)

type docNeighbor struct {
	ID    uint   `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
}

// DocNeighbors 返回文章按发布时间排序的上一篇/下一篇。
func (a *API) DocNeighbors(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var current models.Document
	if err := a.DB.First(&current, id).Error; err != nil || current.Status != models.StatusPublished {
		fail(c, http.StatusNotFound, "内容不存在")
		return
	}
	if current.Kind != models.KindArticle {
		c.JSON(http.StatusOK, gin.H{"prev": nil, "next": nil})
		return
	}
	viewer := currentUser(c)
	if !a.canViewDocument(viewer, &current) {
		fail(c, http.StatusNotFound, "内容不存在")
		return
	}
	// 只需要前后各一条，用排序键做两次 Limit(1) 定位，避免每次请求把整张表拉进内存。
	key := current.CreatedAt
	if current.PublishedAt != nil {
		key = *current.PublishedAt
	}
	findNeighbor := func(before bool) (*docNeighbor, error) {
		var doc models.Document
		query := a.DB.Select("id", "title", "kind").
			Where("kind = ? AND status = ?", models.KindArticle, models.StatusPublished)
		if before {
			query = query.Where("(COALESCE(published_at, created_at) < ? OR (COALESCE(published_at, created_at) = ? AND id < ?))", key, key, current.ID).
				Order("COALESCE(published_at, created_at) DESC, id DESC")
		} else {
			query = query.Where("(COALESCE(published_at, created_at) > ? OR (COALESCE(published_at, created_at) = ? AND id > ?))", key, key, current.ID).
				Order("COALESCE(published_at, created_at) ASC, id ASC")
		}
		if err := query.Limit(1).Find(&doc).Error; err != nil {
			return nil, err
		}
		if doc.ID == 0 {
			return nil, nil
		}
		return &docNeighbor{ID: doc.ID, Title: doc.Title, Kind: doc.Kind}, nil
	}
	// 查询失败要能和“确实没有上一篇/下一篇”区分开。
	prev, err := findNeighbor(true)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取相邻内容失败")
		return
	}
	next, err := findNeighbor(false)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取相邻内容失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"prev": prev, "next": next})
}
