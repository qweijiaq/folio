package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (a *API) ensureDefaultFolder(userID uint) (*models.FavoriteFolder, error) {
	var folder models.FavoriteFolder
	err := a.DB.Where("user_id = ? AND is_default = ?", userID, true).First(&folder).Error
	if err == nil {
		return &folder, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		// 只有“确实没有默认收藏夹”才走创建分支，数据库故障不能当成空记录。
		return nil, err
	}
	folder = models.FavoriteFolder{UserID: userID, Name: "默认收藏夹", IsDefault: true}
	if createErr := a.DB.Create(&folder).Error; createErr != nil {
		if findErr := a.DB.Where("user_id = ? AND name = ?", userID, "默认收藏夹").First(&folder).Error; findErr != nil {
			return nil, createErr
		}
		a.DB.Model(&folder).UpdateColumn("is_default", true)
	}
	a.DB.Model(&models.Favorite{}).
		Where("user_id = ? AND (folder_id IS NULL OR folder_id = 0)", userID).
		UpdateColumn("folder_id", folder.ID)
	return &folder, nil
}

func (a *API) FavoriteFolderList(c *gin.Context) {
	me := currentUser(c)
	if _, err := a.ensureDefaultFolder(me.ID); err != nil {
		fail(c, http.StatusInternalServerError, "读取收藏夹失败")
		return
	}
	var folders []models.FavoriteFolder
	if err := a.DB.Where("user_id = ?", me.ID).Order("is_default DESC, sort ASC, id ASC").Find(&folders).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取收藏夹失败")
		return
	}
	// 一次聚合算条目数，替代每个收藏夹一次 COUNT。
	type folderCount struct {
		FolderID uint
		Total    int64
	}
	var rows []folderCount
	if err := a.DB.Model(&models.Favorite{}).
		Select("folder_id, COUNT(*) AS total").
		Where("user_id = ?", me.ID).Group("folder_id").Scan(&rows).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取收藏夹失败")
		return
	}
	counts := make(map[uint]int64, len(rows))
	for _, row := range rows {
		counts[row.FolderID] = row.Total
	}
	items := make([]gin.H, 0, len(folders))
	for _, folder := range folders {
		count := counts[folder.ID]
		items = append(items, gin.H{
			"id":        folder.ID,
			"name":      folder.Name,
			"isDefault": folder.IsDefault,
			"sort":      folder.Sort,
			"count":     count,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *API) FavoriteFolderCreate(c *gin.Context) {
	me := currentUser(c)
	var in struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	in.Name = trim(in.Name)
	if runeLen(in.Name) < 1 || runeLen(in.Name) > 20 {
		bad(c, "收藏夹名称需在 1-20 个字符之间")
		return
	}
	if _, err := a.ensureDefaultFolder(me.ID); err != nil {
		fail(c, http.StatusInternalServerError, "创建收藏夹失败")
		return
	}
	var exists int64
	if err := a.DB.Model(&models.FavoriteFolder{}).Where("user_id = ? AND lower(name) = lower(?)", me.ID, in.Name).Count(&exists).Error; err != nil {
		fail(c, http.StatusInternalServerError, "创建收藏夹失败")
		return
	}
	if exists > 0 {
		bad(c, "收藏夹已存在")
		return
	}
	folder := models.FavoriteFolder{UserID: me.ID, Name: in.Name}
	if err := a.DB.Create(&folder).Error; err != nil {
		fail(c, http.StatusInternalServerError, "创建收藏夹失败")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"folder": folder})
}

func (a *API) FavoriteFolderUpdate(c *gin.Context) {
	me := currentUser(c)
	id, ok := paramID(c)
	if !ok {
		return
	}
	var folder models.FavoriteFolder
	if err := a.DB.Where("id = ? AND user_id = ?", id, me.ID).First(&folder).Error; err != nil {
		fail(c, http.StatusNotFound, "收藏夹不存在")
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	in.Name = trim(in.Name)
	if runeLen(in.Name) < 1 || runeLen(in.Name) > 20 {
		bad(c, "收藏夹名称需在 1-20 个字符之间")
		return
	}
	var exists int64
	if err := a.DB.Model(&models.FavoriteFolder{}).
		Where("user_id = ? AND lower(name) = lower(?) AND id <> ?", me.ID, in.Name, folder.ID).
		Count(&exists).Error; err != nil {
		fail(c, http.StatusInternalServerError, "重命名收藏夹失败")
		return
	}
	if exists > 0 {
		bad(c, "收藏夹已存在")
		return
	}
	if err := a.DB.Model(&folder).UpdateColumn("name", in.Name).Error; err != nil {
		fail(c, http.StatusInternalServerError, "重命名收藏夹失败")
		return
	}
	folder.Name = in.Name
	c.JSON(http.StatusOK, gin.H{"folder": folder})
}

func (a *API) FavoriteFolderDelete(c *gin.Context) {
	me := currentUser(c)
	id, ok := paramID(c)
	if !ok {
		return
	}
	var folder models.FavoriteFolder
	if err := a.DB.Where("id = ? AND user_id = ?", id, me.ID).First(&folder).Error; err != nil {
		fail(c, http.StatusNotFound, "收藏夹不存在")
		return
	}
	if folder.IsDefault {
		bad(c, "默认收藏夹不能删除")
		return
	}
	defaultFolder, err := a.ensureDefaultFolder(me.ID)
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除收藏夹失败")
		return
	}
	var moved int64
	err = a.DB.Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&models.Favorite{}).
			Where("user_id = ? AND folder_id = ?", me.ID, folder.ID).
			UpdateColumn("folder_id", defaultFolder.ID)
		if res.Error != nil {
			return res.Error
		}
		moved = res.RowsAffected
		return tx.Delete(&folder).Error
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除收藏夹失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "moved": moved, "defaultFolderID": defaultFolder.ID})
}

func (a *API) canViewPublicCollections(target *models.User, viewer *models.User) (bool, bool) {
	setting := a.userSetting(target.ID)
	allowed := setting.OpenCollect || (viewer != nil && viewer.ID == target.ID) || isSuperAdmin(viewer)
	return allowed, setting.OpenCollect
}

func (a *API) PublicFavoriteFolders(c *gin.Context) {
	target, err := a.userByName(c.Param("username"))
	if err != nil {
		fail(c, http.StatusNotFound, "用户不存在")
		return
	}
	viewer := currentUser(c)
	allowed, _ := a.canViewPublicCollections(target, viewer)
	if !allowed {
		c.JSON(http.StatusOK, gin.H{"items": []gin.H{}, "hidden": true})
		return
	}
	var folders []models.FavoriteFolder
	if err := a.DB.Where("user_id = ?", target.ID).Order("is_default DESC, sort ASC, id ASC").Find(&folders).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取收藏夹失败")
		return
	}
	// 一次 JOIN + GROUP BY 算出每个收藏夹的可见条目数，替代每个文件夹一次 COUNT。
	hidden := a.hiddenDocIDs(viewer)
	type folderCount struct {
		FolderID uint
		Total    int64
	}
	var rows []folderCount
	countQuery := a.DB.Table("favorites").
		Select("favorites.folder_id AS folder_id, COUNT(*) AS total").
		Joins("JOIN documents ON documents.id = favorites.doc_id").
		Where("favorites.user_id = ? AND documents.status = ?", target.ID, models.StatusPublished).
		Group("favorites.folder_id")
	if len(hidden) > 0 {
		countQuery = countQuery.Where("documents.id NOT IN ?", hidden)
	}
	if err := countQuery.Scan(&rows).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取收藏夹失败")
		return
	}
	counts := make(map[uint]int64, len(rows))
	for _, row := range rows {
		counts[row.FolderID] = row.Total
	}
	items := make([]gin.H, 0, len(folders))
	for _, folder := range folders {
		count := counts[folder.ID]
		items = append(items, gin.H{
			"id":        folder.ID,
			"name":      folder.Name,
			"isDefault": folder.IsDefault,
			"count":     count,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "hidden": false})
}

func (a *API) PublicFavorites(c *gin.Context) {
	target, err := a.userByName(c.Param("username"))
	if err != nil {
		fail(c, http.StatusNotFound, "用户不存在")
		return
	}
	viewer := currentUser(c)
	allowed, _ := a.canViewPublicCollections(target, viewer)
	if !allowed {
		c.JSON(http.StatusOK, gin.H{"items": []gin.H{}, "total": 0, "hidden": true})
		return
	}
	page, size := pageParams(c)
	if size > 30 {
		size = 30
	}
	var folder models.FavoriteFolder
	if value := trim(c.Query("folderID")); value != "" {
		id, err := strconv.ParseUint(value, 10, 64)
		if err != nil || id == 0 {
			bad(c, "收藏夹不存在")
			return
		}
		if err := a.DB.Where("id = ? AND user_id = ?", uint(id), target.ID).First(&folder).Error; err != nil {
			bad(c, "收藏夹不存在")
			return
		}
	} else if err := a.DB.Where("user_id = ? AND is_default = ?", target.ID, true).First(&folder).Error; err != nil {
		c.JSON(http.StatusOK, gin.H{"items": []gin.H{}, "total": 0, "hidden": false, "folderID": 0})
		return
	}

	query := a.DB.Table("favorites").
		Joins("JOIN documents ON documents.id = favorites.doc_id").
		Where("favorites.user_id = ? AND favorites.folder_id = ? AND documents.status = ?", target.ID, folder.ID, models.StatusPublished)
	if hidden := a.hiddenDocIDs(viewer); len(hidden) > 0 {
		query = query.Where("documents.id NOT IN ?", hidden)
	}
	var total int64
	query.Count(&total)
	var favorites []models.Favorite
	query.Select("favorites.*").Order("favorites.id DESC").Offset((page - 1) * size).Limit(size).Find(&favorites)
	ids := make([]uint, 0, len(favorites))
	for _, favorite := range favorites {
		ids = append(ids, favorite.DocID)
	}
	var docs []models.Document
	if len(ids) > 0 {
		if err := a.DB.Preload("Category").Preload("Author", func(db *gorm.DB) *gorm.DB {
			return db.Select("id", "username", "nickname", "bio", "role", "created_at")
		}).Where("id IN ?", ids).Find(&docs).Error; err != nil {
			fail(c, http.StatusInternalServerError, "读取失败")
			return
		}
	}
	byID := map[uint]models.Document{}
	for _, doc := range docs {
		byID[doc.ID] = doc
	}
	items := make([]models.Document, 0, len(ids))
	for _, id := range ids {
		if doc, ok := byID[id]; ok {
			doc.Content = ""
			items = append(items, doc)
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"items":    items,
		"total":    total,
		"page":     page,
		"pageSize": size,
		"folderID": folder.ID,
		"hidden":   false,
	})
}
