package handlers

import (
	"errors"
	"io"
	"net/http"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// notify 创建站内通知并按需发送提醒邮件。
func (a *API) notify(c *gin.Context, userID, actorID uint, typ string, doc *models.Document, content string) {
	a.notifyWithComment(c, userID, actorID, typ, doc, content, 0)
}

// notifyWithComment 是 notify 的主体；commentID 非 0 时写入通知的评论关联，
// 供删除评论时按 comment_id 连带清理通知。
func (a *API) notifyWithComment(c *gin.Context, userID, actorID uint, typ string, doc *models.Document, content string, commentID uint) {
	if userID == 0 || userID == actorID {
		return
	}
	setting := a.userSetting(userID)
	if typ == models.NotifyLike && !setting.OpenDiggMessage {
		return
	}
	if typ == models.NotifyComment && !setting.OpenCommentMessage {
		return
	}
	n := models.Notification{
		UserID:  userID,
		ActorID: actorID,
		Type:    typ,
		Content: content,
	}
	if doc != nil {
		id := doc.ID
		n.DocID = &id
		n.DocKind = doc.Kind
		n.DocTitle = doc.Title
	}
	if commentID != 0 {
		id := commentID
		n.CommentID = &id
	}
	if err := a.DB.Create(&n).Error; err != nil {
		return
	}
	// 通知落库成功后即时推给接收者的在线连接；载荷与 /notifications 列表单项
	// 字段对齐（actor 用 toBrief），前端拿到即可直接渲染，不用再做映射。
	var actor models.User
	a.DB.Select("id", "username", "nickname", "bio", "role", "created_at").First(&actor, actorID)
	a.Hub.send([]uint{userID}, gin.H{
		"type": "notification",
		"payload": gin.H{
			"id":        n.ID,
			"userID":    n.UserID,
			"actorID":   n.ActorID,
			"actor":     toBrief(actor),
			"type":      n.Type,
			"docID":     n.DocID,
			"commentID": n.CommentID,
			"docKind":   n.DocKind,
			"docTitle":  n.DocTitle,
			"content":   n.Content,
			"read":      n.Read,
			"createdAt": n.CreatedAt,
		},
	})
}

// visibleDoc 加载当前用户可见的文档。
func (a *API) visibleDoc(c *gin.Context, id uint) (*models.Document, bool) {
	var doc models.Document
	if err := a.DB.First(&doc, id).Error; err != nil {
		fail(c, http.StatusNotFound, "内容不存在")
		return nil, false
	}
	viewer := currentUser(c)
	if doc.Status != models.StatusPublished && !canEdit(viewer, &doc) {
		fail(c, http.StatusNotFound, "内容不存在")
		return nil, false
	}
	if !a.canViewDocument(viewer, &doc) {
		fail(c, http.StatusNotFound, "内容不存在")
		return nil, false
	}
	return &doc, true
}

// DocLike 切换文档点赞状态并更新计数。
func (a *API) DocLike(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	doc, ok := a.visibleDoc(c, id)
	if !ok {
		return
	}
	viewer := currentUser(c)
	liked := false
	var count int
	err := a.DB.Transaction(func(tx *gorm.DB) error {
		// 点赞用“存在即忽略”的幂等写入，取消点赞用 RowsAffected 判断是否真的删掉，
		// 这样双击/重放不会再撞唯一键把整个事务打回 500。
		// 计数用原子增减而不是 COUNT 回写：MySQL 默认 RR 隔离级别下，
		// 事务内新 COUNT 读的是快照，并发点赞会被写成同一个旧值。
		var existing models.Like
		err := tx.Where("user_id = ? AND doc_id = ?", viewer.ID, doc.ID).First(&existing).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			res := tx.Clauses(clause.OnConflict{DoNothing: true}).
				Create(&models.Like{UserID: viewer.ID, DocID: doc.ID})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected > 0 {
				liked = true
				if err := tx.Model(&models.Document{}).Where("id = ?", doc.ID).
					UpdateColumn("like_count", gorm.Expr("like_count + 1")).Error; err != nil {
					return err
				}
			}
		case err != nil:
			return err
		default:
			res := tx.Where("user_id = ? AND doc_id = ?", viewer.ID, doc.ID).Delete(&models.Like{})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected > 0 {
				// 历史 COUNT 回写留下的偏差不能让计数减成负数。
				if err := tx.Model(&models.Document{}).Where("id = ?", doc.ID).
					UpdateColumn("like_count", gorm.Expr("CASE WHEN like_count > 0 THEN like_count - 1 ELSE 0 END")).Error; err != nil {
					return err
				}
			}
		}
		var row models.Document
		if err := tx.Select("id", "like_count").First(&row, doc.ID).Error; err != nil {
			return err
		}
		count = row.LikeCount
		return nil
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "操作失败")
		return
	}
	if liked {
		content := ""
		a.notify(c, doc.AuthorID, viewer.ID, models.NotifyLike, doc, content)
	} else {
		a.DB.Where("user_id = ? AND actor_id = ? AND type = ? AND doc_id = ?", doc.AuthorID, viewer.ID, models.NotifyLike, doc.ID).Delete(&models.Notification{})
	}
	c.JSON(http.StatusOK, gin.H{"liked": liked, "likeCount": count})
}

// DocFavorite 切换文档收藏状态。
func (a *API) DocFavorite(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	doc, ok := a.visibleDoc(c, id)
	if !ok {
		return
	}
	viewer := currentUser(c)
	// 旧版移动收藏的请求不能误触发取消收藏。
	var in map[string]any
	if err := c.ShouldBindJSON(&in); err != nil && !errors.Is(err, io.EOF) {
		bad(c, "请求参数格式错误")
		return
	}
	desired, explicit := in["favorited"].(bool)
	if len(in) != 0 && (!explicit || len(in) != 1) {
		bad(c, "请求参数格式错误")
		return
	}
	favorited := false
	err := a.DB.Transaction(func(tx *gorm.DB) error {
		var existing models.Favorite
		err := tx.Where("user_id = ? AND doc_id = ?", viewer.ID, doc.ID).First(&existing).Error
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			if explicit && !desired {
				return nil
			}
			favorited = true
			res := tx.Clauses(clause.OnConflict{DoNothing: true}).
				Create(&models.Favorite{UserID: viewer.ID, DocID: doc.ID})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected > 0 {
				if err := tx.Model(&models.Document{}).Where("id = ?", doc.ID).
					UpdateColumn("favorite_count", gorm.Expr("favorite_count + 1")).Error; err != nil {
					return err
				}
			}
		case err != nil:
			return err
		default:
			if explicit && desired {
				favorited = true
				return nil
			}
			res := tx.Where("user_id = ? AND doc_id = ?", viewer.ID, doc.ID).Delete(&models.Favorite{})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected > 0 {
				if err := tx.Model(&models.Document{}).Where("id = ?", doc.ID).
					UpdateColumn("favorite_count", gorm.Expr("CASE WHEN favorite_count > 0 THEN favorite_count - 1 ELSE 0 END")).Error; err != nil {
					return err
				}
			}
		}

		return nil
	})
	if err != nil {
		fail(c, http.StatusInternalServerError, "操作失败")
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"favorited": favorited,
	})
}
