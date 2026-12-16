package handlers

import (
	"log"
	"net/http"
	"runtime"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

var serverStartedAt = time.Now()

// startOfLocalDay 返回给定时间所在本地自然日的零点。
func startOfLocalDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// AdminDashboard 汇总后台仪表盘指标。
func (a *API) AdminDashboard(c *gin.Context) {
	days := 7
	switch c.DefaultQuery("range", "7") {
	case "30":
		days = 30
	case "90":
		days = 90
	}
	now := time.Now()
	start := startOfLocalDay(now.AddDate(0, 0, -(days - 1)))
	dates := make([]string, days)
	dateIndex := make(map[string]int, days)
	for i := 0; i < days; i++ {
		dates[i] = start.AddDate(0, 0, i).Format("2006-01-02")
		dateIndex[dates[i]] = i
	}
	views := make([]int, days)
	content := make([]int, days)
	users := make([]int, days)

	// 数据库故障不能让看板静默显示全 0，先收集首个错误，最后统一 5xx。
	var loadErr error
	chk := func(err error) {
		if err != nil && loadErr == nil {
			loadErr = err
		}
	}
	// 分桶用本地日期：MySQL 驱动下 CreatedAt 是 UTC 时刻，直接 Format 会把
	// 本地 00:00–08:00 的创建记录算到前一天。
	dayOf := func(t time.Time) string { return t.Local().Format("2006-01-02") }

	var daily []models.DocDailyStat
	chk(a.DB.Where("day >= ?", dates[0]).Find(&daily).Error)
	for _, stat := range daily {
		if index, ok := dateIndex[stat.Day]; ok {
			views[index] += stat.Views
		}
	}

	var recentDocs []models.Document
	chk(a.DB.Select("created_at").Where("created_at >= ?", start).Find(&recentDocs).Error)
	for _, doc := range recentDocs {
		if index, ok := dateIndex[dayOf(doc.CreatedAt)]; ok {
			content[index]++
		}
	}

	var recentUsers []models.User
	chk(a.DB.Select("created_at").Where("created_at >= ?", start).Find(&recentUsers).Error)
	for _, user := range recentUsers {
		if index, ok := dateIndex[dayOf(user.CreatedAt)]; ok {
			users[index]++
		}
	}

	var totalViews int64
	chk(a.DB.Model(&models.Document{}).Where("kind IN ?", models.ContentKinds()).Where("status = ?", models.StatusPublished).
		Select("COALESCE(SUM(view_count), 0)").Scan(&totalViews).Error)

	var top []models.Document
	topQuery := a.DB.Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Preload("Category").
		Where("kind IN ?", models.ContentKinds()).Where("status = ?", models.StatusPublished)
	if hidden := a.hiddenDocIDs(currentUser(c)); len(hidden) > 0 {
		topQuery = topQuery.Where("id NOT IN ?", hidden)
	}
	chk(topQuery.Order("view_count DESC, like_count DESC, id DESC").Limit(6).Find(&top).Error)
	topItems := make([]gin.H, 0, len(top))
	for _, doc := range top {
		topItems = append(topItems, gin.H{
			"id":           doc.ID,
			"kind":         doc.Kind,
			"title":        doc.Title,
			"viewCount":    doc.ViewCount,
			"likeCount":    doc.LikeCount,
			"commentCount": doc.CommentCount,
			"category":     doc.Category,
			"author":       toBrief(doc.Author),
		})
	}

	if loadErr != nil {
		log.Printf("看板数据加载失败: %v", loadErr)
		fail(c, http.StatusServiceUnavailable, "看板数据加载失败，请稍后重试")
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"range": days,
		"summary": gin.H{
			"views":      totalViews,
			"viewsRange": sumInts(views),
			"newUsers":   sumInts(users),
			"newContent": sumInts(content),
		},
		"trend": gin.H{
			"dates":   dates,
			"views":   views,
			"content": content,
			"users":   users,
		},
		"top":         topItems,
		"generatedAt": now,
	})
}

// sumInts 求整数切片之和。
func sumInts(values []int) int {
	total := 0
	for _, value := range values {
		total += value
	}
	return total
}

func (a *API) AdminSystem(c *gin.Context) {
	var imageCount, uploadBytes int64
	if err := a.DB.Model(&models.Image{}).Count(&imageCount).Error; err != nil {
		fail(c, 500, "读取图片数量失败")
		return
	}
	if err := a.DB.Model(&models.Image{}).Select("COALESCE(SUM(size), 0)").Scan(&uploadBytes).Error; err != nil {
		fail(c, 500, "读取存储占用失败")
		return
	}
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	redisStatus := "off"
	if a.Cache.Enabled() {
		redisStatus = "up"
		if err := a.Cache.Ping(c.Request.Context()); err != nil {
			redisStatus = "down"
		}
	}

	c.JSON(http.StatusOK, gin.H{"images": imageCount, "uploadBytes": uploadBytes,
		"system": gin.H{
			"db":          a.Cfg.DBDriver,
			"redis":       redisStatus,
			"storage":     a.Cfg.StorageProvider,
			"goVersion":   runtime.Version(),
			"goroutines":  runtime.NumGoroutine(),
			"memoryBytes": mem.Alloc,
			"uptimeSec":   int64(time.Since(serverStartedAt).Seconds()),
		},
	})
}
