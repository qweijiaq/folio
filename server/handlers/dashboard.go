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

func startOfLocalDay(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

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
	logins := make([]int, days)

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

	var loginLogs []models.OperationLog
	chk(a.DB.Select("created_at").Where("action = ? AND created_at >= ?", "登录", start).Find(&loginLogs).Error)
	for _, entry := range loginLogs {
		if index, ok := dateIndex[dayOf(entry.CreatedAt)]; ok {
			logins[index]++
		}
	}

	var articles, docs, drafts, scheduled, userCount, comments, likes, favorites, messages, totalViews int64
	chk(a.DB.Model(&models.Document{}).Where("kind = ? AND status = ?", models.KindArticle, models.StatusPublished).Count(&articles).Error)
	chk(a.DB.Model(&models.Document{}).Where("kind = ? AND status = ?", models.KindDoc, models.StatusPublished).Count(&docs).Error)
	chk(a.DB.Model(&models.Document{}).Where("status = ?", models.StatusDraft).Count(&drafts).Error)
	chk(a.DB.Model(&models.Document{}).Where("status = ?", models.StatusScheduled).Count(&scheduled).Error)
	chk(a.DB.Model(&models.User{}).Count(&userCount).Error)
	chk(a.DB.Model(&models.Comment{}).Count(&comments).Error)
	chk(a.DB.Model(&models.Like{}).Count(&likes).Error)
	chk(a.DB.Model(&models.Favorite{}).Count(&favorites).Error)
	chk(a.DB.Model(&models.Message{}).Count(&messages).Error)
	chk(a.DB.Model(&models.Document{}).Where("status = ?", models.StatusPublished).
		Select("COALESCE(SUM(view_count), 0)").Scan(&totalViews).Error)

	var todayLogins int64
	chk(a.DB.Model(&models.OperationLog{}).Where("action = ? AND created_at >= ?", "登录", startOfLocalDay(now)).Count(&todayLogins).Error)

	var imageCount int64
	var uploadBytes int64
	chk(a.DB.Model(&models.Image{}).Count(&imageCount).Error)
	chk(a.DB.Model(&models.Image{}).Select("COALESCE(SUM(size), 0)").Scan(&uploadBytes).Error)

	var top []models.Document
	topQuery := a.DB.Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Preload("Category").
		Where("status = ?", models.StatusPublished)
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

	// 操作日志含 IP、UA 与审计细节，完整列表在 /admin/logs 是 SuperAdminOnly。
	// 看板只给相同权限的人看原始记录，其他 staff 只拿脱敏摘要。
	var activity []models.OperationLog
	chk(a.DB.Where("created_at >= ?", start).Order("id DESC").Limit(8).Find(&activity).Error)
	superAdmin := isSuperAdmin(currentUser(c))
	activityItems := make([]gin.H, 0, len(activity))
	for _, entry := range activity {
		if superAdmin {
			activityItems = append(activityItems, gin.H{
				"id":         entry.ID,
				"action":     entry.Action,
				"targetType": entry.TargetType,
				"targetID":   entry.TargetID,
				"detail":     entry.Detail,
				"username":   entry.Username,
				"ip":         entry.IP,
				"userAgent":  entry.UserAgent,
				"createdAt":  entry.CreatedAt,
			})
			continue
		}
		activityItems = append(activityItems, gin.H{
			"id":         entry.ID,
			"action":     entry.Action,
			"targetType": entry.TargetType,
			"targetID":   entry.TargetID,
			"createdAt":  entry.CreatedAt,
		})
	}

	if loadErr != nil {
		log.Printf("看板数据加载失败: %v", loadErr)
		fail(c, http.StatusServiceUnavailable, "看板数据加载失败，请稍后重试")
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

	c.JSON(http.StatusOK, gin.H{
		"range": days,
		"summary": gin.H{
			"articles":    articles,
			"docs":        docs,
			"drafts":      drafts,
			"scheduled":   scheduled,
			"users":       userCount,
			"comments":    comments,
			"likes":       likes,
			"favorites":   favorites,
			"messages":    messages,
			"views":       totalViews,
			"viewsRange":  sumInts(views),
			"newUsers":    sumInts(users),
			"newContent":  sumInts(content),
			"todayLogins": todayLogins,
			"images":      imageCount,
			"uploadBytes": uploadBytes,
		},
		"trend": gin.H{
			"dates":   dates,
			"views":   views,
			"content": content,
			"users":   users,
			"logins":  logins,
		},
		"top":      topItems,
		"activity": activityItems,
		"system": gin.H{
			"db":          a.Cfg.DBDriver,
			"redis":       redisStatus,
			"storage":     a.Cfg.StorageProvider,
			"goVersion":   runtime.Version(),
			"goroutines":  runtime.NumGoroutine(),
			"memoryBytes": mem.Alloc,
			"uptimeSec":   int64(time.Since(serverStartedAt).Seconds()),
		},
		"generatedAt": now,
	})
}

func sumInts(values []int) int {
	total := 0
	for _, value := range values {
		total += value
	}
	return total
}
