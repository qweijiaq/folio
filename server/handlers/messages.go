package handlers

import (
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type conversationOut struct {
	User        userBrief `json:"user"`
	LastMessage string    `json:"lastMessage"`
	LastAt      time.Time `json:"lastAt"`
	Unread      int       `json:"unread"`
}

func (a *API) Conversations(c *gin.Context) {
	me := currentUser(c)
	// 每个会话取自己的最近一条消息，而不是全局最近 1000 条：
	// 否则长会话会把老会话挤出列表，未读数也会被窗口截断，与 Inbox 的口径对不上。
	type peerLast struct {
		PeerID uint
		LastID uint
	}
	var sent, received []peerLast
	if err := a.DB.Model(&models.Message{}).
		Select("receiver_id AS peer_id, MAX(id) AS last_id").
		Where("sender_id = ?", me.ID).Group("receiver_id").Scan(&sent).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取会话失败")
		return
	}
	if err := a.DB.Model(&models.Message{}).
		Select("sender_id AS peer_id, MAX(id) AS last_id").
		Where("receiver_id = ?", me.ID).Group("sender_id").Scan(&received).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取会话失败")
		return
	}
	lastByPeer := make(map[uint]uint, len(sent)+len(received))
	for _, row := range append(sent, received...) {
		if cur, ok := lastByPeer[row.PeerID]; !ok || row.LastID > cur {
			lastByPeer[row.PeerID] = row.LastID
		}
	}
	if len(lastByPeer) == 0 {
		c.JSON(http.StatusOK, gin.H{"items": []conversationOut{}})
		return
	}

	var unreadRows []struct {
		PeerID uint
		Unread int64
	}
	if err := a.DB.Model(&models.Message{}).
		Select("sender_id AS peer_id, COUNT(*) AS unread").
		Where("receiver_id = ? AND read_at IS NULL", me.ID).Group("sender_id").Scan(&unreadRows).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取会话失败")
		return
	}
	unreadByPeer := make(map[uint]int64, len(unreadRows))
	for _, row := range unreadRows {
		unreadByPeer[row.PeerID] = row.Unread
	}

	peerIDs := make([]uint, 0, len(lastByPeer))
	lastIDs := make([]uint, 0, len(lastByPeer))
	for peerID, lastID := range lastByPeer {
		peerIDs = append(peerIDs, peerID)
		lastIDs = append(lastIDs, lastID)
	}
	var lastMsgs []models.Message
	if err := a.DB.Where("id IN ?", lastIDs).Find(&lastMsgs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取会话失败")
		return
	}
	msgByID := make(map[uint]models.Message, len(lastMsgs))
	for _, m := range lastMsgs {
		msgByID[m.ID] = m
	}
	// 一次取出全部对端用户，避免每个会话一次查询。
	var peerUsers []models.User
	if err := a.DB.Select("id", "username", "nickname", "bio", "role", "created_at").
		Where("id IN ?", peerIDs).Find(&peerUsers).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取会话失败")
		return
	}
	usersByID := make(map[uint]models.User, len(peerUsers))
	for _, u := range peerUsers {
		usersByID[u.ID] = u
	}

	items := make([]conversationOut, 0, len(peerIDs))
	for _, peerID := range peerIDs {
		u, ok := usersByID[peerID]
		if !ok {
			continue
		}
		last, ok := msgByID[lastByPeer[peerID]]
		if !ok {
			continue
		}
		preview := last.Content
		if last.Type == models.MessageImage {
			if preview == "" {
				preview = "[图片]"
			} else {
				preview = "[图片] " + preview
			}
		}
		items = append(items, conversationOut{
			User:        toBrief(u),
			LastMessage: preview,
			LastAt:      last.CreatedAt,
			Unread:      int(unreadByPeer[peerID]),
		})
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].LastAt.After(items[j].LastAt) })
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *API) MessageThread(c *gin.Context) {
	me := currentUser(c)
	peer, err := a.userByName(c.Param("username"))
	if err != nil {
		fail(c, http.StatusNotFound, "用户不存在")
		return
	}
	if peer.ID == me.ID {
		bad(c, "不能和自己聊天")
		return
	}
	q := a.DB.Where("(sender_id = ? AND receiver_id = ?) OR (sender_id = ? AND receiver_id = ?)",
		me.ID, peer.ID, peer.ID, me.ID)
	if before, _ := strconv.ParseUint(c.Query("before"), 10, 64); before > 0 {
		q = q.Where("id < ?", before)
	}
	const pageSize = 50
	// 显式初始化成空切片：没有消息时序列化成 []，前端不必为 null 额外兜底。
	msgs := make([]models.Message, 0, pageSize+1)
	if err := q.Order("id DESC").Limit(pageSize + 1).Find(&msgs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取消息失败")
		return
	}
	hasMore := len(msgs) > pageSize
	if hasMore {
		msgs = msgs[:pageSize]
	}
	for i, j := 0, len(msgs)-1; i < j; i, j = i+1, j-1 {
		msgs[i], msgs[j] = msgs[j], msgs[i]
	}

	now := time.Now()
	a.DB.Model(&models.Message{}).
		Where("sender_id = ? AND receiver_id = ? AND read_at IS NULL", peer.ID, me.ID).
		UpdateColumn("read_at", now)

	c.JSON(http.StatusOK, gin.H{"peer": toBrief(*peer), "items": msgs, "hasMore": hasMore})
}

func (a *API) MessageSend(c *gin.Context) {
	me := currentUser(c)
	if ok, retry := a.Limiter.Allow(userRateKey("message", me.ID), 120, time.Minute); !ok {
		tooMany(c, retry)
		return
	}
	peer, err := a.userByName(c.Param("username"))
	if err != nil {
		fail(c, http.StatusNotFound, "用户不存在")
		return
	}
	if peer.ID == me.ID {
		bad(c, "不能给自己发私信")
		return
	}
	if !a.userSetting(peer.ID).OpenPrivateChat {
		fail(c, http.StatusForbidden, "对方暂不接收私信")
		return
	}
	var in struct {
		Type     string `json:"type"`
		Content  string `json:"content"`
		ImageURL string `json:"imageURL"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	messageType := strings.ToLower(trim(in.Type))
	if messageType == "" {
		messageType = models.MessageText
	}
	if messageType != models.MessageText && messageType != models.MessageImage {
		bad(c, "消息类型不正确")
		return
	}
	in.Content = trim(in.Content)
	in.ImageURL = trim(in.ImageURL)
	if messageType == models.MessageText {
		if runeLen(in.Content) < 1 || runeLen(in.Content) > 1000 {
			bad(c, "消息长度需在 1-1000 个字符之间")
			return
		}
	} else {
		if runeLen(in.Content) > 500 {
			bad(c, "图片说明最多 500 个字符")
			return
		}
		if in.ImageURL == "" || strings.Contains(in.ImageURL, "..") || runeLen(in.ImageURL) > 512 {
			bad(c, "图片地址不正确")
			return
		}
		// 本地存储返回 /uploads/...，七牛存储返回完整 URL；两种都要能发。
		query := a.DB.Where("user_id = ?", me.ID)
		switch {
		case strings.HasPrefix(in.ImageURL, "/uploads/"):
			query = query.Where("path = ?", strings.TrimPrefix(in.ImageURL, "/uploads/"))
		case strings.HasPrefix(in.ImageURL, "http://"), strings.HasPrefix(in.ImageURL, "https://"):
			parsed, err := url.Parse(in.ImageURL)
			if err != nil || parsed.Host == "" {
				bad(c, "图片地址不正确")
				return
			}
			// 同时按对象键匹配，切换七牛绑定域名后旧图仍可发送。
			query = query.Where("(url = ? OR path = ?)", in.ImageURL, strings.TrimPrefix(parsed.Path, "/"))
		default:
			bad(c, "图片地址不正确")
			return
		}
		var image models.Image
		if err := query.First(&image).Error; err != nil {
			bad(c, "图片不存在或不属于你")
			return
		}
		// 归属校验只比对对象键，落库要换成服务端认可的地址，
		// 否则客户端可以用同一个 path 指向任意第三方主机。
		in.ImageURL = a.imageURLFor(image)
	}
	m := models.Message{
		SenderID:   me.ID,
		ReceiverID: peer.ID,
		Type:       messageType,
		Content:    in.Content,
		ImageURL:   in.ImageURL,
	}
	if err := a.DB.Create(&m).Error; err != nil {
		fail(c, http.StatusInternalServerError, "发送失败")
		return
	}
	a.Hub.send([]uint{me.ID, peer.ID}, gin.H{"type": "message", "message": m})
	c.JSON(http.StatusCreated, gin.H{"message": m})
}

func (a *API) Inbox(c *gin.Context) {
	me := currentUser(c)
	var messages, notifications int64
	a.DB.Model(&models.Message{}).Where("receiver_id = ? AND read_at IS NULL", me.ID).Count(&messages)
	a.DB.Model(&models.Notification{}).Where("user_id = ? AND `read` = ?", me.ID, false).Count(&notifications)
	c.JSON(http.StatusOK, gin.H{
		"messages":      messages,
		"notifications": notifications,
		"notices":       a.unreadNoticeCount(me.ID),
	})
}

func (a *API) Notifications(c *gin.Context) {
	me := currentUser(c)
	q := a.DB.Model(&models.Notification{}).Where("user_id = ?", me.ID)
	if typ := trim(c.Query("type")); typ != "" && typ != "all" {
		q = q.Where("type = ?", typ)
	}
	if c.Query("unread") == "1" || c.Query("unread") == "true" {
		q = q.Where("`read` = ?", false)
	}
	var items []models.Notification
	// 通知列表是用户判断"有没有人找我"的唯一入口：读失败必须报错，
	// 静默返回空列表会让用户以为一切已读、没有新消息。
	if err := q.Preload("Actor", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Order("id DESC").Limit(60).Find(&items).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}

	var unread int64
	if err := a.DB.Model(&models.Notification{}).Where("user_id = ? AND `read` = ?", me.ID, false).Count(&unread).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}

	var rows []struct {
		Type  string
		Count int64
	}
	if err := a.DB.Model(&models.Notification{}).Select("type, COUNT(*) AS count").Where("user_id = ?", me.ID).Group("type").Scan(&rows).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	counts := map[string]int64{"all": 0}
	for _, row := range rows {
		counts[row.Type] = row.Count
		counts["all"] += row.Count
	}

	notices, noticeUnread := a.noticesFor(me.ID, 5)
	c.JSON(http.StatusOK, gin.H{
		"items":        items,
		"unread":       unread,
		"counts":       counts,
		"notices":      notices,
		"noticeUnread": noticeUnread,
	})
}

func (a *API) NotificationRead(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	me := currentUser(c)
	var notice models.Notification
	if err := a.DB.Where("id = ? AND user_id = ?", id, me.ID).First(&notice).Error; err != nil {
		fail(c, http.StatusNotFound, "通知不存在")
		return
	}
	if !notice.Read {
		a.DB.Model(&notice).UpdateColumn("`read`", true)
	}
	var unread int64
	a.DB.Model(&models.Notification{}).Where("user_id = ? AND `read` = ?", me.ID, false).Count(&unread)
	c.JSON(http.StatusOK, gin.H{"ok": true, "unread": unread})
}

func (a *API) NotificationsRead(c *gin.Context) {
	me := currentUser(c)
	a.DB.Model(&models.Notification{}).Where("user_id = ? AND `read` = ?", me.ID, false).UpdateColumn("`read`", true)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
