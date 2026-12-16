package handlers

import (
	"net/http"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type categoryInput struct {
	Name string `json:"name"`
	Sort int    `json:"sort"`
}

// CategoryList 返回分类列表及文档数量。
func (a *API) CategoryList(c *gin.Context) {
	var categories []models.Category
	if err := a.DB.Order("sort ASC, id ASC").Find(&categories).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取分类失败")
		return
	}
	// 一次聚合算出每个分类的已发布内容数，避免每个分类一次 COUNT（N+1）。
	type categoryCount struct {
		CategoryID uint
		Total      int64
	}
	var rows []categoryCount
	if err := a.DB.Model(&models.Document{}).
		Select("category_id, COUNT(*) AS total").
		Where("status = ? AND category_id IS NOT NULL AND kind = ?", models.StatusPublished, models.KindArticle).
		Group("category_id").Scan(&rows).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取分类失败")
		return
	}
	counts := make(map[uint]int64, len(rows))
	for _, row := range rows {
		counts[row.CategoryID] = row.Total
	}
	items := make([]gin.H, 0, len(categories))
	for _, category := range categories {
		items = append(items, gin.H{
			"id":    category.ID,
			"name":  category.Name,
			"sort":  category.Sort,
			"count": counts[category.ID],
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// CategoryCreate 创建分类。
func (a *API) CategoryCreate(c *gin.Context) {
	var in categoryInput
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	in.Name = trim(in.Name)
	if runeLen(in.Name) < 1 || runeLen(in.Name) > 16 {
		bad(c, "分类名称需在 1-16 个字符之间")
		return
	}
	var exists int64
	a.DB.Model(&models.Category{}).Where("lower(name) = lower(?)", in.Name).Count(&exists)
	if exists > 0 {
		bad(c, "分类已存在")
		return
	}
	category := models.Category{Name: in.Name, Sort: in.Sort}
	if err := a.DB.Create(&category).Error; err != nil {
		fail(c, http.StatusInternalServerError, "创建分类失败")
		return
	}
	a.logAction(c, "创建分类", "category", category.ID, category.Name)
	c.JSON(http.StatusCreated, gin.H{"category": category})
}

// CategoryUpdate 更新分类信息。
func (a *API) CategoryUpdate(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var category models.Category
	if err := a.DB.First(&category, id).Error; err != nil {
		fail(c, http.StatusNotFound, "分类不存在")
		return
	}
	var in categoryInput
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	in.Name = trim(in.Name)
	if runeLen(in.Name) < 1 || runeLen(in.Name) > 16 {
		bad(c, "分类名称需在 1-16 个字符之间")
		return
	}
	var exists int64
	a.DB.Model(&models.Category{}).Where("lower(name) = lower(?) AND id <> ?", in.Name, id).Count(&exists)
	if exists > 0 {
		bad(c, "分类已存在")
		return
	}
	if err := a.DB.Model(&category).Updates(map[string]any{"name": in.Name, "sort": in.Sort}).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存分类失败")
		return
	}
	category.Name = in.Name
	category.Sort = in.Sort
	a.logAction(c, "更新分类", "category", category.ID, category.Name)
	c.JSON(http.StatusOK, gin.H{"category": category})
}

// CategoryDelete 删除分类并解除文档关联。
func (a *API) CategoryDelete(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var category models.Category
	if err := a.DB.First(&category, id).Error; err != nil {
		fail(c, http.StatusNotFound, "分类不存在")
		return
	}
	var moved int64
	err := a.DB.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&models.Document{}).Where("category_id = ?", id).UpdateColumn("category_id", nil)
		if res.Error != nil {
			return res.Error
		}
		moved = res.RowsAffected
		// 历史版本里也存着 category_id，不清理的话恢复旧版本会带回已删除的分类。
		if err := tx.Model(&models.DocumentRevision{}).Where("category_id = ?", id).
			UpdateColumn("category_id", nil).Error; err != nil {
			return err
		}
		return tx.Delete(&category).Error
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除分类失败")
		return
	}
	a.logAction(c, "删除分类", "category", category.ID, category.Name)
	c.JSON(http.StatusOK, gin.H{"ok": true, "moved": moved})
}
