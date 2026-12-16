package handlers

import (
	"context"
	"log"
	"net/http"
	"strings"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AdminDocs 返回管理后台的内容列表。超管看全站，管理员只看自己的内容。
func (a *API) AdminDocs(c *gin.Context) {
	u := currentUser(c)
	page, size := pageParams(c)
	q := a.DB.Model(&models.Document{}).Where("kind IN ?", models.ContentKinds())
	if !isSuperAdmin(u) || c.Query("mine") == "1" {
		q = q.Where("author_id = ?", u.ID)
	}
	if keyword := trim(c.Query("q")); keyword != "" {
		q = q.Where("title LIKE ? ESCAPE '!'", likePattern(keyword))
	}
	if category := trim(c.Query("categoryID")); category != "" {
		q = q.Where("category_id = ?", category)
	}
	kind := c.Query("kind")
	if models.IsContentKind(kind) {
		q = q.Where("kind = ?", kind)
	}
	status := c.Query("status")
	if status == models.StatusDraft || status == models.StatusScheduled || status == models.StatusPublished {
		q = q.Where("status = ?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	var docs []models.Document
	// 列表读失败不能返回空列表：后台会显示"一条内容都没有"，
	// 管理员据此误判，实际是 DB 抖动。
	if err := q.Preload("Category").Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Order("updated_at DESC, id DESC").Offset((page - 1) * size).Limit(size).Find(&docs).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取失败")
		return
	}
	blankContent(docs)
	c.JSON(http.StatusOK, gin.H{"items": docs, "total": total, "page": page, "pageSize": size})
}

// AdminUpdateRole 修改指定用户的角色。
func (a *API) AdminUpdateRole(c *gin.Context) {
	me := currentUser(c)
	if !isSuperAdmin(me) {
		fail(c, http.StatusForbidden, "需要超级管理员权限")
		return
	}
	id, ok := paramID(c)
	if !ok {
		return
	}
	var target models.User
	if err := a.DB.First(&target, id).Error; err != nil {
		fail(c, http.StatusNotFound, "用户不存在")
		return
	}
	if target.ID == me.ID || target.Role == models.RoleSuperAdmin {
		bad(c, "不能修改超级管理员或自己的角色")
		return
	}
	var in struct {
		Role string `json:"role"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	if in.Role != models.RoleAdmin && in.Role != models.RoleUser {
		bad(c, "角色只能是 admin 或 user")
		return
	}
	if err := a.DB.Model(&target).UpdateColumn("role", in.Role).Error; err != nil {
		fail(c, http.StatusInternalServerError, "修改失败")
		return
	}
	target.Role = in.Role
	// 可见性索引按查看者缓存，且超管分支会放行全部私密文档：不失效的话，
	// 一个刚被降级的人还能用旧索引继续看全部私密内容，直到 TTL（30s）到期。
	// 这里连带 home.invalidate（见 invalidateVisibility），不需要再单独清。
	a.invalidateVisibility()
	a.logAction(c, "设置角色", "user", target.ID, target.Username+" → "+target.Role)
	c.JSON(http.StatusOK, gin.H{"ok": true, "user": toBrief(target)})
}

// AdminUsers 分页列出后台用户。
func (a *API) AdminUsers(c *gin.Context) {
	page, size := pageParams(c)
	q := trim(c.Query("q"))
	db := a.DB.Model(&models.User{})
	if q != "" {
		like := likePattern(q)
		// OR 组必须加括号，否则会和后续过滤条件按 SQL 优先级拆开。
		db = db.Where(`(username LIKE ? ESCAPE '!' OR nickname LIKE ? ESCAPE '!' OR email LIKE ? ESCAPE '!')`, like, like, like)
	}
	var total int64
	if err := db.Count(&total).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取用户列表失败")
		return
	}
	var users []models.User
	if err := db.Select("id", "username", "nickname", "email", "bio", "role", "created_at", "last_login_at").
		Order("id ASC").Offset((page - 1) * size).Limit(size).Find(&users).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取用户列表失败")
		return
	}
	// 一次聚合算出整页用户的内容数，避免每页几十个用户 ×3 次往返。
	type userDocCount struct {
		AuthorID uint
		Articles int64
		Docs     int64
	}
	type userCommentCount struct {
		UserID uint
		Total  int64
	}
	ids := make([]uint, 0, len(users))
	for _, u := range users {
		ids = append(ids, u.ID)
	}
	docCounts := map[uint]userDocCount{}
	commentCounts := map[uint]int64{}
	if len(ids) > 0 {
		var docRows []userDocCount
		if err := a.DB.Model(&models.Document{}).
			Select("author_id, SUM(CASE WHEN kind = ? THEN 1 ELSE 0 END) AS articles, SUM(CASE WHEN kind = ? THEN 1 ELSE 0 END) AS docs", models.KindArticle, models.KindDoc).
			Where("author_id IN ?", ids).Group("author_id").Scan(&docRows).Error; err != nil {
			fail(c, http.StatusInternalServerError, "读取用户列表失败")
			return
		}
		for _, row := range docRows {
			docCounts[row.AuthorID] = row
		}
		var commentRows []userCommentCount
		if err := a.DB.Model(&models.Comment{}).
			Select("user_id, COUNT(*) AS total").
			Where("user_id IN ?", ids).Group("user_id").Scan(&commentRows).Error; err != nil {
			fail(c, http.StatusInternalServerError, "读取用户列表失败")
			return
		}
		for _, row := range commentRows {
			commentCounts[row.UserID] = row.Total
		}
	}
	items := make([]gin.H, 0, len(users))
	for _, u := range users {
		articles := docCounts[u.ID].Articles
		docs := docCounts[u.ID].Docs
		comments := commentCounts[u.ID]
		items = append(items, gin.H{
			"id":          u.ID,
			"username":    u.Username,
			"nickname":    u.Nickname,
			"email":       u.Email,
			"role":        u.Role,
			"createdAt":   u.CreatedAt,
			"lastLoginAt": u.LastLoginAt,
			"articles":    articles,
			"docs":        docs,
			"comments":    comments,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "pageSize": size})
}

// AdminDeleteUser 删除指定用户及其关联数据。
func (a *API) AdminDeleteUser(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	me := currentUser(c)
	if id == me.ID {
		bad(c, "不能删除自己")
		return
	}
	var target models.User
	if err := a.DB.First(&target, id).Error; err != nil {
		fail(c, http.StatusNotFound, "用户不存在")
		return
	}
	if target.Role == models.RoleSuperAdmin {
		bad(c, "不能删除超级管理员")
		return
	}
	if err := a.purgeUser(c.Request.Context(), target.ID); err != nil {
		fail(c, http.StatusInternalServerError, "删除失败")
		return
	}
	// purgeUser 直接删文档树（未经 deleteDocuments），可见性索引必须在这里补一次失效，
	// 否则被删用户留下的私密节点会在缓存里继续存在到 TTL 结束。
	a.invalidateVisibility()
	a.logAction(c, "删除用户", "user", target.ID, target.Username)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// purgeUser 删除用户及其全部痕迹：文档树、评论、互动、关注、私信和通知。
func (a *API) purgeUser(ctx context.Context, userID uint) error {
	var images []models.Image
	var mediaAssets []models.MediaAsset
	err := a.DB.Transaction(func(tx *gorm.DB) error {
		deleteRows := func(model any, query string, args ...any) error {
			return tx.Where(query, args...).Delete(model).Error
		}
		// 该用户创建的文档（含子文档）
		var ownDocs []uint
		if err := tx.Model(&models.Document{}).Where("author_id = ?", userID).Pluck("id", &ownDocs).Error; err != nil {
			return err
		}
		// 直接用集合去重并记录已访问节点：作者自己的子文档会同时出现在 ownDocs 与 children 中。
		docSet := make(map[uint]bool, len(ownDocs))
		frontier := make([]uint, 0, len(ownDocs))
		for _, id := range ownDocs {
			if !docSet[id] {
				docSet[id] = true
				frontier = append(frontier, id)
			}
		}
		// 逐层向下直到没有子文档：原来硬编码 30 层上限会让更深的后代变成孤儿节点。
		for len(frontier) > 0 {
			var children []uint
			if err := tx.Model(&models.Document{}).Where("parent_id IN ?", frontier).Pluck("id", &children).Error; err != nil {
				return err
			}
			frontier = frontier[:0]
			for _, cid := range children {
				if !docSet[cid] {
					docSet[cid] = true
					frontier = append(frontier, cid)
				}
			}
		}
		docIDs := make([]uint, 0, len(docSet))
		for id := range docSet {
			docIDs = append(docIDs, id)
		}

		// 该用户创建的合集：解除文章归属后删除合集
		var seriesIDs []uint
		tx.Model(&models.Series{}).Where("author_id = ?", userID).Pluck("id", &seriesIDs)
		if len(seriesIDs) > 0 {
			tx.Model(&models.Document{}).Where("series_id IN ?", seriesIDs).UpdateColumns(map[string]any{
				"series_id":    nil,
				"series_order": 0,
			})
			tx.Where("id IN ?", seriesIDs).Delete(&models.Series{})
		}

		// 该用户发表的评论（删根评论时连同回复）
		var myComments []models.Comment
		tx.Where("user_id = ?", userID).Find(&myComments)
		commentSet := map[uint]bool{}
		affectedDocs := map[uint]bool{}
		for _, cm := range myComments {
			commentSet[cm.ID] = true
			affectedDocs[cm.DocID] = true
			if cm.ParentID == nil {
				var replyIDs []uint
				tx.Model(&models.Comment{}).Where("parent_id = ?", cm.ID).Pluck("id", &replyIDs)
				for _, rid := range replyIDs {
					commentSet[rid] = true
				}
			}
		}
		commentIDs := make([]uint, 0, len(commentSet))
		for id := range commentSet {
			commentIDs = append(commentIDs, id)
		}
		if len(commentIDs) > 0 {
			if err := deleteRows(&models.CommentLike{}, "comment_id IN ?", commentIDs); err != nil {
				return err
			}
			if err := deleteRows(&models.Comment{}, "id IN ?", commentIDs); err != nil {
				return err
			}
		}

		// 该用户的点赞与收藏会影响其他文档的计数
		var likedDocIDs, favDocIDs []uint
		if err := tx.Model(&models.Like{}).Where("user_id = ?", userID).Pluck("doc_id", &likedDocIDs).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.Favorite{}).Where("user_id = ?", userID).Pluck("doc_id", &favDocIDs).Error; err != nil {
			return err
		}
		for _, id := range likedDocIDs {
			affectedDocs[id] = true
		}
		for _, id := range favDocIDs {
			affectedDocs[id] = true
		}
		if err := deleteRows(&models.Like{}, "user_id = ?", userID); err != nil {
			return err
		}
		if err := deleteRows(&models.Favorite{}, "user_id = ?", userID); err != nil {
			return err
		}
		var likedCommentIDs []uint
		if err := tx.Model(&models.CommentLike{}).Where("user_id = ?", userID).Pluck("comment_id", &likedCommentIDs).Error; err != nil {
			return err
		}
		if err := deleteRows(&models.CommentLike{}, "user_id = ?", userID); err != nil {
			return err
		}

		// 文档树
		if err := deleteDocumentsTx(tx, docIDs); err != nil {
			return err
		}

		// 关注、私信、通知、收藏夹、浏览历史与偏好
		if err := deleteRows(&models.Follow{}, "follower_id = ? OR followee_id = ?", userID, userID); err != nil {
			return err
		}
		if err := deleteRows(&models.Message{}, "sender_id = ? OR receiver_id = ?", userID, userID); err != nil {
			return err
		}
		if err := deleteRows(&models.Notification{}, "user_id = ? OR actor_id = ?", userID, userID); err != nil {
			return err
		}
		if err := deleteRows(&models.DocAccessRequest{}, "requester_id = ? OR owner_id = ?", userID, userID); err != nil {
			return err
		}
		if len(docIDs) > 0 {
			if err := deleteRows(&models.DocAccessRequest{}, "doc_id IN ?", docIDs); err != nil {
				return err
			}
		}
		if err := deleteRows(&models.FavoriteFolder{}, "user_id = ?", userID); err != nil {
			return err
		}
		if err := deleteRows(&models.ViewHistory{}, "user_id = ?", userID); err != nil {
			return err
		}
		if err := deleteRows(&models.UserSetting{}, "user_id = ?", userID); err != nil {
			return err
		}
		if err := deleteRows(&models.AIProviderKey{}, "user_id = ?", userID); err != nil {
			return err
		}
		if err := deleteRows(&models.NoticeRead{}, "user_id = ?", userID); err != nil {
			return err
		}
		if err := deleteRows(&models.UserSession{}, "user_id = ?", userID); err != nil {
			return err
		}
		// AI 问答反馈里存着用户的原始提问与回答，属于"全部痕迹"的一部分。
		if err := deleteRows(&models.AIFeedback{}, "user_id = ?", userID); err != nil {
			return err
		}
		// 以下六类内容此前完全没清，用户删掉后公开页会长出"没有作者的留言"、
		// 对象存储里继续留着没人认领的媒体。个人站语义下这些内容随用户一起删。
		if err := deleteRows(&models.Collection{}, "owner_id = ?", userID); err != nil {
			return err
		}
		if err := deleteRows(&models.Shout{}, "user_id = ?", userID); err != nil {
			return err
		}
		// 用户提交的勘误：针对别人文档的勘误记录本身已无意义，一并删除；
		// 针对自己文档的勘误会随着文档删除清掉，这里不重复。
		if err := deleteRows(&models.Erratum{}, "user_id = ?", userID); err != nil {
			return err
		}
		if err := deleteRows(&models.Question{}, "user_id = ?", userID); err != nil {
			return err
		}
		// 媒体资产：先取出对象存储路径，事务提交后按路径清理二进制，避免"记录删了、文件还在"。
		if err := tx.Where("author_id = ?", userID).Find(&mediaAssets).Error; err != nil {
			return err
		}
		if err := deleteRows(&models.MediaAsset{}, "author_id = ?", userID); err != nil {
			return err
		}
		var email string
		if err := tx.Model(&models.User{}).Where("id = ?", userID).Pluck("email", &email).Error; err != nil {
			return err
		}
		if email != "" {
			if err := deleteRows(&models.EmailCode{}, "email = ?", strings.ToLower(email)); err != nil {
				return err
			}
		}

		// 批量按外键分组计数，避免受影响文档/评论逐条 COUNT 的 N+1 查询。
		countBy := func(model any, column string, ids []uint) (map[uint]int64, error) {
			counts := make(map[uint]int64, len(ids))
			if len(ids) == 0 {
				return counts, nil
			}
			var rows []struct {
				GroupKey uint
				Total    int64
			}
			if err := tx.Model(model).
				Select(column+" AS group_key, COUNT(*) AS total").
				Where(column+" IN ?", ids).Group(column).Scan(&rows).Error; err != nil {
				return nil, err
			}
			for _, row := range rows {
				counts[row.GroupKey] = row.Total
			}
			return counts, nil
		}
		existingIDs := func(model any, ids []uint) ([]uint, error) {
			if len(ids) == 0 {
				return nil, nil
			}
			var out []uint
			err := tx.Model(model).Where("id IN ?", ids).Pluck("id", &out).Error
			return out, err
		}

		// 重新计算受影响文档的计数
		docCandidates := make([]uint, 0, len(affectedDocs))
		for docID := range affectedDocs {
			docCandidates = append(docCandidates, docID)
		}
		liveDocs, err := existingIDs(&models.Document{}, docCandidates)
		if err != nil {
			return err
		}
		likesByDoc, err := countBy(&models.Like{}, "doc_id", liveDocs)
		if err != nil {
			return err
		}
		favsByDoc, err := countBy(&models.Favorite{}, "doc_id", liveDocs)
		if err != nil {
			return err
		}
		commentsByDoc, err := countBy(&models.Comment{}, "doc_id", liveDocs)
		if err != nil {
			return err
		}
		for _, docID := range liveDocs {
			if err := tx.Model(&models.Document{}).Where("id = ?", docID).Updates(map[string]any{
				"like_count":     likesByDoc[docID],
				"favorite_count": favsByDoc[docID],
				"comment_count":  commentsByDoc[docID],
			}).Error; err != nil {
				return err
			}
		}

		// 被该用户点过赞、但仍存在的评论，需要重算点赞数
		liveComments, err := existingIDs(&models.Comment{}, likedCommentIDs)
		if err != nil {
			return err
		}
		likesByComment, err := countBy(&models.CommentLike{}, "comment_id", liveComments)
		if err != nil {
			return err
		}
		for _, commentID := range liveComments {
			if err := tx.Model(&models.Comment{}).Where("id = ?", commentID).UpdateColumn("like_count", likesByComment[commentID]).Error; err != nil {
				return err
			}
		}

		if err := tx.Model(&models.Image{}).Where("user_id = ?", userID).Find(&images).Error; err != nil {
			return err
		}
		if err := deleteRows(&models.Image{}, "user_id = ?", userID); err != nil {
			return err
		}

		return tx.Delete(&models.User{}, userID).Error
	})
	if err != nil {
		return err
	}
	for _, img := range images {
		a.removeImageIfUnused(ctx, img.Provider, img.Path)
	}
	for _, asset := range mediaAssets {
		// 媒体二进制与 Image 分表，removeImageIfUnused 只查 images 表，
		// 这里要用同一判断口径单独清：没有其它媒体记录再引用同一对象时才删。
		var count int64
		a.DB.Model(&models.MediaAsset{}).Where("provider = ? AND path = ?", asset.Provider, asset.Path).Count(&count)
		if count > 0 || asset.Path == "" {
			continue
		}
		if err := a.Storage.For(asset.Provider).Delete(ctx, asset.Path); err != nil {
			log.Printf("删除媒体对象失败 (%s %s): %v", asset.Provider, asset.Path, err)
		}
	}
	return nil
}
