package handlers_test

import (
	"fmt"
	"folio/server/models"
	"net/http"
	"strings"
	"testing"
)

func TestNestedPrivateAccessApprovals(t *testing.T) {
	s := newTestAPI(t)
	jiaToken, _ := s.register(t, "chainjia")
	yiToken, yiID := s.register(t, "chainyi")
	readerToken, readerID := s.register(t, "chainreader")
	// 首位注册用户是超级管理员（甲）；乙需要管理员角色才能发布内容。
	if status, _ := s.do(t, "PUT", "/api/admin/users/"+itoa(yiID)+"/role", jiaToken, map[string]any{"role": "admin"}); status != http.StatusOK {
		t.Fatalf("提升乙为管理员失败: %d", status)
	}

	create := func(token string, body map[string]any) uint {
		status, data := s.do(t, "POST", "/api/docs", token, body)
		if status != http.StatusCreated {
			t.Fatalf("创建链上文档失败: %d %v", status, data)
		}
		return uint(number(obj(data, "doc")["id"]))
	}
	aID := create(jiaToken, map[string]any{
		"kind": "doc", "title": "链顶公开文档", "content": "甲的公开内容。", "status": "published",
	})
	bID := create(jiaToken, map[string]any{
		"kind": "doc", "title": "甲的私密文档", "content": "甲的私密内容。", "status": "published",
		"parentID": aID, "private": true,
	})
	cID := create(yiToken, map[string]any{
		"kind": "doc", "title": "乙的嵌套私密文档", "content": "乙的私密内容。", "status": "published",
		"private": true,
	})
	dID := create(yiToken, map[string]any{
		"kind": "doc", "title": "私密树下的公开文档", "content": "乙的公开内容。", "status": "published",
		"parentID": cID,
	})
	// 跨作者挂载只对超管开放（普通作者被归属校验挡住），这里由甲把乙的私密树挪到自己私密文档下。
	if status, data := s.do(t, "PUT", "/api/docs/"+itoa(cID), jiaToken, map[string]any{
		"kind": "doc", "title": "乙的嵌套私密文档", "content": "乙的私密内容。", "status": "published",
		"private": true, "parentID": bID,
	}); status != http.StatusOK {
		t.Fatalf("超管把乙的文档挂到甲的私密文档下应放行: %d %v", status, data)
	}

	assertStatus := func(token string, id uint, want int) {
		t.Helper()
		status, data := s.do(t, "GET", fmt.Sprintf("/api/docs/%d", id), token, nil)
		if status != want {
			t.Fatalf("访问文档 %d 期望 %d，实际 %d: %v", id, want, status, data)
		}
	}
	// 初始状态：读者只见链顶公开文档。
	assertStatus(readerToken, aID, http.StatusOK)
	for _, id := range []uint{bID, cID, dID} {
		assertStatus(readerToken, id, http.StatusForbidden)
	}
	// 作者本人不受链上他人私密节点影响。
	assertStatus(jiaToken, bID, http.StatusOK)
	assertStatus(yiToken, cID, http.StatusOK)
	assertStatus(yiToken, dID, http.StatusOK)

	// 甲批准对 B 的申请后，读者可见 A/B，但绝不能连带看到乙的嵌套私密 C/D——
	// 这是修复前的核心泄漏：顶层 guardian 一次批准放行整棵链。
	legacyRequest(t, s, bID, readerID)
	status, listData := s.do(t, "GET", "/api/me/access-requests", jiaToken, nil)
	if status != http.StatusOK || len(list(listData, "items")) != 1 {
		t.Fatalf("甲的申请列表不正确: %d %v", status, listData)
	}
	bRequestID := uint(number(list(listData, "items")[0].(map[string]any)["id"]))
	status, result := s.do(t, "PUT", fmt.Sprintf("/api/access-requests/%d", bRequestID), jiaToken, map[string]string{"action": "approve"})
	if status != http.StatusOK || result["status"] != models.AccessApproved {
		t.Fatalf("甲批准 B 失败: %d %v", status, result)
	}
	assertStatus(readerToken, aID, http.StatusOK)
	assertStatus(readerToken, bID, http.StatusOK)
	assertStatus(readerToken, cID, http.StatusForbidden)
	assertStatus(readerToken, dID, http.StatusForbidden)

	// C 的阻塞点是它自己（最近私密祖先），access 信息展示的 owner 应是乙。
	status, info := s.do(t, "GET", fmt.Sprintf("/api/docs/%d/access", cID), readerToken, nil)
	if status != http.StatusOK || info["private"] != true || info["canView"] != false ||
		obj(info, "owner")["username"] != "chainyi" {
		t.Fatalf("C 的申请目标应为最近私密祖先且 owner 是乙: %d %v", status, info)
	}

	// 对链尾公开 D 发起申请，同样应挂到就近的 C 上，由乙处理。
	legacyRequest(t, s, cID, readerID)
	var request models.DocAccessRequest
	if err := s.api.DB.Where("doc_id = ? AND requester_id = ?", cID, readerID).First(&request).Error; err != nil {
		t.Fatalf("对 D 的申请应挂到最近私密祖先 C 上: %v", err)
	}
	if request.OwnerID != yiID {
		t.Fatalf("申请的处理人应为乙: %v", request)
	}
	status, yiList := s.do(t, "GET", "/api/me/access-requests", yiToken, nil)
	if status != http.StatusOK || len(list(yiList, "items")) != 1 {
		t.Fatalf("乙的申请列表不正确: %d %v", status, yiList)
	}
	cRequestID := uint(number(list(yiList, "items")[0].(map[string]any)["id"]))
	status, result = s.do(t, "PUT", fmt.Sprintf("/api/access-requests/%d", cRequestID), yiToken, map[string]string{"action": "approve"})
	if status != http.StatusOK || result["status"] != models.AccessApproved {
		t.Fatalf("乙批准 C 失败: %d %v", status, result)
	}
	assertStatus(readerToken, cID, http.StatusOK)
	assertStatus(readerToken, dID, http.StatusOK)

	// 重复 approve 幂等：不再补发第二条结果通知。
	var notifyCount int64
	if err := s.api.DB.Model(&models.Notification{}).
		Where("type = ? AND user_id = ?", models.NotifyAccessResult, readerID).Count(&notifyCount).Error; err != nil {
		t.Fatalf("统计审批结果通知失败: %v", err)
	}
	if notifyCount != 2 {
		t.Fatalf("两次批准应各产生一条结果通知，实际 %d 条", notifyCount)
	}
	status, result = s.do(t, "PUT", fmt.Sprintf("/api/access-requests/%d", cRequestID), yiToken, map[string]string{"action": "approve"})
	if status != http.StatusOK || result["status"] != models.AccessApproved {
		t.Fatalf("重复批准应回显已通过状态: %d %v", status, result)
	}
	if err := s.api.DB.Model(&models.Notification{}).
		Where("type = ? AND user_id = ?", models.NotifyAccessResult, readerID).Count(&notifyCount).Error; err != nil {
		t.Fatalf("统计审批结果通知失败: %v", err)
	}
	if notifyCount != 2 {
		t.Fatalf("重复批准不应产生新通知，实际 %d 条", notifyCount)
	}
}

func TestSearchRankingAndPrivacy(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "searchowner")
	readerToken, _ := s.register(t, "searchreader")

	create := func(token string, body map[string]any) uint {
		status, data := s.do(t, "POST", "/api/docs", token, body)
		if status != http.StatusCreated {
			t.Fatalf("创建搜索测试内容失败: %d %v", status, data)
		}
		return uint(number(obj(data, "doc")["id"]))
	}
	articleID := create(ownerToken, map[string]any{
		"kind": "article", "title": "星尘检索指南", "abstract": "关于星尘检索的摘要。",
		"content": "正文介绍星尘检索的方法。", "tags": []string{"检索标签"}, "status": "published",
	})
	docID := create(ownerToken, map[string]any{
		"kind": "doc", "title": "普通文档", "abstract": "另一篇文档。",
		"content": "正文里也提到了星尘检索。", "tags": []string{"检索标签"}, "status": "published",
	})
	privateID := create(ownerToken, map[string]any{
		"kind": "doc", "title": "星尘检索私密文档", "content": "星尘检索私密内容。", "status": "published", "private": true,
	})
	hiddenID := create(ownerToken, map[string]any{
		"kind": "doc", "title": "星尘检索目录节点", "content": "星尘检索目录节点。", "status": "published", "searchHidden": true,
	})

	status, data := s.do(t, "GET", "/api/search?q=%E6%98%9F%E5%B0%98%E6%A3%80%E7%B4%A2", "", nil)
	if status != http.StatusOK {
		t.Fatalf("搜索失败: %d %v", status, data)
	}
	if number(obj(data, "counts")["all"]) != 2 || number(data["total"]) != 2 {
		t.Fatalf("搜索计数不正确: %v", data)
	}
	items := list(data, "items")
	if len(items) != 2 || uint(number(items[0].(map[string]any)["id"])) != articleID {
		t.Fatalf("搜索排序不正确: %v", items)
	}
	if !strings.Contains(items[0].(map[string]any)["abstract"].(string), "星尘检索") {
		t.Fatalf("搜索摘要片段缺少关键词: %v", items[0])
	}
	for _, item := range items {
		if uint(number(item.(map[string]any)["id"])) == privateID {
			t.Fatalf("公开搜索不应返回私密文档: %v", item)
		}
		if uint(number(item.(map[string]any)["id"])) == hiddenID {
			t.Fatalf("搜索隐藏文档不应出现在搜索结果: %v", item)
		}
	}

	status, data = s.do(t, "GET", "/api/search?q=%E6%98%9F%E5%B0%98%E6%A3%80%E7%B4%A2&kind=doc", readerToken, nil)
	if status != http.StatusOK || number(data["total"]) != 1 || uint(number(list(data, "items")[0].(map[string]any)["id"])) != docID {
		t.Fatalf("按类型搜索不正确: %d %v", status, data)
	}

	status, data = s.do(t, "GET", "/api/search?tag=%E6%A3%80%E7%B4%A2%E6%A0%87%E7%AD%BE", "", nil)
	if status != http.StatusOK || number(data["total"]) != 2 {
		t.Fatalf("标签搜索不正确: %d %v", status, data)
	}

	status, data = s.do(t, "GET", "/api/search?q=%E6%98%9F%E5%B0%98%E6%A3%80%E7%B4%A2", ownerToken, nil)
	if status != http.StatusOK || number(data["total"]) != 3 {
		t.Fatalf("作者搜索应包含自己的私密文档: %d %v", status, data)
	}
	for _, item := range list(data, "items") {
		if uint(number(item.(map[string]any)["id"])) == hiddenID {
			t.Fatalf("搜索隐藏文档对作者也不应出现在搜索结果: %v", item)
		}
	}

	status, treeData := s.do(t, "GET", "/api/doc-tree", "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取目录树失败: %d %v", status, treeData)
	}
	treeFound := false
	for _, item := range list(treeData, "items") {
		if uint(number(item.(map[string]any)["id"])) == hiddenID {
			treeFound = true
			break
		}
	}
	if !treeFound {
		t.Fatalf("搜索隐藏文档仍应出现在目录树中: %v", treeData)
	}

	// 搜索隐藏的目录页不应出现在公开的「全部文档」列表里，
	// 但作者自己的管理列表仍然需要看到。
	status, listData := s.do(t, "GET", "/api/docs?kind=doc&pageSize=50", "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取公开文档列表失败: %d %v", status, listData)
	}
	for _, item := range list(listData, "items") {
		if uint(number(item.(map[string]any)["id"])) == hiddenID {
			t.Fatalf("搜索隐藏文档不应出现在公开文档列表: %v", item)
		}
	}
	status, listData = s.do(t, "GET", "/api/docs?kind=doc&mine=1&pageSize=50", ownerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("读取作者文档列表失败: %d %v", status, listData)
	}
	foundMine := false
	for _, item := range list(listData, "items") {
		if uint(number(item.(map[string]any)["id"])) == hiddenID {
			foundMine = true
			break
		}
	}
	if !foundMine {
		t.Fatalf("作者管理列表应包含自己的搜索隐藏文档: %v", listData)
	}

	status, homeData := s.do(t, "GET", "/api/site", "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取站点首页失败: %d %v", status, homeData)
	}
	for _, item := range list(homeData, "docs") {
		if uint(number(item.(map[string]any)["id"])) == hiddenID {
			t.Fatalf("搜索隐藏文档不应出现在首页文档推荐: %v", item)
		}
	}

	status, data = s.do(t, "GET", "/api/search", "", nil)
	if status != http.StatusOK || len(list(data, "items")) != 0 {
		t.Fatalf("空搜索应返回空结果: %d %v", status, data)
	}
}

func TestProjectWallCRUD(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "projectowner")

	status, data := s.do(t, "POST", "/api/admin/projects", token, map[string]any{
		"title": "知微", "summary": "一个可自托管的个人知识站。", "url": "https://folio.weijia.asia",
		"repoURL": "https://github.com/qweijiaq/folio", "tags": []string{"Go", "Vue"}, "visible": true, "sort": 2,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建项目失败: %d %v", status, data)
	}
	projectID := uint(number(obj(data, "project")["id"]))

	status, _ = s.do(t, "POST", "/api/admin/projects", token, map[string]any{
		"title": "隐藏项目", "summary": "", "visible": false, "sort": 1,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建隐藏项目失败: %d", status)
	}

	status, data = s.do(t, "GET", "/api/projects", "", nil)
	if status != http.StatusOK || len(list(data, "items")) != 1 {
		t.Fatalf("公开项目墙应只返回可见项目: %d %v", status, data)
	}
	first := list(data, "items")[0].(map[string]any)
	if first["title"] != "知微" || first["url"] != "https://folio.weijia.asia" || first["repoURL"] != "https://github.com/qweijiaq/folio" {
		t.Fatalf("项目字段不正确: %v", first)
	}

	status, data = s.do(t, "GET", "/api/admin/projects", token, nil)
	if status != http.StatusOK || len(list(data, "items")) != 2 {
		t.Fatalf("后台项目列表不正确: %d %v", status, data)
	}

	status, data = s.do(t, "PUT", fmt.Sprintf("/api/admin/projects/%d", projectID), token, map[string]any{
		"title": "知微 2.0", "summary": "更新后的简介。", "url": "https://folio.weijia.asia", "visible": false, "sort": 0,
	})
	if status != http.StatusOK || obj(data, "project")["title"] != "知微 2.0" {
		t.Fatalf("更新项目失败: %d %v", status, data)
	}

	// 脏协议不再让整次保存失败，而是清空成空串（与身份页 cleanLink 同口径），
	// 否则卡片会把 javascript: 渲染进 <a href>。
	status, data = s.do(t, "POST", "/api/admin/projects", token, map[string]any{
		"title": "坏链接", "url": "javascript:alert(1)", "repoURL": "data:text/html,<b>x</b>",
	})
	if status != http.StatusCreated {
		t.Fatalf("脏协议项目应被接受但链接清空，实际 %d %v", status, data)
	}
	bad := obj(data, "project")
	if bad["url"] != "" || bad["repoURL"] != "" {
		t.Fatalf("非 http(s) 链接应被清空: %v", bad)
	}

	status, _ = s.do(t, "DELETE", fmt.Sprintf("/api/admin/projects/%d", projectID), token, nil)
	if status != http.StatusOK {
		t.Fatalf("删除项目失败: %d", status)
	}
	// 删除「知微」后仍剩「隐藏项目」与上面那条脏协议项目（链接被清空但仍然入库）。
	status, data = s.do(t, "GET", "/api/admin/projects", token, nil)
	if status != http.StatusOK || len(list(data, "items")) != 2 {
		t.Fatalf("删除后后台项目列表不正确: %d %v", status, data)
	}
}

// TestProjectDenseFields 覆盖项目「增密」字段：新增 Role/Period/Outcome/Featured/Status
// 的存取、Status 白名单回落、长度上限 400，以及列表排序（代表作优先）。
func TestProjectDenseFields(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "denseprojectowner")

	status, data := s.do(t, "POST", "/api/admin/projects", token, map[string]any{
		"title": "知微", "summary": "个人知识站。", "role": "设计与全栈", "period": "2025 – 至今",
		"outcome": "把写作、文档与项目收进同一张纸。", "status": "active", "featured": true,
		"url": "https://folio.weijia.asia", "sort": 9, "visible": true,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建项目失败: %d %v", status, data)
	}
	created := obj(data, "project")
	projectID := uint(number(created["id"]))
	if created["role"] != "设计与全栈" || created["period"] != "2025 – 至今" ||
		created["outcome"] != "把写作、文档与项目收进同一张纸。" || created["featured"] != true ||
		created["status"] != "active" {
		t.Fatalf("增密字段未落库: %v", created)
	}

	// 非法 Status 回落 active；空串同样回落。
	status, data = s.do(t, "POST", "/api/admin/projects", token, map[string]any{
		"title": "归档项目", "status": "archived", "visible": true, "sort": 1,
	})
	if status != http.StatusCreated || obj(data, "project")["status"] != "archived" {
		t.Fatalf("archived 状态保存失败: %d %v", status, data)
	}
	status, data = s.do(t, "POST", "/api/admin/projects", token, map[string]any{
		"title": "错状态", "status": "deleted", "visible": true, "sort": 2,
	})
	if status != http.StatusCreated || obj(data, "project")["status"] != "active" {
		t.Fatalf("非法状态应回落 active: %d %v", status, data)
	}

	// 长度越界一律 400，不能等到 MySQL 严格模式抛 1406。
	tooLong := map[string]any{"role": strings.Repeat("角", 65)}
	for field, payload := range map[string]map[string]any{
		"role":    tooLong,
		"period":  {"period": strings.Repeat("期", 33)},
		"outcome": {"outcome": strings.Repeat("果", 201)},
	} {
		body := map[string]any{"title": "超长" + field, "visible": true}
		for k, v := range payload {
			body[k] = v
		}
		if status, data := s.do(t, "POST", "/api/admin/projects", token, body); status != http.StatusBadRequest {
			t.Fatalf("%s 超长应返回 400，实际 %d %v", field, status, data)
		}
	}

	// 列表排序：featured DESC 优先，其次 sort ASC。
	status, data = s.do(t, "GET", "/api/projects", "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取项目墙失败: %d %v", status, data)
	}
	items := list(data, "items")
	if len(items) != 3 {
		t.Fatalf("公开项目应为 3 条: %v", items)
	}
	firstItem := items[0].(map[string]any)
	if firstItem["title"] != "知微" || firstItem["featured"] != true {
		t.Fatalf("代表作应排首位: %v", items)
	}
	if second := items[1].(map[string]any); second["title"] != "归档项目" {
		t.Fatalf("其余按 sort 升序: %v", items)
	}

	// 更新同样接受新字段，并保持读回一致。
	status, data = s.do(t, "PUT", fmt.Sprintf("/api/admin/projects/%d", projectID), token, map[string]any{
		"title": "知微", "role": "全栈", "period": "2024 – 至今", "outcome": "上线并维护。",
		"status": "archived", "featured": false, "visible": true,
	})
	if status != http.StatusOK {
		t.Fatalf("更新项目失败: %d %v", status, data)
	}
	updated := obj(data, "project")
	if updated["role"] != "全栈" || updated["status"] != "archived" || updated["featured"] != false {
		t.Fatalf("更新后字段不正确: %v", updated)
	}
}

// TestHomeProjectsTop4 验证首页项目墙：只取公开条目、按 featured 优先取前 4。
func TestHomeProjectsTop4(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "homeprojectowner")

	for i, item := range []struct {
		title    string
		featured bool
		visible  bool
		sort     int
	}{
		{title: "代表作", featured: true, visible: true, sort: 5},
		{title: "在做一", visible: true, sort: 1},
		{title: "在做二", visible: true, sort: 2},
		{title: "在做三", visible: true, sort: 3},
		{title: "在做四", visible: true, sort: 4},
		{title: "隐藏", visible: false, sort: 0},
	} {
		if status, data := s.do(t, "POST", "/api/admin/projects", token, map[string]any{
			"title": item.title, "featured": item.featured, "visible": item.visible, "sort": item.sort,
			"outcome": item.title + "的成果",
		}); status != http.StatusCreated {
			t.Fatalf("创建项目 %d 失败: %d %v", i, status, data)
		}
	}

	status, data := s.do(t, "GET", "/api/site", "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取首页数据失败: %d %v", status, data)
	}
	projects := list(data, "projects")
	if len(projects) != 4 {
		t.Fatalf("首页项目墙应为 4 条: %d %v", len(projects), projects)
	}
	first := projects[0].(map[string]any)
	if first["title"] != "代表作" {
		t.Fatalf("代表作应排首位: %v", first)
	}
	for _, raw := range projects {
		if project := raw.(map[string]any); project["title"] == "隐藏" {
			t.Fatalf("隐藏项目不应进首页: %v", projects)
		}
	}
}

// TestProjectUpdatePointerIncrement 验证 PUT 的「指针增量」语义：请求里没带的
// featured / status / visible / sort 保持库里原值，不被零值静默重置。
func TestProjectUpdatePointerIncrement(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "projectpointerowner")

	status, data := s.do(t, "POST", "/api/admin/projects", token, map[string]any{
		"title": "归档代表作", "outcome": "做完并归档。", "visible": true,
		"featured": true, "status": "archived", "sort": 3,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建项目失败: %d %v", status, data)
	}
	projectID := uint(number(obj(data, "project")["id"]))
	if created := obj(data, "project"); created["featured"] != true || created["status"] != "archived" {
		t.Fatalf("初始状态不正确: %v", created)
	}

	// 只带 title：featured / status / visible / sort 全部缺失，必须原样保留。
	status, data = s.do(t, "PUT", fmt.Sprintf("/api/admin/projects/%d", projectID), token, map[string]any{
		"title": "归档代表作（改名）",
	})
	if status != http.StatusOK {
		t.Fatalf("部分更新失败: %d %v", status, data)
	}
	updated := obj(data, "project")
	if updated["title"] != "归档代表作（改名）" {
		t.Fatalf("标题未更新: %v", updated)
	}
	if updated["featured"] != true || updated["status"] != "archived" || updated["visible"] != true {
		t.Fatalf("缺省字段被静默重置: %v", updated)
	}
	if updated["sort"] != float64(3) {
		t.Fatalf("人工排序被重置为 0: %v", updated)
	}
	// 文本字段仍是全量替换（后台表单每次都整份提交），指针增量只覆盖
	// featured / status / visible 这三个会「静默重置成零值」的开关位。
	if updated["outcome"] != "" {
		t.Fatalf("未提交的文本字段应按全量替换清空: %v", updated)
	}

	// 显式改回 active 必须生效（否则归档项目永远无法复活）。
	status, data = s.do(t, "PUT", fmt.Sprintf("/api/admin/projects/%d", projectID), token, map[string]any{
		"title": "归档代表作（改名）", "status": "active",
	})
	if status != http.StatusOK || obj(data, "project")["status"] != "active" {
		t.Fatalf("显式 status=active 未生效: %d %v", status, data)
	}
	// 显式取消代表作同理。
	status, data = s.do(t, "PUT", fmt.Sprintf("/api/admin/projects/%d", projectID), token, map[string]any{
		"title": "归档代表作（改名）", "featured": false,
	})
	if status != http.StatusOK || obj(data, "project")["featured"] != false {
		t.Fatalf("显式 featured=false 未生效: %d %v", status, data)
	}

	// 非法枚举值不能把已归档项目回落成 active——按「这次没提」处理。
	status, data = s.do(t, "PUT", fmt.Sprintf("/api/admin/projects/%d", projectID), token, map[string]any{
		"title": "归档代表作（改名）", "status": "archived",
	})
	if status != http.StatusOK || obj(data, "project")["status"] != "archived" {
		t.Fatalf("重新归档失败: %d %v", status, data)
	}
	status, data = s.do(t, "PUT", fmt.Sprintf("/api/admin/projects/%d", projectID), token, map[string]any{
		"title": "归档代表作（改名）", "status": "deleted",
	})
	if status != http.StatusOK {
		t.Fatalf("非法 status 不应让整次保存失败: %d %v", status, data)
	}
	if got := obj(data, "project")["status"]; got != "archived" {
		t.Fatalf("非法 status 不应改写库里原值，实际 %v", got)
	}
}

// TestHomeProjectsExcludesArchived 验证首页「在做的事」不混入归档项目：
// archived + featured 既是代表作又是历史条目，仍不进首页。
func TestHomeProjectsExcludesArchived(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "homearchivedowner")

	for i, item := range []struct {
		title    string
		featured bool
		status   string
		sort     int
	}{
		{title: "归档代表作", featured: true, status: "archived", sort: 0},
		{title: "归档普通", status: "archived", sort: 1},
		{title: "在做", status: "active", sort: 2},
	} {
		if status, data := s.do(t, "POST", "/api/admin/projects", token, map[string]any{
			"title": item.title, "featured": item.featured, "status": item.status,
			"visible": true, "sort": item.sort, "outcome": item.title + "的成果",
		}); status != http.StatusCreated {
			t.Fatalf("创建项目 %d 失败: %d %v", i, status, data)
		}
	}

	status, data := s.do(t, "GET", "/api/site", "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取首页数据失败: %d %v", status, data)
	}
	projects := list(data, "projects")
	if len(projects) != 1 {
		t.Fatalf("首页只应剩下在做条目: %d %v", len(projects), projects)
	}
	if only := projects[0].(map[string]any); only["title"] != "在做" || only["status"] != "active" {
		t.Fatalf("首页项目不正确: %v", only)
	}

	// 项目墙本身仍要能读到归档项目（它在「归档」分组里展示），只是不进首页。
	status, data = s.do(t, "GET", "/api/projects", "", nil)
	if status != http.StatusOK || len(list(data, "items")) != 3 {
		t.Fatalf("项目墙应保留全部公开条目: %d %v", status, data)
	}
}

func TestArticleNeighbors(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "neighborowner")
	ids := make([]uint, 0, 3)
	for _, title := range []string{"邻居文章一", "邻居文章二", "邻居文章三"} {
		status, data := s.do(t, "POST", "/api/docs", token, map[string]any{
			"kind": "article", "title": title, "content": "正文", "status": "published",
		})
		if status != http.StatusCreated {
			t.Fatalf("创建邻居文章失败: %d %v", status, data)
		}
		ids = append(ids, uint(number(obj(data, "doc")["id"])))
	}
	status, data := s.do(t, "GET", fmt.Sprintf("/api/docs/%d/neighbors", ids[1]), "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取相邻文章失败: %d %v", status, data)
	}
	prev := obj(data, "prev")
	next := obj(data, "next")
	if uint(number(prev["id"])) != ids[0] || uint(number(next["id"])) != ids[2] {
		t.Fatalf("相邻文章顺序不正确: %v", data)
	}
}

func TestSeriesFlow(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "seriesowner")
	readerToken, _ := s.register(t, "seriesreader")

	status, created := s.do(t, "POST", "/api/series", ownerToken, map[string]string{
		"title": "系列测试合集", "description": "按顺序读的测试合集。",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建合集失败: %d %v", status, created)
	}
	seriesID := uint(number(obj(created, "series")["id"]))
	status, updated := s.do(t, "PUT", fmt.Sprintf("/api/series/%d", seriesID), ownerToken, map[string]string{
		"title": "更新后的合集", "description": "更新后的介绍。",
	})
	if status != http.StatusOK || obj(updated, "series")["title"] != "更新后的合集" {
		t.Fatalf("更新合集失败: %d %v", status, updated)
	}
	status, _ = s.do(t, "POST", "/api/series", readerToken, map[string]string{"title": "读者合集"})
	if status != http.StatusForbidden {
		t.Fatalf("读者不应能创建合集，实际 %d", status)
	}

	createArticle := func(title string, order int) uint {
		status, data := s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
			"kind": "article", "title": title, "content": "正文", "status": "published",
			"seriesID": seriesID, "seriesOrder": order,
		})
		if status != http.StatusCreated {
			t.Fatalf("创建合集文章失败: %d %v", status, data)
		}
		return uint(number(obj(data, "doc")["id"]))
	}
	secondID := createArticle("系列第二篇", 2)
	firstID := createArticle("系列第一篇", 1)

	status, data := s.do(t, "GET", "/api/series", "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取合集列表失败: %d %v", status, data)
	}
	items := list(data, "items")
	if len(items) != 1 || number(items[0].(map[string]any)["count"]) != 2 {
		t.Fatalf("合集列表不正确: %v", data)
	}
	status, data = s.do(t, "GET", fmt.Sprintf("/api/series/%d", seriesID), "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取合集详情失败: %d %v", status, data)
	}
	articles := list(data, "items")
	if len(articles) != 2 || uint(number(articles[0].(map[string]any)["id"])) != firstID || uint(number(articles[1].(map[string]any)["id"])) != secondID {
		t.Fatalf("合集排序不正确: %v", articles)
	}
	status, data = s.do(t, "GET", fmt.Sprintf("/api/docs/%d", firstID), "", nil)
	if status != http.StatusOK || obj(obj(data, "doc"), "series")["title"] != "更新后的合集" {
		t.Fatalf("文章没有带出合集信息: %d %v", status, data)
	}

	status, data = s.do(t, "GET", "/api/me/series", ownerToken, nil)
	if status != http.StatusOK || len(list(data, "items")) != 1 {
		t.Fatalf("我的合集不正确: %d %v", status, data)
	}
	status, _ = s.do(t, "DELETE", fmt.Sprintf("/api/series/%d", seriesID), readerToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("读者不应能删除他人合集，实际 %d", status)
	}
	status, _ = s.do(t, "DELETE", fmt.Sprintf("/api/series/%d", seriesID), ownerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("删除合集失败: %d", status)
	}
	status, data = s.do(t, "GET", fmt.Sprintf("/api/docs/%d", firstID), "", nil)
	if status != http.StatusOK || obj(data, "doc")["seriesID"] != nil {
		t.Fatalf("删除合集后文章应保留且解除归属: %d %v", status, data)
	}
}
