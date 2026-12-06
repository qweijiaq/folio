package handlers

import (
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var mentionPattern = regexp.MustCompile(`(?:^|[^A-Za-z0-9_@])@([A-Za-z0-9_]{2,20})`)

func commentMentionNames(content string) []string {
	matches := mentionPattern.FindAllStringSubmatch(content, -1)
	seen := map[string]bool{}
	names := make([]string, 0, len(matches))
	for _, match := range matches {
		name := strings.ToLower(match[1])
		if seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	return names
}

type commentOut struct {
	ID          uint         `json:"id"`
	CreatedAt   time.Time    `json:"createdAt"`
	Content     string       `json:"content"`
	User        userBrief    `json:"user"`
	LikeCount   int          `json:"likeCount"`
	Liked       bool         `json:"liked"`
	ReplyToName string       `json:"replyToName"`
	Anchor      string       `json:"anchor,omitempty"`
	Quote       string       `json:"quote,omitempty"`
	Replies     []commentOut `json:"replies"`
	// ReplyTotal 是这条根评论下的全部回复数（Replies 只含前 50 条），
	// 前端据此提示"还有 N 条未展示"。
	ReplyTotal int64 `json:"replyTotal"`
}

// normalizeAnchor / normalizeQuote 服务端校验选区评论：anchor 截断到 120、quote 到 200，
// 不信任前端。anchor 为空即文章级评论（与旧行为一致）。
func normalizeAnchor(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = truncateRunes(raw, 120)
	// 只允许安全字符集（hash 十六进制或 heading id 形如 h-1）。
	for _, r := range raw {
		if !(r == '-' || r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
			return ""
		}
	}
	return raw
}

func normalizeQuote(raw string) string {
	return truncateRunes(strings.TrimSpace(raw), 200)
}

// commentReplyLimit 给单页回复总量一个上限：根评论分页了，但每条根评论的回复
// 之前是全量返回，热门帖子会把整棵回复树一次读进内存。
const commentReplyLimit = 2000

// commentReplyPerRoot 是每条根评论返回的回复上限。旧写法整页共享一个全局 Limit，
// 前排的热门根会把额度吃光，后面的根评论整段没有回复；改为取数后逐根分桶截断。
const commentReplyPerRoot = 50

func (a *API) CommentList(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	if _, ok := a.visibleDoc(c, id); !ok {
		return
	}
	page, size := pageParams(c)
	if size > 30 {
		size = 30
	}
	viewer := currentUser(c)

	// ?anchor= 只取某段的根评论；缺省取全部（文章级 + 各段落）。
	anchorFilter := normalizeAnchor(c.Query("anchor"))
	rootQuery := func() *gorm.DB {
		q := a.DB.Model(&models.Comment{}).Where("doc_id = ? AND parent_id IS NULL", id)
		if anchorFilter != "" {
			q = q.Where("anchor = ?", anchorFilter)
		}
		return q
	}

	var total int64
	rootQuery().Count(&total)

	var roots []models.Comment
	rootsQ := a.DB.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Where("doc_id = ? AND parent_id IS NULL", id)
	if anchorFilter != "" {
		rootsQ = rootsQ.Where("anchor = ?", anchorFilter)
	}
	rootsQ.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&roots)

	rootIDs := make([]uint, 0, len(roots))
	for _, r := range roots {
		rootIDs = append(rootIDs, r.ID)
	}
	// 回复整页一次取数后逐根分桶截断：每根最多 commentReplyPerRoot 条，
	// 取数总量受 commentReplyLimit 兜底，前排热根不再吃掉全部返回额度。
	repliesByRoot := map[uint][]models.Comment{}
	replyTotals := map[uint]int64{}
	allIDs := append([]uint{}, rootIDs...)
	if len(rootIDs) > 0 {
		fetchLimit := commentReplyPerRoot * len(rootIDs)
		if fetchLimit > commentReplyLimit {
			fetchLimit = commentReplyLimit
		}
		var replies []models.Comment
		a.DB.Preload("User", func(db *gorm.DB) *gorm.DB {
			return db.Select("id", "username", "nickname", "bio", "role", "created_at")
		}).Where("parent_id IN ?", rootIDs).Order("id ASC").Limit(fetchLimit).Find(&replies)
		for _, r := range replies {
			if len(repliesByRoot[*r.ParentID]) >= commentReplyPerRoot {
				continue
			}
			repliesByRoot[*r.ParentID] = append(repliesByRoot[*r.ParentID], r)
			allIDs = append(allIDs, r.ID)
		}
		// 回复总数单独聚合：每根只回前 50 条，若不告诉前端真实总数，
		// 热帖下方就只会显示 50 条且看不出还有没展开的，读者以为讨论到此为止。
		var groups []struct {
			ParentID uint
			Total    int64
		}
		if err := a.DB.Model(&models.Comment{}).
			Select("parent_id, COUNT(*) AS total").
			Where("parent_id IN ?", rootIDs).
			Group("parent_id").Scan(&groups).Error; err != nil {
			fail(c, http.StatusInternalServerError, "读取评论失败")
			return
		}
		for _, g := range groups {
			replyTotals[g.ParentID] = g.Total
		}
	}

	likedSet := map[uint]bool{}
	if viewer != nil && len(allIDs) > 0 {
		var rows []models.CommentLike
		a.DB.Where("user_id = ? AND comment_id IN ?", viewer.ID, allIDs).Find(&rows)
		for _, r := range rows {
			likedSet[r.CommentID] = true
		}
	}

	convert := func(cm models.Comment) commentOut {
		out := commentOut{
			ID:          cm.ID,
			CreatedAt:   cm.CreatedAt,
			Content:     cm.Content,
			User:        toBrief(cm.User),
			LikeCount:   cm.LikeCount,
			Liked:       likedSet[cm.ID],
			ReplyToName: cm.ReplyToName,
			Anchor:      cm.Anchor,
			Quote:       cm.Quote,
			Replies:     []commentOut{},
			ReplyTotal:  replyTotals[cm.ID],
		}
		return out
	}

	items := make([]commentOut, 0, len(roots))
	for _, r := range roots {
		out := convert(r)
		for _, rep := range repliesByRoot[r.ID] {
			out.Replies = append(out.Replies, convert(rep))
		}
		items = append(items, out)
	}
	// 分组视图：文章级评论 + 各段落评论（按 anchor）。旧前端仍可用 items。
	articleLevel := make([]commentOut, 0)
	anchorGroups := make([]gin.H, 0)
	index := map[string]int{}
	for _, item := range items {
		if item.Anchor == "" {
			articleLevel = append(articleLevel, item)
			continue
		}
		pos, ok := index[item.Anchor]
		if !ok {
			pos = len(anchorGroups)
			index[item.Anchor] = pos
			anchorGroups = append(anchorGroups, gin.H{"anchor": item.Anchor, "quote": item.Quote, "comments": []commentOut{}})
		}
		group := anchorGroups[pos]
		group["comments"] = append(group["comments"].([]commentOut), item)
	}
	c.JSON(http.StatusOK, gin.H{
		"items": items, "total": total, "page": page, "pageSize": size,
		"articleLevel": articleLevel, "anchors": anchorGroups,
	})
}

func (a *API) CommentCreate(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	doc, ok := a.visibleDoc(c, id)
	if !ok {
		return
	}
	if !doc.OpenComment {
		fail(c, http.StatusForbidden, "这篇内容已关闭评论")
		return
	}
	var in struct {
		Content  string `json:"content"`
		ParentID *uint  `json:"parentID"`
		Anchor   string `json:"anchor"`
		Quote    string `json:"quote"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	in.Content = trim(in.Content)
	if runeLen(in.Content) < 1 || runeLen(in.Content) > 800 {
		bad(c, "评论长度需在 1-800 个字符之间")
		return
	}
	u := currentUser(c)
	if ok, retry := a.Limiter.Allow(userRateKey("comment", u.ID), 10, time.Minute); !ok {
		tooMany(c, retry)
		return
	}
	cm := models.Comment{DocID: doc.ID, UserID: u.ID, Content: in.Content}
	// 段落级评论只允许挂在根评论上（回复继承父评论的段落）。
	if in.ParentID == nil {
		cm.Anchor = normalizeAnchor(in.Anchor)
		cm.Quote = normalizeQuote(in.Quote)
	}
	recipient := doc.AuthorID
	if in.ParentID != nil {
		var parent models.Comment
		if err := a.DB.Preload("User").First(&parent, *in.ParentID).Error; err != nil || parent.DocID != doc.ID {
			bad(c, "回复的评论不存在")
			return
		}
		rootID := parent.ID
		if parent.ParentID != nil {
			rootID = *parent.ParentID
		}
		cm.ParentID = &rootID
		cm.ReplyToName = parent.User.Nickname
		// 回复继承根评论的段落归属，保证同一段的讨论聚在一起。
		if parent.ParentID == nil {
			cm.Anchor = parent.Anchor
			cm.Quote = parent.Quote
		} else {
			var rootComment models.Comment
			if err := a.DB.First(&rootComment, rootID).Error; err == nil {
				cm.Anchor = rootComment.Anchor
				cm.Quote = rootComment.Quote
			}
		}
		recipient = parent.UserID
	}
	if err := a.DB.Create(&cm).Error; err != nil {
		fail(c, http.StatusInternalServerError, "评论失败")
		return
	}
	// 计数原子 +1，不用 COUNT 回写（MySQL RR 下事务内 COUNT 可能读旧快照）；
	// 冗余计数只增不减整条链路，历史漂移用后台校准一次性修。
	if err := a.DB.Model(&models.Document{}).Where("id = ?", doc.ID).
		UpdateColumn("comment_count", gorm.Expr("comment_count + 1")).Error; err != nil {
		fail(c, http.StatusInternalServerError, "评论失败")
		return
	}
	// 评论/提及通知带上 comment_id：删评论时可精确清理，不必按"最后一条"猜测。
	a.notifyWithComment(c, recipient, u.ID, models.NotifyComment, doc, ellipsisRunes(in.Content, 80), cm.ID)
	names := commentMentionNames(in.Content)
	if len(names) > 0 {
		if len(names) > 10 {
			names = names[:10]
		}
		var mentioned []models.User
		if err := a.DB.Select("id", "username").Where("lower(username) IN ?", names).Find(&mentioned).Error; err != nil {
			log.Printf("读取 @ 提及用户失败: %v", err)
		}
		for _, target := range mentioned {
			if target.ID == u.ID || target.ID == recipient {
				continue
			}
			// 被 @ 的人不一定能看这篇文档：没有阅读权限就不该收到含标题与摘要的通知。
			if !a.canViewDocument(&target, doc) {
				continue
			}
			a.notifyWithComment(c, target.ID, u.ID, models.NotifyMention, doc, ellipsisRunes(in.Content, 80), cm.ID)
		}
	}
	a.DB.Preload("User", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).First(&cm, cm.ID)
	c.JSON(http.StatusCreated, gin.H{"comment": commentOut{
		ID:          cm.ID,
		CreatedAt:   cm.CreatedAt,
		Content:     cm.Content,
		User:        toBrief(cm.User),
		ReplyToName: cm.ReplyToName,
		Anchor:      cm.Anchor,
		Quote:       cm.Quote,
		Replies:     []commentOut{},
	}})
}

func (a *API) CommentDelete(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var cm models.Comment
	if err := a.DB.First(&cm, id).Error; err != nil {
		fail(c, http.StatusNotFound, "评论不存在")
		return
	}
	u := currentUser(c)
	if cm.UserID != u.ID && !isSuperAdmin(u) {
		fail(c, http.StatusForbidden, "没有删除权限")
		return
	}
	ids := []uint{cm.ID}
	if cm.ParentID == nil {
		var replyIDs []uint
		if err := a.DB.Model(&models.Comment{}).Where("parent_id = ?", cm.ID).Pluck("id", &replyIDs).Error; err != nil {
			fail(c, http.StatusInternalServerError, "删除评论失败")
			return
		}
		ids = append(ids, replyIDs...)
	}
	// 事务结果必须检查：失败还返回 ok 会让前端以为删掉了。
	if err := a.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("comment_id IN ?", ids).Delete(&models.CommentLike{}).Error; err != nil {
			return err
		}
		// ids 已含根评论被级联删除的回复，按其清理通知，避免角标指向已不存在的评论。
		if err := tx.Where("comment_id IN ?", ids).Delete(&models.Notification{}).Error; err != nil {
			return err
		}
		return tx.Where("id IN ?", ids).Delete(&models.Comment{}).Error
	}); err != nil {
		fail(c, http.StatusInternalServerError, "删除评论失败")
		return
	}
	// 级联删除的条数就是 ids 的长度（根 + 全部回复），原子减回去并防负。
	if err := a.DB.Model(&models.Document{}).Where("id = ?", cm.DocID).
		UpdateColumn("comment_count", gorm.Expr("CASE WHEN comment_count >= ? THEN comment_count - ? ELSE 0 END", len(ids), len(ids))).Error; err != nil {
		fail(c, http.StatusInternalServerError, "删除评论失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (a *API) CommentLike(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var cm models.Comment
	if err := a.DB.First(&cm, id).Error; err != nil {
		fail(c, http.StatusNotFound, "评论不存在")
		return
	}
	viewer := currentUser(c)
	liked := false
	var count int
	err := a.DB.Transaction(func(tx *gorm.DB) error {
		// 先探存在性，再按"插入/删除其实发生没发生"决定计数：
		// 点赞本身幂等（唯一键 + OnConflict 忽略），重复请求不会把计数叠起来；
		// 计数用原子增减而不是 COUNT 回写——MySQL 默认 RR 隔离级别下，
		// 事务内新 COUNT 读的是快照，并发点赞会被写成同一个旧值。
		var existing models.CommentLike
		err := tx.Where("user_id = ? AND comment_id = ?", viewer.ID, cm.ID).First(&existing).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			res := tx.Clauses(clause.OnConflict{DoNothing: true}).
				Create(&models.CommentLike{UserID: viewer.ID, CommentID: cm.ID})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected > 0 {
				liked = true
				if err := tx.Model(&models.Comment{}).Where("id = ?", cm.ID).
					UpdateColumn("like_count", gorm.Expr("like_count + 1")).Error; err != nil {
					return err
				}
			}
		case err != nil:
			return err
		default:
			res := tx.Where("user_id = ? AND comment_id = ?", viewer.ID, cm.ID).Delete(&models.CommentLike{})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected > 0 {
				// 计数不能减成负数：脏数据（历史 COUNT 回写留下的偏差）也不能把界面弄成 -1。
				if err := tx.Model(&models.Comment{}).Where("id = ?", cm.ID).
					UpdateColumn("like_count", gorm.Expr("CASE WHEN like_count > 0 THEN like_count - 1 ELSE 0 END")).Error; err != nil {
					return err
				}
			}
		}
		var row models.Comment
		if err := tx.Select("id", "like_count").First(&row, cm.ID).Error; err != nil {
			return err
		}
		count = row.LikeCount
		return nil
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "操作失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{"liked": liked, "likeCount": count})
}

func ellipsisRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
