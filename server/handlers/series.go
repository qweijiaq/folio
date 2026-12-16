package handlers

import (
	"net/http"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type seriesInput struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
}

// seriesPayload 组装系列对外字段。
func (a *API) seriesPayload(series models.Series, count int64) gin.H {
	return gin.H{
		"id":          series.ID,
		"title":       series.Title,
		"description": series.Description,
		"authorID":    series.AuthorID,
		"author":      toBrief(series.Author),
		"tags":        series.Tags,
		"count":       count,
		"createdAt":   series.CreatedAt,
		"updatedAt":   series.UpdatedAt,
	}
}

// seriesCount 统计系列中已发布的文档数。
func (a *API) seriesCount(seriesID uint) int64 {
	var count int64
	a.DB.Model(&models.Document{}).
		Where("series_id = ? AND kind = ? AND status = ?", seriesID, models.KindArticle, models.StatusPublished).
		Count(&count)
	return count
}

// seriesCounts 一次聚合算出多个合集的已发布文章数，替代每行一次 COUNT。
func (a *API) seriesCounts(ids []uint) (map[uint]int64, error) {
	counts := map[uint]int64{}
	if len(ids) == 0 {
		return counts, nil
	}
	var rows []struct {
		SeriesID uint
		Total    int64
	}
	if err := a.DB.Model(&models.Document{}).
		Select("series_id, COUNT(*) AS total").
		Where("series_id IN ? AND kind = ? AND status = ?", ids, models.KindArticle, models.StatusPublished).
		Group("series_id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		counts[row.SeriesID] = row.Total
	}
	return counts, nil
}

// SeriesList 返回系列列表。
func (a *API) SeriesList(c *gin.Context) {
	var series []models.Series
	if err := a.DB.Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id, username, nickname, bio, role, created_at")
	}).Order("created_at DESC, id DESC").Find(&series).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取合集失败")
		return
	}
	ids := make([]uint, 0, len(series))
	for _, item := range series {
		ids = append(ids, item.ID)
	}
	counts, err := a.seriesCounts(ids)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取合集失败")
		return
	}
	items := make([]gin.H, 0, len(series))
	for _, item := range series {
		items = append(items, a.seriesPayload(item, counts[item.ID]))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// SeriesDetail 返回系列详情及文档目录。
func (a *API) SeriesDetail(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var series models.Series
	if err := a.DB.Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id, username, nickname, bio, role, created_at")
	}).First(&series, id).Error; err != nil {
		fail(c, http.StatusNotFound, "合集不存在")
		return
	}
	var articles []models.Document
	if err := a.DB.Preload("Category").Preload("Series").Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Where("series_id = ? AND kind = ? AND status = ?", id, models.KindArticle, models.StatusPublished).
		Order("series_order ASC, COALESCE(published_at, created_at) ASC, id ASC").Find(&articles).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取合集失败")
		return
	}
	blankContent(articles)
	c.JSON(http.StatusOK, gin.H{
		"series": a.seriesPayload(series, int64(len(articles))),
		"items":  articles,
	})
}

// MySeries 返回当前用户可管理的系列。
func (a *API) MySeries(c *gin.Context) {
	me := currentUser(c)
	var series []models.Series
	query := a.DB.Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id, username, nickname, bio, role, created_at")
	})
	if !isSuperAdmin(me) {
		query = query.Where("author_id = ?", me.ID)
	}
	if err := query.Order("created_at DESC, id DESC").Find(&series).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取合集失败")
		return
	}
	ids := make([]uint, 0, len(series))
	for _, item := range series {
		ids = append(ids, item.ID)
	}
	counts, err := a.seriesCounts(ids)
	if err != nil {
		fail(c, http.StatusInternalServerError, "读取合集失败")
		return
	}
	items := make([]gin.H, 0, len(series))
	for _, item := range series {
		items = append(items, a.seriesPayload(item, counts[item.ID]))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// validateSeriesInput 解析并校验系列输入。
func (a *API) validateSeriesInput(c *gin.Context) (seriesInput, bool) {
	var in seriesInput
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return in, false
	}
	in.Title = trim(in.Title)
	in.Description = trim(in.Description)
	if runeLen(in.Title) < 1 || runeLen(in.Title) > 120 {
		bad(c, "合集名称需在 1-120 个字符之间")
		return in, false
	}
	if runeLen(in.Description) > 500 {
		bad(c, "合集介绍最多 500 个字符")
		return in, false
	}
	return in, true
}

// SeriesCreate 创建系列。
func (a *API) SeriesCreate(c *gin.Context) {
	in, ok := a.validateSeriesInput(c)
	if !ok {
		return
	}
	me := currentUser(c)
	series := models.Series{
		Title:       in.Title,
		Description: in.Description,
		AuthorID:    me.ID,
		Tags:        normalizeTags(in.Tags),
	}
	if err := a.DB.Create(&series).Error; err != nil {
		fail(c, http.StatusInternalServerError, "创建合集失败")
		return
	}
	a.DB.Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id, username, nickname, bio, role, created_at")
	}).First(&series, series.ID)
	a.logAction(c, "创建合集", "series", series.ID, series.Title)
	c.JSON(http.StatusCreated, gin.H{"series": a.seriesPayload(series, 0)})
}

// SeriesUpdate 更新系列信息。
func (a *API) SeriesUpdate(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var series models.Series
	if err := a.DB.First(&series, id).Error; err != nil {
		fail(c, http.StatusNotFound, "合集不存在")
		return
	}
	me := currentUser(c)
	if series.AuthorID != me.ID && !isSuperAdmin(me) {
		fail(c, http.StatusForbidden, "没有编辑这个合集的权限")
		return
	}
	in, ok := a.validateSeriesInput(c)
	if !ok {
		return
	}
	// 只写用户可改的两列：Save 会整行覆盖，把并发修改的字段一起写回去。
	updates := map[string]any{
		"title":       in.Title,
		"description": in.Description,
	}
	// tags 只在本次带了才改，避免只改简介时清空已有标签。
	if in.Tags != nil {
		updates["tags"] = normalizeTags(in.Tags)
	}
	if err := a.DB.Model(&series).Updates(updates).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存合集失败")
		return
	}
	if err := a.DB.Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id, username, nickname, bio, role, created_at")
	}).First(&series, series.ID).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存合集失败")
		return
	}
	a.logAction(c, "更新合集", "series", series.ID, series.Title)
	c.JSON(http.StatusOK, gin.H{"series": a.seriesPayload(series, a.seriesCount(series.ID))})
}

// SeriesDelete 删除系列并解除文档关联。
func (a *API) SeriesDelete(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var series models.Series
	if err := a.DB.First(&series, id).Error; err != nil {
		fail(c, http.StatusNotFound, "合集不存在")
		return
	}
	me := currentUser(c)
	if series.AuthorID != me.ID && !isSuperAdmin(me) {
		fail(c, http.StatusForbidden, "没有删除这个合集的权限")
		return
	}
	err := a.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.Document{}).Where("series_id = ?", id).UpdateColumns(map[string]any{
			"series_id":    nil,
			"series_order": 0,
			"updated_at":   time.Now(),
		}).Error; err != nil {
			return err
		}
		return tx.Delete(&series).Error
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除合集失败")
		return
	}
	a.logAction(c, "删除合集", "series", id, series.Title)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
