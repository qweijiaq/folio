package handlers

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
)

// TestVisibilityIndexCachedAcrossCalls 验证索引的构建成本被真正摊薄：
// 冷启动后连续多次取可见性只建一次索引（全表扫 documents 只发生一次），
// TTL 内不再重复查询，过期后才重建。计数器复用 home_cache_test 的 GORM 回调模式。
func TestVisibilityIndexCachedAcrossCalls(t *testing.T) {
	api := newCacheTestAPI(t)
	author := models.User{Username: "visauthor", Nickname: "索引作者", Password: "x", Role: models.RoleAdmin}
	if err := api.DB.Create(&author).Error; err != nil {
		t.Fatalf("创建作者失败: %v", err)
	}
	// 一条私密父 + 一条公开子 + 一条公开根，覆盖递归路径。
	root := models.Document{Kind: models.KindDoc, Title: "公开根", Content: "x", Status: models.StatusPublished, AuthorID: author.ID, Tags: []string{}}
	if err := api.DB.Create(&root).Error; err != nil {
		t.Fatalf("创建文档失败: %v", err)
	}
	child := models.Document{Kind: models.KindDoc, Title: "私密子", Content: "x", Status: models.StatusPublished, AuthorID: author.ID, ParentID: &root.ID, Private: true, Tags: []string{}}
	if err := api.DB.Create(&child).Error; err != nil {
		t.Fatalf("创建文档失败: %v", err)
	}

	now := time.Now()
	api.visibility.now = func() time.Time { return now }
	queries := countQueries(api.DB)

	first := api.docVisibility(nil)
	if first.failed {
		t.Fatal("首次构建索引不应失败")
	}
	if !first.effective[child.ID] {
		t.Fatal("私密子文档应被判定为私密范围内")
	}
	afterFirst := queries.Load()
	if afterFirst == 0 {
		t.Fatal("首次构建应产生查询（确认计数器有效）")
	}

	// 连续 20 次（模拟 DocList/DocTree/DocLinks/Sitemap/Graph 一轮请求里的多次取用）：
	// 一次都不应新增查询。
	for i := 0; i < 20; i++ {
		if got := api.docVisibility(nil); got.failed || !got.effective[child.ID] {
			t.Fatalf("第 %d 次取索引异常", i)
		}
	}
	if got := queries.Load(); got != afterFirst {
		t.Fatalf("TTL 内重复取索引不应新增查询: %d -> %d", afterFirst, got)
	}

	// 超时过 TTL 才允许重建。
	now = now.Add(visibilityCacheTTL + time.Millisecond)
	if got := api.docVisibility(nil); got.failed {
		t.Fatal("TTL 过期后重建失败")
	}
	if got := queries.Load(); got <= afterFirst {
		t.Fatalf("TTL 过期后应重新查库，实际计数仍为 %d", afterFirst)
	}
}

// TestVisibilityIndexInvalidatedOnWrite 验证失效可靠：时钟被钉死（永不过期），
// 只有写路径主动失效才可能看到新结构——TTL 拉长不会把陈旧窗口放大。
func TestVisibilityIndexInvalidatedOnWrite(t *testing.T) {
	api := newCacheTestAPI(t)
	author := models.User{Username: "writeauthor", Nickname: "写入作者", Password: "x", Role: models.RoleAdmin}
	if err := api.DB.Create(&author).Error; err != nil {
		t.Fatalf("创建作者失败: %v", err)
	}
	doc := models.Document{Kind: models.KindDoc, Title: "先公开", Content: "x", Status: models.StatusPublished, AuthorID: author.ID, Tags: []string{}}
	if err := api.DB.Create(&doc).Error; err != nil {
		t.Fatalf("创建文档失败: %v", err)
	}

	frozen := time.Now()
	api.visibility.now = func() time.Time { return frozen }

	if api.docVisibility(nil).effective[doc.ID] {
		t.Fatal("公开文档不应被判为私密")
	}
	if _, ok := api.visibility.get(nil); !ok {
		t.Fatal("首次取用应写入缓存（否则测不到失效）")
	}

	// 直接改库后必须显式失效：模拟 DocUpdate 的写入路径。
	if err := api.DB.Model(&models.Document{}).Where("id = ?", doc.ID).UpdateColumn("private", true).Error; err != nil {
		t.Fatalf("改为私密失败: %v", err)
	}
	api.invalidateVisibility()
	if api.docVisibility(nil).effective[doc.ID] != true {
		t.Fatal("改为私密后应立即生效：失效链必须覆盖文档写入，不得等 30 秒 TTL")
	}
}

// TestVisibilityCacheBudget 验证缓存预算：条目数与节点总量都有上限，
// 超限时按构建时间淘汰，不会随登录用户数无界增长。
func TestVisibilityCacheBudget(t *testing.T) {
	var c visibilityCache
	now := time.Now()
	c.now = func() time.Time { return now }

	nodes := make(map[uint]docVisibilityNode)
	index := docVisibilityIndex{nodes: nodes, effective: map[uint]bool{}, visible: map[uint]bool{}, guardian: map[uint]uint{}}
	for i := uint(1); i <= visibilityCacheMaxItems+5; i++ {
		c.put(&models.User{Base: models.Base{ID: i}}, index)
		now = now.Add(time.Millisecond)
	}
	if got := len(c.entries); got != visibilityCacheMaxItems {
		t.Fatalf("条目数应被限制在 %d，实际 %d", visibilityCacheMaxItems, got)
	}

	// 单份索引超过节点总预算时不缓存，避免一份超大索引把别人全挤掉。
	c2 := visibilityCache{}
	big := docVisibilityIndex{nodes: make(map[uint]docVisibilityNode, visibilityCacheMaxNodes+1)}
	for i := 0; i <= visibilityCacheMaxNodes; i++ {
		big.nodes[uint(i)] = docVisibilityNode{ID: uint(i)}
	}
	c2.put(nil, big)
	if _, ok := c2.get(nil); ok {
		t.Fatal("超过节点预算的索引不应进入缓存")
	}

	// invalidate 同时推进代际并清空条目。
	c.invalidate()
	if len(c.entries) != 0 {
		t.Fatal("invalidate 后不应残留条目")
	}
	if _, ok := c.get(&models.User{Base: models.Base{ID: 1}}); ok {
		t.Fatal("invalidate 后不应命中")
	}
}

// TestRoleDowngradeInvalidatesVisibility 验证角色变更会立刻作废可见性缓存。
// 索引按查看者缓存，并且里面带着「是不是超管」这一位：超管分支直接放行全部私密文档。
// 角色变更若不失效，被降级的人在 TTL（30s）内仍能拿旧索引读到全部私密内容——
// 这里把时钟钉死（永不过期），只有写路径主动失效才可能通过，TTL 兜底救不了。
//
// 为什么用「超管先取 → 改另一人的角色（走真实 handler）→ 立即再取」的写法：
// AdminUpdateRole 明确禁止改超管自己的角色，唯一能触达的写路径是改 admin/user。
// 但失效是全局的（按代际作废所有查看者），所以任意一次角色变更都必须让超管那份
// 旧索引作废；随后把超管按库里真实降级后的角色重新建索引，可见性必须跟着变。
func TestRoleDowngradeInvalidatesVisibility(t *testing.T) {
	api := newCacheTestAPI(t)
	// 查看者：索引构建时是超管，私密文档会被判为可见。
	root := models.User{Username: "visroot", Nickname: "超管", Password: "x", Role: models.RoleSuperAdmin}
	if err := api.DB.Create(&root).Error; err != nil {
		t.Fatalf("创建超管失败: %v", err)
	}
	// 操作对象：管理员，经真实 handler 降为普通用户。
	target := models.User{Username: "vistarget", Nickname: "待降级", Password: "x", Role: models.RoleAdmin}
	if err := api.DB.Create(&target).Error; err != nil {
		t.Fatalf("创建目标用户失败: %v", err)
	}
	author := models.User{Username: "viswriter", Nickname: "私密作者", Password: "x", Role: models.RoleAdmin}
	if err := api.DB.Create(&author).Error; err != nil {
		t.Fatalf("创建作者失败: %v", err)
	}
	privateDoc := models.Document{Kind: models.KindDoc, Title: "他人私密", Content: "x", Status: models.StatusPublished, AuthorID: author.ID, Private: true, Tags: []string{}}
	if err := api.DB.Create(&privateDoc).Error; err != nil {
		t.Fatalf("创建私密文档失败: %v", err)
	}

	frozen := time.Now()
	api.visibility.now = func() time.Time { return frozen }

	// 超管先取一次：私密文档可见，索引落到缓存里。
	if !api.docVisibility(&root).visible[privateDoc.ID] {
		t.Fatal("超管应能看到他人私密文档")
	}
	if _, ok := api.visibility.get(&root); !ok {
		t.Fatal("首次取用应写入缓存（否则测不到失效）")
	}

	// 走真实 handler 改角色（禁止改超管与自己，所以只能改 admin/user 这一档）。
	rec := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(rec)
	ctx.Request = httptest.NewRequest(http.MethodPut, "/api/admin/users/"+strconv.FormatUint(uint64(target.ID), 10)+"/role",
		strings.NewReader(`{"role":"user"}`))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ctx.Params = gin.Params{{Key: "id", Value: strconv.FormatUint(uint64(target.ID), 10)}}
	ctx.Set("user", &root)
	api.AdminUpdateRole(ctx)
	if rec.Code != http.StatusOK {
		t.Fatalf("改角色应成功，实际 %d: %s", rec.Code, rec.Body.String())
	}

	// 角色变更必须立刻推进代际并清空条目：时钟钉死时只有主动失效能生效。
	if _, ok := api.visibility.get(&root); ok {
		t.Fatal("角色变更后旧索引仍命中：降级者在 TTL 内仍能读到私密文档")
	}

	// handler 不允许改超管自己的角色，这里直接改库模拟「被别的超管降级 / 直改角色」。
	// 关键点：不再手工失效，必须靠上一步 handler 留下的失效把旧索引挡掉。
	if err := api.DB.Model(&models.User{}).Where("id = ?", root.ID).UpdateColumn("role", models.RoleUser).Error; err != nil {
		t.Fatalf("降级超管失败: %v", err)
	}
	root.Role = models.RoleUser
	if api.docVisibility(&root).visible[privateDoc.ID] {
		t.Fatal("降级后应立即看不到他人私密文档，不得复用超管时期构建的索引")
	}
}
