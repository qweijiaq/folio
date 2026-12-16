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
//   - 任何文档写入都会推进 generation 并清空条目，旧缓存立刻作废；
//   - TTL 只作为漏掉失效调用时的兜底：失效链已覆盖创建/更新（含 parent、private）/
//     删除/恢复版本/审批/删除用户，所以兜底可以从 2s 放宽到 30s，
//     让高频公开端点不必每次重建全表索引。
const (
	visibilityCacheTTL = 30 * time.Second
	// 条目数上限按"查看者"计（匿名共用 anon 一条）；节点总量上限才是内存的真正约束：
	// 每个文档在每个查看者下约占 200 字节（nodes/effective/visible/guardian 四张表），
	// 5 万节点约 10MB，超出后按构建时间从旧到新淘汰，宁可重建也不让缓存成为内存放大面。
	visibilityCacheMaxItems = 64
	visibilityCacheMaxNodes = 50000
)

type visibilityCacheEntry struct {
	gen   int64
	built time.Time
	index docVisibilityIndex
}

// visibilityCache 是单个 API 实例持有的可见性索引缓存。
// 挂在实例上（而非包级全局）有两个好处：不同实例（含测试里各起一套库）互不串味，
// 也方便测试注入时钟。
type visibilityCache struct {
	mu      sync.Mutex
	gen     atomic.Int64
	entries map[string]visibilityCacheEntry
	// now 仅供测试注入时钟，nil 时使用 time.Now。
	now func() time.Time
}

// clock 返回缓存判断过期所用的当前时间。
func (c *visibilityCache) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// get 读取查看者对应的可见性索引，过期时返回未命中。
func (c *visibilityCache) get(viewer *models.User) (docVisibilityIndex, bool) {
	key := visibilityViewerKey(viewer)
	gen := c.gen.Load()
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok || entry.gen != gen || c.clock().Sub(entry.built) > visibilityCacheTTL {
		return docVisibilityIndex{}, false
	}
	return entry.index, true
}

// put 写入查看者的可见性索引。
func (c *visibilityCache) put(viewer *models.User, index docVisibilityIndex) {
	size := len(index.nodes)
	if size > visibilityCacheMaxNodes {
		// 单个查看者的索引就超过总预算：干脆不缓存，避免一份超大索引把别的查看者全挤掉。
		return
	}
	key := visibilityViewerKey(viewer)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = make(map[string]visibilityCacheEntry, visibilityCacheMaxItems)
	}
	now := c.clock()
	gen := c.gen.Load()
	total := 0
	// 先清掉结构性过期（代际不一致或超过 TTL）的条目，总量只按仍然有效的条目算。
	for k, entry := range c.entries {
		if entry.gen != gen || now.Sub(entry.built) > visibilityCacheTTL {
			delete(c.entries, k)
			continue
		}
		if k != key {
			total += len(entry.index.nodes)
		}
	}
	for len(c.entries) >= visibilityCacheMaxItems || total+size > visibilityCacheMaxNodes {
		oldestKey := ""
		var oldest time.Time
		for k, entry := range c.entries {
			if k == key {
				continue
			}
			if oldestKey == "" || entry.built.Before(oldest) {
				oldestKey, oldest = k, entry.built
			}
		}
		if oldestKey == "" {
			break
		}
		total -= len(c.entries[oldestKey].index.nodes)
		delete(c.entries, oldestKey)
	}
	c.entries[key] = visibilityCacheEntry{gen: gen, built: now, index: index}
}

// invalidate 让所有查看者的缓存失效。推进 generation 是唯一的语义保证；
// 同时清空条目，避免旧索引在 TTL 拉长后继续占内存。
func (c *visibilityCache) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gen.Add(1)
	c.entries = nil
}

// invalidateVisibility 在文档结构/私密状态变化后调用，让所有查看者的缓存失效。
// 首页匿名缓存（homeCache）同样会带着旧的标题/摘要/链接，必须一起丢弃：
// 否则文档转私密、删除或改草稿后，首页还有最多 10 秒把已失效内容当成可见。
// home.invalidate 只清 payload，不会回调这里，不存在循环失效。
func (a *API) invalidateVisibility() {
	a.visibility.invalidate()
	a.home.invalidate()
	a.frontpage.invalidate()
}

// visibilityViewerKey 生成区分查看者角色的缓存键。
func visibilityViewerKey(viewer *models.User) string {
	if viewer == nil {
		return "anon"
	}
	return "u:" + strconv.FormatUint(uint64(viewer.ID), 10)
}

// cachedDocVisibility 读取文档可见性缓存。
func (a *API) cachedDocVisibility(viewer *models.User) (docVisibilityIndex, bool) {
	return a.visibility.get(viewer)
}

// storeDocVisibility 更新文档可见性缓存。
func (a *API) storeDocVisibility(viewer *models.User, index docVisibilityIndex) {
	a.visibility.put(viewer, index)
}

// docVisibility 返回当前查看者能看到的文档集合（带缓存）。
func (a *API) docVisibility(viewer *models.User) docVisibilityIndex {
	if index, ok := a.cachedDocVisibility(viewer); ok {
		return index
	}
	index := a.buildDocVisibility(viewer)
	// 查询失败的索引不缓存，让下一次请求有机会恢复。
	if !index.failed {
		a.storeDocVisibility(viewer, index)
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

// hiddenDocIDs 返回当前查看者无权访问的文档 ID。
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

// canViewDocument 判断查看者是否可以访问指定文档。
func (a *API) canViewDocument(viewer *models.User, doc *models.Document) bool {
	if doc == nil || !models.IsContentKind(doc.Kind) {
		return false
	}
	if doc.Kind != models.KindDoc {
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

// docIsPrivate 判断文档是否为私有或受限制内容。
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
