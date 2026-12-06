package handlers

import (
	"log"
	"net/http"
	"net/url"
	"strings"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (a *API) noticesFor(userID uint, limit int) ([]gin.H, int64) {
	var notices []models.GlobalNotice
	a.DB.Order("id DESC").Limit(limit).Find(&notices)
	ids := make([]uint, 0, len(notices))
	for _, n := range notices {
		ids = append(ids, n.ID)
	}
	read := map[uint]bool{}
	if len(ids) > 0 {
		var rows []models.NoticeRead
		a.DB.Where("user_id = ? AND notice_id IN ?", userID, ids).Find(&rows)
		for _, row := range rows {
			read[row.NoticeID] = true
		}
	}
	items := make([]gin.H, 0, len(notices))
	for _, n := range notices {
		items = append(items, gin.H{
			"id":            n.ID,
			"title":         n.Title,
			"content":       n.Content,
			"link":          n.Link,
			"createdBy":     n.CreatedBy,
			"createdByName": n.CreatedByName,
			"createdAt":     n.CreatedAt,
			"read":          read[n.ID],
		})
	}
	return items, a.unreadNoticeCount(userID)
}

func (a *API) unreadNoticeCount(userID uint) int64 {
	// 用子查询交给数据库做反连接：已读记录再多也不会撑爆绑定变量上限。
	read := a.DB.Model(&models.NoticeRead{}).Select("notice_id").Where("user_id = ?", userID)
	var unread int64
	if err := a.DB.Model(&models.GlobalNotice{}).Where("id NOT IN (?)", read).Count(&unread).Error; err != nil {
		log.Printf("统计未读公告失败: %v", err)
		return 0
	}
	return unread
}

func (a *API) Notices(c *gin.Context) {
	me := currentUser(c)
	items, unread := a.noticesFor(me.ID, 20)
	// total 是全部公告数：列表只展示最近 20 条，若只给 unread 角标、不给总数，
	// 用户看到「5 条未读」却不知道还有没有更早的公告。
	var total int64
	if err := a.DB.Model(&models.GlobalNotice{}).Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取公告失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "unread": unread, "total": total})
}

func (a *API) NoticesRead(c *gin.Context) {
	me := currentUser(c)
	var ids []uint
	if err := a.DB.Model(&models.GlobalNotice{}).Pluck("id", &ids).Error; err != nil {
		fail(c, http.StatusInternalServerError, "标记已读失败")
		return
	}
	if len(ids) > 0 {
		rows := make([]models.NoticeRead, 0, len(ids))
		for _, id := range ids {
			rows = append(rows, models.NoticeRead{NoticeID: id, UserID: me.ID})
		}
		// 一次批量写入，已读过的靠 (notice_id, user_id) 唯一索引做 DoNothing 跳过。
		if err := a.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error; err != nil {
			fail(c, http.StatusInternalServerError, "标记已读失败")
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (a *API) AdminNotices(c *gin.Context) {
	var notices []models.GlobalNotice
	a.DB.Order("id DESC").Limit(100).Find(&notices)
	c.JSON(http.StatusOK, gin.H{"items": notices})
}

type noticeInput struct {
	Title   string `json:"title"`
	Content string `json:"content"`
	Link    string `json:"link"`
}

// noticeLinkAllowed 只放行站内路径与 http(s) 绝对地址。
// 以 "/" 开头不等价于站内：`//evil.example` 是协议相对地址，
// `/\evil.example` 在浏览器规范化后同样会跳到站外，两种都要拒绝。
func noticeLinkAllowed(link string) bool {
	if strings.HasPrefix(link, "//") || strings.HasPrefix(link, "/\\") {
		return false
	}
	if strings.HasPrefix(link, "/") {
		return true
	}
	if !strings.HasPrefix(link, "http://") && !strings.HasPrefix(link, "https://") {
		return false
	}
	parsed, err := url.Parse(link)
	return err == nil && parsed.Host != ""
}

func (a *API) AdminNoticeCreate(c *gin.Context) {
	var in noticeInput
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	in.Title = trim(in.Title)
	in.Content = trim(in.Content)
	in.Link = trim(in.Link)
	if runeLen(in.Title) < 1 || runeLen(in.Title) > 80 {
		bad(c, "公告标题需在 1-80 个字符之间")
		return
	}
	if runeLen(in.Content) < 1 || runeLen(in.Content) > 1000 {
		bad(c, "公告内容需在 1-1000 个字符之间")
		return
	}
	if runeLen(in.Link) > 255 {
		bad(c, "公告链接最多 255 个字符")
		return
	}
	if in.Link != "" && !noticeLinkAllowed(in.Link) {
		bad(c, "公告链接需以 / 或 http(s):// 开头")
		return
	}
	me := currentUser(c)
	notice := models.GlobalNotice{
		Title:         in.Title,
		Content:       in.Content,
		Link:          in.Link,
		CreatedBy:     me.ID,
		CreatedByName: me.Nickname,
	}
	if err := a.DB.Create(&notice).Error; err != nil {
		fail(c, http.StatusInternalServerError, "发布公告失败")
		return
	}
	a.logAction(c, "发布公告", "notice", notice.ID, notice.Title)
	c.JSON(http.StatusCreated, gin.H{"notice": notice})
}

func (a *API) AdminNoticeDelete(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var notice models.GlobalNotice
	if err := a.DB.First(&notice, id).Error; err != nil {
		fail(c, http.StatusNotFound, "公告不存在")
		return
	}
	err := a.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("notice_id = ?", notice.ID).Delete(&models.NoticeRead{}).Error; err != nil {
			return err
		}
		return tx.Delete(&notice).Error
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "删除公告失败")
		return
	}
	a.logAction(c, "删除公告", "notice", notice.ID, notice.Title)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
