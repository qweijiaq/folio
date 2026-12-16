package handlers

import (
	"errors"
	"net/http"
	"sort"
	"strings"

	"folio/server/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RelatedDocs 根据共同标签、同一分类或文档的父子/兄弟关系推荐内容。
func (a *API) RelatedDocs(c *gin.Context) {
	id, ok := paramID(c)
	if !ok {
		return
	}
	var current models.Document
	err := a.DB.First(&current, id).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		fail(c, http.StatusInternalServerError, "读取文档失败")
		return
	}
	if err != nil || current.Kind != models.KindDoc || current.Status != models.StatusPublished {
		fail(c, http.StatusNotFound, "内容不存在")
		return
	}
	viewer := currentUser(c)
	if !a.canViewDocument(viewer, &current) {
		fail(c, http.StatusNotFound, "内容不存在")
		return
	}

	// 候选池按「与当前内容有关」来取，而不是「全站最新 N 条」：
	// 旧实现只取最新 80 篇，站里一旦有过 80 篇，老文章的相关推荐就恒为空——
	// 相关性完全由「它有多新」决定，跟标签、分类、文档树没有关系。
	// 这里把关系直接下推到 SQL（标签 / 分类 / 父级 / 子级），再在 Go 端精确打分排序。
	// 标签用 LIKE 粗筛，可能带进少量误命中；它们在下方的打分里得 0 分被丢掉。
	var conds []string
	var args []any
	for _, tag := range current.Tags {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			continue
		}
		conds = append(conds, "tags LIKE ?")
		args = append(args, "%"+tag+"%")
	}
	if current.CategoryID != nil {
		conds = append(conds, "category_id = ?")
		args = append(args, *current.CategoryID)
	}
	if current.ParentID != nil {
		// 兄弟（同父）与父级本身。
		conds = append(conds, "parent_id = ?", "id = ?")
		args = append(args, *current.ParentID, *current.ParentID)
	}
	// 子文档（永远成立的一条：任何内容都可能有自己的子文档）。
	conds = append(conds, "parent_id = ?")
	args = append(args, current.ID)

	base := a.DB.Preload("Category").Preload("Author", func(db *gorm.DB) *gorm.DB {
		return db.Select("id", "username", "nickname", "bio", "role", "created_at")
	}).Where("kind = ? AND status = ? AND id <> ?", current.Kind, models.StatusPublished, current.ID)
	if current.Kind == models.KindDoc {
		if hidden := a.hiddenDocIDs(viewer); len(hidden) > 0 {
			base = base.Where("id NOT IN ?", hidden)
		}
	}

	var candidates []models.Document
	// 查询失败不能伪装成“没有相关推荐”。
	if err := base.Where("("+strings.Join(conds, " OR ")+")", args...).
		Order("COALESCE(published_at, created_at) DESC, id DESC").Limit(200).Find(&candidates).Error; err != nil {
		fail(c, http.StatusInternalServerError, "读取相关内容失败")
		return
	}

	currentTags := map[string]bool{}
	for _, tag := range current.Tags {
		currentTags[tag] = true
	}

	type scored struct {
		doc   models.Document
		score int
	}
	ranked := make([]scored, 0, len(candidates))
	for _, candidate := range candidates {
		score := 0
		for _, tag := range candidate.Tags {
			if currentTags[tag] {
				score += 2
			}
		}
		if current.CategoryID != nil && candidate.CategoryID != nil && *current.CategoryID == *candidate.CategoryID {
			score++
		}
		if current.ParentID != nil && candidate.ParentID != nil && *current.ParentID == *candidate.ParentID {
			score++
		}
		if current.ParentID != nil && *current.ParentID == candidate.ID {
			score += 2
		}
		if candidate.ParentID != nil && *candidate.ParentID == current.ID {
			score += 2
		}
		if score > 0 {
			candidate.Content = ""
			ranked = append(ranked, scored{doc: candidate, score: score})
		}
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score == ranked[j].score {
			return ranked[i].doc.ViewCount > ranked[j].doc.ViewCount
		}
		return ranked[i].score > ranked[j].score
	})
	items := make([]models.Document, 0, 4)
	for i := 0; i < len(ranked) && i < 4; i++ {
		items = append(items, ranked[i].doc)
	}
	// 没有真正相关的内容就返回空：拿无关的最新几篇补位，等于把「相关」标签
	// 贴在不相关的内容上，比空着更误导。
	c.JSON(http.StatusOK, gin.H{"items": items})
}
