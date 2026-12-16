package handlers

import (
	"folio/server/models"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// DocCreate 创建文档并处理定时发布与订阅通知。
func (a *API) DocCreate(c *gin.Context) {
	var in docInput
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	if in.Kind == "" {
		in.Kind = models.KindArticle
	}
	if in.Kind != models.KindArticle && in.Kind != models.KindDoc {
		bad(c, "只能新建文章或文档")
		return
	}
	u := currentUser(c)
	// 幂等续传：批量发布重试会带同一 dedupe 键，命中则返回已建文档（200 + deduped）；
	// 命中载荷改了标题/正文时先用本次内容覆盖旧文档再返回，避免编辑被静默丢弃。
	// 尽力幂等，见 sanitizeDedupeKey 与 Document.DedupeKey 注释。
	dedupe := sanitizeDedupeKey(in.Dedupe)
	if dedupe != "" {
		var existing models.Document
		if err := a.DB.Where("author_id = ? AND dedupe_key = ?", u.ID, dedupe).First(&existing).Error; err == nil {
			if !models.IsContentKind(existing.Kind) {
				fail(c, http.StatusConflict, "该发布标识已用于归档内容")
				return
			}
			changed, err := a.mergeDedupePayload(&existing, in)
			if err != nil {
				fail(c, http.StatusInternalServerError, "保存失败")
				return
			}
			a.DB.Preload("Author", func(db *gorm.DB) *gorm.DB {
				return db.Select("id", "username", "nickname", "bio", "role", "created_at")
			}).First(&existing, existing.ID)
			if changed {
				a.rebuildDocReferences(&existing)
				a.logAction(c, "更新内容", existing.Kind, existing.ID, existing.Title+"（续传覆盖）")
			}
			c.JSON(http.StatusOK, gin.H{"doc": existing, "deduped": true})
			return
		}
	}
	if in.Status != models.StatusDraft && in.Status != models.StatusScheduled && in.Status != models.StatusPublished {
		in.Status = models.StatusDraft
	}
	if in.Status != models.StatusScheduled {
		in.PublishAt = nil
	}
	in.Title = trim(in.Title)
	if runeLen(in.Title) < 1 || runeLen(in.Title) > 120 {
		bad(c, "标题长度需在 1-120 个字符之间")
		return
	}
	if (in.Status == models.StatusPublished || in.Status == models.StatusScheduled) && trim(in.Content) == "" {
		bad(c, "发布前请先填写正文")
		return
	}
	if err := validateSchedule(in.Status, in.PublishAt, nil); err != nil {
		bad(c, err.Error())
		return
	}
	if err := a.checkParent(in.Kind, in.ParentID, 0, u.ID, isSuperAdmin(u)); err != nil {
		bad(c, err.Error())
		return
	}
	categoryID, err := a.resolveCategory(in.Kind, in.CategoryID)
	if err != nil {
		bad(c, err.Error())
		return
	}
	seriesID, err := a.resolveSeries(in.Kind, in.SeriesID, u)
	if err != nil {
		bad(c, err.Error())
		return
	}
	abstract := trim(in.Abstract)
	if abstract == "" {
		abstract = plainText(in.Content, plainTextLimit)
	}
	// 摘要列是 varchar(500)：超长在 MySQL 严格模式下会直接写入失败，这里按字符截断。
	if runeLen(abstract) > 500 {
		abstract = string([]rune(abstract)[:500])
	}
	var attachments []models.Attachment
	if in.Attachments != nil {
		attachments, err = normalizeAttachments(*in.Attachments)
		if err != nil {
			bad(c, err.Error())
			return
		}
	}
	openComment := true
	if in.OpenComment != nil {
		openComment = *in.OpenComment
	}
	doc := models.Document{
		Kind:         in.Kind,
		Title:        in.Title,
		Abstract:     abstract,
		Content:      in.Content,
		Attachments:  attachments,
		AuthorID:     u.ID,
		ParentID:     in.ParentID,
		CategoryID:   categoryID,
		SeriesID:     seriesID,
		SeriesOrder:  maxInt(0, in.SeriesOrder),
		Tags:         normalizeTags(in.Tags),
		Status:       in.Status,
		PublishAt:    in.PublishAt,
		Private:      in.Kind == models.KindDoc && in.Private != nil && *in.Private,
		SearchHidden: in.Kind == models.KindDoc && in.SearchHidden != nil && *in.SearchHidden,
		OpenComment:  openComment,
		DedupeKey:    dedupe,
		Sort:         in.Sort,
	}
	if doc.Kind == models.KindArticle && in.Pinned != nil && *in.Pinned {
		doc.Pinned = true
	}
	if in.Status == models.StatusPublished {
		now := time.Now()
		doc.PublishedAt = &now
	}
	if err := a.DB.Create(&doc).Error; err != nil {
		fail(c, http.StatusInternalServerError, "保存失败")
		return
	}
	if !openComment {
		// 带默认值的布尔字段用零值创建时会被数据库默认值覆盖，这里显式落一次关闭状态。
		a.DB.Model(&doc).UpdateColumn("open_comment", false)
		doc.OpenComment = false
	}
	a.DB.Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).First(&doc, doc.ID)
	a.rebuildDocReferences(&doc)
	a.invalidateVisibility()
	a.logAction(c, "创建内容", doc.Kind, doc.ID, doc.Title+"（"+doc.Status+"）")
	c.JSON(http.StatusCreated, gin.H{"doc": doc})
}

// DocUpdate 更新文档、保存修订并处理发布状态变化。
func (a *API) DocUpdate(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var doc models.Document
	if err := a.DB.Where("kind IN ?", models.ContentKinds()).First(&doc, id).Error; err != nil {
		fail(c, http.StatusNotFound, "内容不存在")
		return
	}
	u := currentUser(c)
	if !canEdit(u, &doc) {
		fail(c, http.StatusForbidden, "没有编辑权限")
		return
	}
	var in docInput
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	if in.Kind != "" && in.Kind != doc.Kind {
		bad(c, "不能修改内容类型")
		return
	}
	in.Title = trim(in.Title)
	if runeLen(in.Title) < 1 || runeLen(in.Title) > 120 {
		bad(c, "标题长度需在 1-120 个字符之间")
		return
	}
	// 版本冲突：客户端带回自己看到的 updatedAt，与库里不一致说明期间有人改过。
	// 只在“已发布内容的实际更新”上拦；草稿缓冲（draftOnly）允许多人接力，不拦。
	if !in.DraftOnly && in.ExpectedUpdatedAt != "" {
		// RFC3339Nano：JSON 里的时间带小数秒，用 time.RFC3339 解析会静默失败（布局不含小数），
		// 冲突检测就形同虚设。
		if expected, err := time.Parse(time.RFC3339Nano, in.ExpectedUpdatedAt); err == nil {
			// 容差 2ms：数据库往返可能让同一版本的时间戳舍入略有出入，
			// 但真正的"别人改过"至少差一个写入周期，远大于此。
			if doc.UpdatedAt.Sub(expected).Abs() > 2*time.Millisecond {
				c.JSON(http.StatusConflict, gin.H{
					"error":     "这篇内容在你编辑期间已被更新，请刷新后再改，避免覆盖别人的修改",
					"conflict":  true,
					"updatedAt": doc.UpdatedAt.Format(time.RFC3339),
				})
				return
			}
		}
	}
	if in.Status != models.StatusDraft && in.Status != models.StatusScheduled && in.Status != models.StatusPublished {
		in.Status = doc.Status
	}
	if in.Status == models.StatusScheduled && in.PublishAt == nil {
		in.PublishAt = doc.PublishAt
	}
	if in.Status != models.StatusScheduled {
		in.PublishAt = nil
	}
	if (in.Status == models.StatusPublished || in.Status == models.StatusScheduled) && trim(in.Content) == "" {
		bad(c, "发布前请先填写正文")
		return
	}
	if err := validateSchedule(in.Status, in.PublishAt, doc.PublishAt); err != nil {
		bad(c, err.Error())
		return
	}
	if err := a.checkParent(doc.Kind, in.ParentID, doc.ID, doc.AuthorID, isSuperAdmin(u)); err != nil {
		bad(c, err.Error())
		return
	}
	categoryID, err := a.resolveCategory(doc.Kind, in.CategoryID)
	if err != nil {
		bad(c, err.Error())
		return
	}
	seriesID, err := a.resolveSeries(doc.Kind, in.SeriesID, u)
	if err != nil {
		bad(c, err.Error())
		return
	}
	abstract := trim(in.Abstract)
	if abstract == "" {
		abstract = plainText(in.Content, plainTextLimit)
	}
	// 摘要列是 varchar(500)：超长在 MySQL 严格模式下会直接写入失败，这里按字符截断。
	if runeLen(abstract) > 500 {
		abstract = string([]rune(abstract)[:500])
	}
	var attachments []models.Attachment
	if in.Attachments != nil {
		attachments, err = normalizeAttachments(*in.Attachments)
		if err != nil {
			bad(c, err.Error())
			return
		}
	}
	// 已发布内容的「只写缓冲」：不改线上正文，只把这次的标题/摘要/正文/标签存进
	// Draft* 字段，线上内容读者看到的仍然是原样。零风险地保存改稿。
	if in.DraftOnly {
		now := time.Now()
		if err := a.DB.Model(&models.Document{}).Where("id = ?", doc.ID).Updates(map[string]any{
			"draft_title":      in.Title,
			"draft_abstract":   abstract,
			"draft_content":    in.Content,
			"draft_tags":       normalizeTags(in.Tags),
			"draft_updated_at": &now,
			"draft_updated_by": u.ID,
		}).Error; err != nil {
			fail(c, http.StatusInternalServerError, "保存草稿失败")
			return
		}
		a.DB.First(&doc, doc.ID)
		c.JSON(http.StatusOK, gin.H{"doc": doc, "draftSaved": true})
		return
	}

	changed := a.documentChanged(&doc, in, abstract, categoryID)
	if !changed && in.Attachments != nil && !sameAttachments(doc.Attachments, attachments) {
		changed = true
	}
	if changed {
		if err := a.saveRevision(&doc, u); err != nil {
			fail(c, http.StatusInternalServerError, "保存历史版本失败")
			return
		}
	}
	doc.Title = in.Title
	doc.Abstract = abstract
	doc.Content = in.Content
	doc.Tags = normalizeTags(in.Tags)
	doc.Status = in.Status
	doc.PublishAt = in.PublishAt
	doc.ParentID = in.ParentID
	doc.CategoryID = categoryID
	doc.SeriesID = seriesID
	doc.SeriesOrder = maxInt(0, in.SeriesOrder)
	doc.Sort = in.Sort
	reprivatize := false
	fields := []string{"title", "abstract", "content", "tags", "status", "publish_at", "parent_id", "category_id", "series_id", "series_order", "sort"}
	// 正式保存即视作把缓冲落地：清掉 Draft*，避免旧的未发布稿残留在详情接口里。
	doc.DraftTitle = ""
	doc.DraftAbstract = ""
	doc.DraftContent = ""
	doc.DraftTags = nil
	doc.DraftUpdatedAt = nil
	doc.DraftUpdatedBy = 0
	fields = append(fields, "draft_title", "draft_abstract", "draft_content", "draft_tags", "draft_updated_at", "draft_updated_by")
	if in.Attachments != nil {
		doc.Attachments = attachments
		fields = append(fields, "attachments")
	}
	if doc.Kind == models.KindDoc && in.Private != nil {
		// 需在赋值前留存旧值：只有本次由公开转私密才回收授权。
		reprivatize = !doc.Private && *in.Private
		doc.Private = *in.Private
		fields = append(fields, "private")
	}
	if doc.Kind == models.KindDoc && in.SearchHidden != nil {
		doc.SearchHidden = *in.SearchHidden
		fields = append(fields, "search_hidden")
	}
	if in.OpenComment != nil {
		doc.OpenComment = *in.OpenComment
		fields = append(fields, "open_comment")
	}
	if doc.Kind == models.KindArticle && in.Pinned != nil {
		doc.Pinned = *in.Pinned
		fields = append(fields, "pinned")
	}
	if in.Status == models.StatusPublished && doc.PublishedAt == nil {
		now := time.Now()
		doc.PublishedAt = &now
		fields = append(fields, "published_at")
	}
	// 重新私密与撤销授权必须同事务提交，避免出现"已私密但仍持有 approved 行"的窗口。
	var revokedRequests []models.DocAccessRequest
	if err := a.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&doc).Select(fields).Updates(doc).Error; err != nil {
			return err
		}
		if !reprivatize {
			return nil
		}
		if err := tx.Where("doc_id = ? AND status = ?", doc.ID, models.AccessApproved).
			Find(&revokedRequests).Error; err != nil {
			return err
		}
		if len(revokedRequests) == 0 {
			return nil
		}
		requestIDs := make([]uint, 0, len(revokedRequests))
		for _, r := range revokedRequests {
			requestIDs = append(requestIDs, r.ID)
		}
		now := time.Now()
		return tx.Model(&models.DocAccessRequest{}).Where("id IN ?", requestIDs).
			Updates(map[string]any{"status": models.AccessCancelled, "handled_at": now}).Error
	}); err != nil {
		fail(c, http.StatusInternalServerError, "保存失败")
		return
	}
	for _, r := range revokedRequests {
		a.notify(c, r.RequesterID, u.ID, models.NotifyAccessResult, &doc, "文档已重新设为私密，原授权已失效")
	}
	a.DB.Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).First(&doc, doc.ID)
	a.rebuildDocReferences(&doc)
	a.invalidateVisibility()
	a.logAction(c, "更新内容", doc.Kind, doc.ID, doc.Title+"（"+doc.Status+"）")
	c.JSON(http.StatusOK, gin.H{"doc": doc})
}
