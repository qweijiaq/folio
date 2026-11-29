package handlers

import (
	"log"

	"folio/server/models"
)

type docVisibilityNode struct {
	ID       uint
	ParentID *uint
	Private  bool
	AuthorID uint
}

type docVisibilityIndex struct {
	nodes     map[uint]docVisibilityNode
	effective map[uint]bool
	visible   map[uint]bool
	guardian  map[uint]uint
	// failed 表示索引没有建起来（查询失败），此时不能把空索引当成“全部可见”。
	failed bool
}

// docVisibility 计算当前查看者能看到的文档集合。
// 私密标记会向下继承；子文档私密不会反向影响父文档。
// 审批通过后，申请者可以查看该私密范围及其所有子文档。
func (a *API) docVisibility(viewer *models.User) docVisibilityIndex {
	var nodes []docVisibilityNode
	index := docVisibilityIndex{
		nodes:     make(map[uint]docVisibilityNode, len(nodes)),
		effective: make(map[uint]bool, len(nodes)),
		visible:   make(map[uint]bool, len(nodes)),
		guardian:  make(map[uint]uint, len(nodes)),
	}
	if err := a.DB.Model(&models.Document{}).
		Select("id, parent_id, private, author_id").
		Where("kind = ?", models.KindDoc).
		Find(&nodes).Error; err != nil {
		// 查询失败时返回 failed 索引，下游按 fail-closed 处理，避免私密文档被放出来。
		log.Printf("构建文档可见性索引失败: %v", err)
		index.failed = true
		return index
	}
	for _, node := range nodes {
		index.nodes[node.ID] = node
	}

	var guardianOf func(uint, map[uint]bool) uint
	guardianOf = func(id uint, seen map[uint]bool) uint {
		if value, ok := index.guardian[id]; ok {
			return value
		}
		node, ok := index.nodes[id]
		if !ok || seen[id] {
			return 0
		}
		seen[id] = true
		guardian := uint(0)
		if node.ParentID != nil {
			guardian = guardianOf(*node.ParentID, seen)
		}
		if guardian == 0 && node.Private {
			guardian = id
		}
		index.guardian[id] = guardian
		return guardian
	}
	for id := range index.nodes {
		guardian := guardianOf(id, map[uint]bool{})
		index.effective[id] = guardian != 0
	}

	approvedGuardians := map[uint]bool{}
	if viewer != nil {
		var ids []uint
		// 查询失败会让已获批的读者被判为无权访问，必须记下来而不是静默变空。
		if err := a.DB.Model(&models.DocAccessRequest{}).
			Where("requester_id = ? AND status = ?", viewer.ID, models.AccessApproved).
			Pluck("doc_id", &ids).Error; err != nil {
			log.Printf("读取已批准的阅读申请失败 viewer=%d: %v", viewer.ID, err)
			index.failed = true
			return index
		}
		for _, id := range ids {
			approvedGuardians[id] = true
		}
	}

	superAdmin := isSuperAdmin(viewer)
	var allowed func(uint) bool
	allowed = func(id uint) bool {
		if superAdmin {
			return true
		}
		if viewer == nil {
			return false
		}
		cur := id
		seen := map[uint]bool{}
		for {
			node, ok := index.nodes[cur]
			if !ok || seen[cur] {
				// 父链异常（节点缺失或成环）时校验无法完成，按不可见处理。
				return false
			}
			seen[cur] = true
			if node.Private && node.AuthorID != viewer.ID {
				return false
			}
			if node.ParentID == nil {
				break
			}
			cur = *node.ParentID
		}
		return true
	}
	for id := range index.nodes {
		index.visible[id] = !index.effective[id] ||
			allowed(id) ||
			approvedGuardians[index.guardian[id]]
	}
	return index
}

func (a *API) hiddenDocIDs(viewer *models.User) []uint {
	index := a.docVisibility(viewer)
	ids := make([]uint, 0, len(index.nodes))
	if index.failed {
		// 索引失败时无法判断哪些文档可见，宁多隐藏：把全部文档都当作隐藏。
		// 若这次补充查询也失败，调用方仍然可以从 canViewDocument 的 fail-closed 得到保护。
		var all []uint
		if err := a.DB.Model(&models.Document{}).Where("kind = ?", models.KindDoc).Pluck("id", &all).Error; err != nil {
			log.Printf("读取待隐藏文档列表失败: %v", err)
			return ids
		}
		return all
	}
	for id := range index.nodes {
		if !index.visible[id] {
			ids = append(ids, id)
		}
	}
	return ids
}

func (a *API) canViewDocument(viewer *models.User, doc *models.Document) bool {
	if doc == nil || doc.Kind != models.KindDoc {
		return true
	}
	index := a.docVisibility(viewer)
	if index.failed {
		// 索引不可用时一律拒绝，避免私密文档在异常路径下被放出来。
		return false
	}
	if visible, ok := index.visible[doc.ID]; ok {
		return visible
	}
	// 索引里没有这条文档：无法确认可见性，按不可见处理。
	return false
}

func (a *API) docIsPrivate(docID uint) bool {
	index := a.docVisibility(nil)
	return index.effective[docID]
}

func (a *API) docGuardian(docID uint) uint {
	index := a.docVisibility(nil)
	return index.guardian[docID]
}
