package handlers

import (
	"log"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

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

// 可见性索引要扫全部 kind=doc 的行并做两轮递归，而它出现在首页、搜索、相邻内容、
// 反链等一串公开端点里（同一个请求常常算两三次）。这里按查看者缓存：
//   - 任何文档写入都会推进 generation，旧缓存立刻作废；
//   - TTL 只作为漏掉失效调用时的兜底，保持很短，避免隐私状态长时间陈旧。
const (
	visibilityCacheTTL      = 2 * time.Second
	visibilityCacheMaxItems = 256
)

var (
	visibilityGen      atomic.Int64
	visibilityCacheMu  sync.Mutex
	visibilityCacheMap = make(map[string]visibilityCacheEntry)
)

type visibilityCacheEntry struct {
	gen   int64
	built time.Time
	index docVisibilityIndex
}

// invalidateVisibility 在文档结构/私密状态变化后调用，让所有查看者的缓存失效。
// 首页匿名缓存（homeCache）同样会带着旧的标题/摘要/链接，必须一起丢弃：
// 否则文档转私密、删除或改草稿后，首页还有最多 10 秒把已失效内容当成可见。
// home.invalidate 只清 payload，不会回调这里，不存在循环失效。
func (a *API) invalidateVisibility() {
	visibilityGen.Add(1)
	a.home.invalidate()
}

func visibilityViewerKey(viewer *models.User) string {
	if viewer == nil {
		return "anon"
	}
	return "u:" + strconv.FormatUint(uint64(viewer.ID), 10)
}

func (a *API) cachedDocVisibility(viewer *models.User) (docVisibilityIndex, bool) {
	key := visibilityViewerKey(viewer)
	gen := visibilityGen.Load()
	visibilityCacheMu.Lock()
	defer visibilityCacheMu.Unlock()
	entry, ok := visibilityCacheMap[key]
	if !ok || entry.gen != gen || time.Since(entry.built) > visibilityCacheTTL {
		return docVisibilityIndex{}, false
	}
	return entry.index, true
}

func storeDocVisibility(viewer *models.User, index docVisibilityIndex) {
	visibilityCacheMu.Lock()
	defer visibilityCacheMu.Unlock()
	if len(visibilityCacheMap) >= visibilityCacheMaxItems {
		// 条目数有上限：宁可整体清空，也不让缓存本身变成内存放大面。
		visibilityCacheMap = make(map[string]visibilityCacheEntry, visibilityCacheMaxItems)
	}
	visibilityCacheMap[visibilityViewerKey(viewer)] = visibilityCacheEntry{
		gen:   visibilityGen.Load(),
		built: time.Now(),
		index: index,
	}
}

// docVisibility 返回当前查看者能看到的文档集合（带缓存）。
func (a *API) docVisibility(viewer *models.User) docVisibilityIndex {
	if index, ok := a.cachedDocVisibility(viewer); ok {
		return index
	}
	index := a.buildDocVisibility(viewer)
	// 查询失败的索引不缓存，让下一次请求有机会恢复。
	if !index.failed {
		storeDocVisibility(viewer, index)
	}
	return index
}

// buildDocVisibility 计算当前查看者能看到的文档集合。
// 私密标记会向下继承；子文档私密不会反向影响父文档。
// 审批改为逐级授权：链上每个他人私密的节点都要有各自的已批准申请才能放行，
// 顶层私密根的一次批准不再连带放行嵌套的他人私密子树。
func (a *API) buildDocVisibility(viewer *models.User) docVisibilityIndex {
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
		// guardian 取"最近的私密祖先（含自身）"：自身私密时就在此截断，
		// 申请与审批目标因此落在真正阻塞阅读的那个节点上，而不是链顶。
		guardian := uint(0)
		if node.Private {
			guardian = id
		} else if node.ParentID != nil {
			guardian = guardianOf(*node.ParentID, seen)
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
		if node, ok := index.nodes[id]; ok && node.AuthorID == viewer.ID {
			// 作者永远看得到自己的文档，即使挂在他人私密子树之下。
			return true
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
			// 逐级审批：链上每个"私密且作者不是查看者"的节点，都必须有
			// 该节点自身已批准的申请；缺一个就到此为止，不再向上连带放行。
			if node.Private && node.AuthorID != viewer.ID && !approvedGuardians[node.ID] {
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
		index.visible[id] = !index.effective[id] || allowed(id)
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
	if viewer != nil && doc.AuthorID == viewer.ID {
		// 作者永远可见自己的文档：即使可见性索引构建失败（fail-closed），
		// 也不能让历史数据里挂在他人私密父级下的作者看不见自己的内容。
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

// docGuardian 返回该文档最近的私密祖先（含自身）的 ID，
// 即阅读申请应当提交到的那个"就近阻塞点"；0 表示不在任何私密范围内。
func (a *API) docGuardian(docID uint) uint {
	index := a.docVisibility(nil)
	return index.guardian[docID]
}
