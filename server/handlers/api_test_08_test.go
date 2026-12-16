package handlers_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"folio/server/handlers"
	"folio/server/models"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestReprivatizeRevokesApprovedAccess(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "reprivowner")
	readerToken, readerID := s.register(t, "reprivreader")

	status, created := s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
		"kind": "doc", "title": "重新私密撤销测试", "content": "私密内容。", "status": "published", "private": true,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建私密文档失败: %d %v", status, created)
	}
	docID := uint(number(obj(created, "doc")["id"]))

	legacyRequest(t, s, docID, readerID)
	_, listData := s.do(t, "GET", "/api/me/access-requests", ownerToken, nil)
	requestID := uint(number(list(listData, "items")[0].(map[string]any)["id"]))
	if status, _ := s.do(t, "PUT", "/api/access-requests/"+itoa(requestID), ownerToken, map[string]string{"action": "approve"}); status != http.StatusOK {
		t.Fatalf("通过申请失败: %d", status)
	}
	if status, _ := s.do(t, "GET", "/api/docs/"+itoa(docID), readerToken, nil); status != http.StatusOK {
		t.Fatalf("获批读者此时应能访问，实际 %d", status)
	}

	// 先转公开再收回私密，走本次 false→true 的回收路径。
	setPrivate := func(private bool) {
		t.Helper()
		if status, data := s.do(t, "PUT", "/api/docs/"+itoa(docID), ownerToken, map[string]any{
			"kind": "doc", "title": "重新私密撤销测试", "content": "私密内容。", "status": "published", "private": private,
		}); status != http.StatusOK {
			t.Fatalf("更新 private=%v 失败: %d %v", private, status, data)
		}
	}
	setPrivate(false)
	if status, _ := s.do(t, "GET", "/api/docs/"+itoa(docID), readerToken, nil); status != http.StatusOK {
		t.Fatalf("文档公开期间应可访问，实际 %d", status)
	}
	setPrivate(true)

	if status, _ := s.do(t, "GET", "/api/docs/"+itoa(docID), readerToken, nil); status != http.StatusForbidden {
		t.Fatalf("重新私密后原获批读者应返回 403，实际 %d", status)
	}
	var request models.DocAccessRequest
	if err := s.api.DB.First(&request, requestID).Error; err != nil || request.Status != models.AccessCancelled || request.HandledAt == nil {
		t.Fatalf("重新私密后 approved 申请应变为 cancelled 并落处理时间: %v %+v", err, request)
	}
	var notice models.Notification
	if err := s.api.DB.Where("type = ? AND user_id = ?", models.NotifyAccessResult, readerID).Order("id DESC").First(&notice).Error; err != nil {
		t.Fatalf("读者没有收到授权失效通知: %v", err)
	}
	if !strings.Contains(notice.Content, "原授权已失效") {
		t.Fatalf("失效通知文案不正确: %+v", notice)
	}
}

func TestFavoritesSkipUnpublishedDocs(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "favdraftowner")
	readerToken, _ := s.register(t, "favdraftreader")

	status, created := s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
		"kind": "doc", "title": "收藏口径测试", "content": "正文内容。", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文档失败: %d %v", status, created)
	}
	docID := uint(number(obj(created, "doc")["id"]))
	if status, _ := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/favorite", readerToken, map[string]any{}); status != http.StatusOK {
		t.Fatalf("读者收藏失败: %d", status)
	}
	if status, data := s.do(t, "PUT", "/api/docs/"+itoa(docID), ownerToken, map[string]any{
		"kind": "doc", "title": "收藏口径测试", "content": "正文内容。", "status": "draft",
	}); status != http.StatusOK {
		t.Fatalf("文档转草稿失败: %d %v", status, data)
	}

	// 他人收藏：草稿不再出现在列表（点开必 404），且 total 与列表同口径归零，
	// 否则收藏角标数会大于实际条数、翻到第二页是空页。
	status, data := s.do(t, "GET", "/api/me/favorites", readerToken, nil)
	if status != http.StatusOK || len(list(data, "items")) != 0 || number(data["total"]) != 0 {
		t.Fatalf("他人收藏不应返回草稿且 total 应归零: %d %v", status, data)
	}
	// 作者自己收藏自己的草稿仍可见。
	if status, _ := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/favorite", ownerToken, map[string]any{}); status != http.StatusOK {
		t.Fatalf("作者收藏自己的草稿失败: %d", status)
	}
	status, data = s.do(t, "GET", "/api/me/favorites", ownerToken, nil)
	if status != http.StatusOK || !containsDoc(list(data, "items"), docID) {
		t.Fatalf("作者收藏应仍包含自己的草稿: %d %v", status, data)
	}
	if number(data["total"]) != float64(len(list(data, "items"))) {
		t.Fatalf("作者视角 total 应与条数一致: %v", data["total"])
	}
}

// 收藏多篇后把其中一篇转草稿：/me/favorites 的 total 与 items 条数必须一致，
// 且最后一页不出现空页（分页口径与列表口径一致）。
func TestMyFavoritesTotalMatchesItemsAfterUnpublish(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "favpageowner")
	readerToken, _ := s.register(t, "favpagereader")

	ids := make([]uint, 0, 5)
	for i := 0; i < 5; i++ {
		status, created := s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
			"kind": "doc", "title": "分页收藏 " + itoa(uint(i)), "content": "正文内容。", "status": "published",
		})
		if status != http.StatusCreated {
			t.Fatalf("创建文档 %d 失败: %d %v", i, status, created)
		}
		id := uint(number(obj(created, "doc")["id"]))
		ids = append(ids, id)
		if status, data := s.do(t, "POST", "/api/docs/"+itoa(id)+"/favorite", readerToken, map[string]any{}); status != http.StatusOK {
			t.Fatalf("收藏文档 %d 失败: %d %v", i, status, data)
		}
	}
	// 最新收藏的最后一篇转草稿：旧口径下它仍计入 total，导致第二页（pageSize=4）只剩 0 条。
	if status, data := s.do(t, "PUT", "/api/docs/"+itoa(ids[len(ids)-1]), ownerToken, map[string]any{
		"kind": "doc", "title": "分页收藏 4", "content": "正文内容。", "status": "draft",
	}); status != http.StatusOK {
		t.Fatalf("文档转草稿失败: %d %v", status, data)
	}

	status, page1 := s.do(t, "GET", "/api/me/favorites?page=1&pageSize=4", readerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("读取收藏第一页失败: %d %v", status, page1)
	}
	total := number(page1["total"])
	if total != 4 {
		t.Fatalf("他人收藏转草稿后 total 应为 4，实际 %v", total)
	}
	// pageSize=3、total=4：第二页应有且仅有 1 条，旧口径（total=5）会多出一页空页。
	status, page1 = s.do(t, "GET", "/api/me/favorites?page=1&pageSize=3", readerToken, nil)
	if status != http.StatusOK || len(list(page1, "items")) != 3 {
		t.Fatalf("第一页应满 3 条: %d %v", status, page1)
	}
	if got := number(page1["total"]); got != 4 {
		t.Fatalf("第一页 total 应为 4，实际 %v", got)
	}
	status, page2 := s.do(t, "GET", "/api/me/favorites?page=2&pageSize=3", readerToken, nil)
	if status != http.StatusOK || len(list(page2, "items")) != 1 {
		t.Fatalf("第二页应有剩余 1 条而非空页: %d %v", status, page2)
	}
	if got := number(page2["total"]); got != 4 {
		t.Fatalf("第二页 total 应与第一页一致为 4，实际 %v", got)
	}
	if !containsDoc(list(page2, "items"), ids[0]) {
		t.Fatalf("第二页应是最早收藏的文档 %d: %v", ids[0], page2)
	}
}

func TestCommentDeleteCleansNotifications(t *testing.T) {
	s := newTestAPI(t)
	authorToken, _ := s.register(t, "cdelauthor")
	oneToken, _ := s.register(t, "cdelone")
	twoToken, _ := s.register(t, "cdeltwo")

	status, created := s.do(t, "POST", "/api/docs", authorToken, map[string]any{
		"kind": "article", "title": "删评论清通知测试", "content": "正文内容。", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d %v", status, created)
	}
	docID := uint(number(obj(created, "doc")["id"]))

	status, root := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/comments", oneToken, map[string]any{"content": "根评论"})
	if status != http.StatusCreated {
		t.Fatalf("发根评论失败: %d %v", status, root)
	}
	rootID := uint(number(obj(root, "comment")["id"]))
	status, reply := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/comments", twoToken, map[string]any{"content": "回复评论", "parentID": rootID})
	if status != http.StatusCreated {
		t.Fatalf("回复评论失败: %d %v", status, reply)
	}
	replyID := uint(number(obj(reply, "comment")["id"]))

	// 评论通知落库时带 comment_id：作者收到的根评论通知、根评论作者收到的回复通知各自对应本条评论。
	var rootNotice models.Notification
	if err := s.api.DB.Where("type = ? AND comment_id = ?", models.NotifyComment, rootID).First(&rootNotice).Error; err != nil {
		t.Fatalf("作者没有收到带 comment_id 的评论通知: %v", err)
	}
	var replyNotice models.Notification
	if err := s.api.DB.Where("type = ? AND comment_id = ?", models.NotifyComment, replyID).First(&replyNotice).Error; err != nil {
		t.Fatalf("根评论作者没有收到带 comment_id 的回复通知: %v", err)
	}

	// 删根评论会级联删回复，两条评论对应的通知也必须清零。
	if status, _ := s.do(t, "DELETE", "/api/comments/"+itoa(rootID), oneToken, nil); status != http.StatusOK {
		t.Fatalf("删除根评论失败: %d", status)
	}
	var left int64
	s.api.DB.Model(&models.Notification{}).Where("comment_id IN ?", []uint{rootID, replyID}).Count(&left)
	if left != 0 {
		t.Fatalf("删除评论后仍残留 %d 条关联通知", left)
	}
}

func TestDocDeleteCleansHistoryAndReferences(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "deldocowner")
	readerToken, _ := s.register(t, "deldocreader")

	if status, data := s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
		"kind": "article", "title": "被引的文章", "content": "正文内容。", "status": "published",
	}); status != http.StatusCreated {
		t.Fatalf("创建被引文章失败: %d %v", status, data)
	}
	status, created := s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
		"kind": "article", "title": "引用的文章", "content": "详见 [[被引的文章]]。", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建引用文章失败: %d %v", status, created)
	}
	sourceID := uint(number(obj(created, "doc")["id"]))

	// 读者浏览生成浏览历史，正文 [[标题]] 生成反向引用行。
	if status, _ := s.do(t, "GET", "/api/docs/"+itoa(sourceID), readerToken, nil); status != http.StatusOK {
		t.Fatalf("读者浏览文档失败: %d", status)
	}
	var refs int64
	if err := s.api.DB.Model(&models.DocReference{}).Where("source_id = ?", sourceID).Count(&refs).Error; err != nil || refs == 0 {
		t.Fatalf("前提：应已生成反向引用行: %v refs=%d", err, refs)
	}
	var views int64
	s.api.DB.Model(&models.ViewHistory{}).Where("doc_id = ?", sourceID).Count(&views)
	if views == 0 {
		t.Fatalf("前提：应已生成浏览历史记录")
	}

	if status, _ := s.do(t, "DELETE", "/api/docs/"+itoa(sourceID), ownerToken, nil); status != http.StatusOK {
		t.Fatalf("删除文档失败: %d", status)
	}
	s.api.DB.Model(&models.ViewHistory{}).Where("doc_id = ?", sourceID).Count(&views)
	if views != 0 {
		t.Fatalf("删除文档后仍残留 %d 条浏览历史", views)
	}
	s.api.DB.Model(&models.DocReference{}).Where("source_id = ?", sourceID).Count(&refs)
	if refs != 0 {
		t.Fatalf("删除文档后仍残留 %d 条反向引用行", refs)
	}
}

func TestSearchCandidateKeepsOldTitleHit(t *testing.T) {
	s := newTestAPI(t)
	_, authorID := s.register(t, "candrank")

	// 标题命中的老文档：时间最早，纯时间排序的候选窗口会被下面的发布洪水占满。
	oldDoc := models.Document{
		Kind:     models.KindArticle,
		Title:    "vexquote 老记录",
		Abstract: "vexquote 相关摘要。",
		Content:  "记录 vexquote 的旧笔记。",
		Status:   models.StatusPublished,
		AuthorID: authorID,
	}
	oldDoc.CreatedAt = time.Now().Add(-72 * time.Hour)
	if err := s.api.DB.Create(&oldDoc).Error; err != nil {
		t.Fatalf("创建老文档失败: %v", err)
	}
	// 2050 篇只在正文提到关键词的新文档，超过候选上限 2000。
	flood := make([]models.Document, 0, 2050)
	base := time.Now().Add(-48 * time.Hour)
	for i := 0; i < 2050; i++ {
		doc := models.Document{
			Kind:     models.KindArticle,
			Title:    fmt.Sprintf("洪水文档 %04d", i),
			Content:  "正文顺带提到一次 vexquote。",
			Status:   models.StatusPublished,
			AuthorID: authorID,
		}
		doc.CreatedAt = base.Add(time.Duration(i) * time.Minute)
		flood = append(flood, doc)
	}
	if err := s.api.DB.CreateInBatches(&flood, 400).Error; err != nil {
		t.Fatalf("批量创建洪水文档失败: %v", err)
	}

	status, data := s.do(t, "GET", "/api/search?q=vexquote&pageSize=10", "", nil)
	if status != http.StatusOK {
		t.Fatalf("搜索失败: %d %v", status, data)
	}
	// 候选被截断时 total 收敛到实际候选数；同时验证上限已提到 2000。
	if number(data["total"]) != 2000 {
		t.Fatalf("候选上限应为 2000，total 应收敛到 2000: %v", data["total"])
	}
	items := list(data, "items")
	if len(items) == 0 {
		t.Fatalf("搜索无结果: %v", data)
	}
	// 修复前：标题命中的老文档被时间排序挤出候选窗口，根本不会出现在结果里。
	if uint(number(items[0].(map[string]any)["id"])) != oldDoc.ID {
		t.Fatalf("标题命中关键词的老文档应排在第一页首位: %v", items[0])
	}
}

func TestCommentReplyCapPerRoot(t *testing.T) {
	s := newTestAPI(t)
	token, uid := s.register(t, "replycap")
	status, created := s.do(t, "POST", "/api/docs", token, map[string]any{
		"kind": "doc", "title": "回复限额测试", "content": "正文。", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文档失败: %d %v", status, created)
	}
	docID := uint(number(obj(created, "doc")["id"]))

	mkRoot := func(content string) models.Comment {
		cm := models.Comment{DocID: docID, UserID: uid, Content: content}
		if err := s.api.DB.Create(&cm).Error; err != nil {
			t.Fatalf("创建根评论失败: %v", err)
		}
		return cm
	}
	rootA := mkRoot("根评论甲")
	rootB := mkRoot("根评论乙")
	aID, bID := rootA.ID, rootB.ID
	// 每根 60 条回复，按时间交错写入，绕过评论接口的用户级限流。
	replies := make([]models.Comment, 0, 120)
	for i := 0; i < 60; i++ {
		for _, pair := range []struct {
			rootID uint
			text   string
		}{{aID, "甲的回复"}, {bID, "乙的回复"}} {
			root := pair.rootID
			replies = append(replies, models.Comment{
				DocID: docID, UserID: uid, ParentID: &root,
				Content: fmt.Sprintf("%s %02d", pair.text, i),
			})
		}
	}
	if err := s.api.DB.CreateInBatches(&replies, 200).Error; err != nil {
		t.Fatalf("批量创建回复失败: %v", err)
	}

	status, data := s.do(t, "GET", "/api/docs/"+itoa(docID)+"/comments?pageSize=10", "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取评论失败: %d %v", status, data)
	}
	perRoot := map[uint]int{}
	for _, item := range list(data, "items") {
		m := item.(map[string]any)
		perRoot[uint(number(m["id"]))] = len(list(m, "replies"))
	}
	// 每根回复各截 50 条：后面的根不再被前排热门根的回复挤光。
	if got := perRoot[aID]; got != 50 {
		t.Fatalf("根评论甲的回复应截到每根上限 50，实际 %d", got)
	}
	if got := perRoot[bID]; got < 1 || got > 50 {
		t.Fatalf("根评论乙的回复不应被挤光且应 ≤50，实际 %d", got)
	}
}

func TestProfileCountsHideInheritedPrivateDocs(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "cntowner")
	viewerToken, _ := s.register(t, "cntviewer")

	create := func(body map[string]any) uint {
		status, data := s.do(t, "POST", "/api/docs", ownerToken, body)
		if status != http.StatusCreated {
			t.Fatalf("创建计数测试文档失败: %d %v", status, data)
		}
		return uint(number(obj(data, "doc")["id"]))
	}
	privateID := create(map[string]any{
		"kind": "doc", "title": "私密父页", "content": "私密内容。", "status": "published", "private": true,
	})
	inheritedID := create(map[string]any{
		"kind": "doc", "title": "私密下的公开页", "content": "公开内容。", "status": "published", "parentID": privateID,
	})
	publicID := create(map[string]any{
		"kind": "doc", "title": "普通公开页", "content": "公开内容。", "status": "published",
	})

	for _, id := range []uint{inheritedID, publicID} {
		if status, data := s.do(t, "POST", "/api/docs/"+itoa(id)+"/favorite", ownerToken, nil); status != http.StatusOK {
			t.Fatalf("收藏失败: %d %v", status, data)
		}
	}

	status, profileData := s.do(t, "GET", "/api/users/cntowner", viewerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("读取主页失败: %d %v", status, profileData)
	}
	counts := obj(profileData, "counts")
	// 访客视角与列表页同口径：私密父级下继承不可见的公开子页既不计入文档数，也不计入收藏数。
	if number(counts["docs"]) != 1 {
		t.Fatalf("访客看到的文档计数应只含普通公开页: %v", counts)
	}
	if counts["favorites"] != nil {
		t.Fatalf("访客不应看到收藏计数: %v", counts)
	}

	status, selfData := s.do(t, "GET", "/api/users/cntowner", ownerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("读取作者主页失败: %d %v", status, selfData)
	}
	selfCounts := obj(selfData, "counts")
	if number(selfCounts["docs"]) != 3 || selfCounts["favorites"] != nil {
		t.Fatalf("作者本人应看到完整计数: %v", selfCounts)
	}
}

func TestSiteAndRelatedUseTimeOrder(t *testing.T) {
	s := newTestAPI(t)
	_, authorID := s.register(t, "timeorder")

	// 90 篇高浏览老文档：旧口径 view_count DESC 会把首页小部件和相关候选池钉死在它们身上。
	base := time.Now().Add(-24 * time.Hour)
	fillers := make([]models.Document, 0, 90)
	for i := 0; i < 90; i++ {
		doc := models.Document{
			Kind:      models.KindDoc,
			Title:     fmt.Sprintf("热门旧档 %02d", i),
			Content:   "无关内容。",
			Tags:      []string{"无关标签"},
			Status:    models.StatusPublished,
			AuthorID:  authorID,
			ViewCount: 1000 + i,
		}
		doc.CreatedAt = base.Add(time.Duration(i) * time.Minute)
		fillers = append(fillers, doc)
	}
	if err := s.api.DB.CreateInBatches(&fillers, 100).Error; err != nil {
		t.Fatalf("批量创建填充文档失败: %v", err)
	}
	target := models.Document{
		Kind: models.KindDoc, Title: "同标签新档", Content: "与当前文档共享标签。",
		Tags: []string{"关联锚点"}, Status: models.StatusPublished, AuthorID: authorID, ViewCount: 0,
	}
	target.CreatedAt = base.Add(2 * time.Hour)
	if err := s.api.DB.Create(&target).Error; err != nil {
		t.Fatalf("创建目标文档失败: %v", err)
	}
	current := models.Document{
		Kind: models.KindDoc, Title: "当前文档", Content: "相关推荐的锚点页。",
		Tags: []string{"关联锚点"}, Status: models.StatusPublished, AuthorID: authorID, ViewCount: 0,
	}
	current.CreatedAt = base.Add(3 * time.Hour)
	if err := s.api.DB.Create(&current).Error; err != nil {
		t.Fatalf("创建当前文档失败: %v", err)
	}

	status, home := s.do(t, "GET", "/api/site", "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取站点首页失败: %d %v", status, home)
	}
	homeDocs := list(home, "docs")
	if len(homeDocs) < 2 {
		t.Fatalf("首页文档小部件应有内容: %v", homeDocs)
	}
	// 首页「最近更新」按时间倒序：最新两篇压过高浏览老档。
	if uint(number(homeDocs[0].(map[string]any)["id"])) != current.ID ||
		uint(number(homeDocs[1].(map[string]any)["id"])) != target.ID {
		t.Fatalf("首页文档应按时间倒序取: %v", homeDocs[:min(3, len(homeDocs))])
	}

	status, related := s.do(t, "GET", "/api/docs/"+itoa(current.ID)+"/related", "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取相关推荐失败: %d %v", status, related)
	}
	items := list(related, "items")
	if len(items) != 1 || uint(number(items[0].(map[string]any)["id"])) != target.ID {
		t.Fatalf("0 浏览的同标签新文档应进入按时间取的相关候选池: %v", items)
	}
}

// TestGzipCompressesJSON 验证文本响应在客户端声明 gzip 时被压缩，且解压后仍是合法 JSON。
func TestGzipCompressesJSON(t *testing.T) {
	s := newTestAPI(t)
	// 首页 JSON 必须有足够体积（>1KB）才会触发压缩阈值，先用几篇长摘要文档把响应撑大。
	token, _ := s.register(t, "gzipowner")
	longAbstract := strings.Repeat("用于触发压缩阈值的摘要文本。", 40)
	for i := 0; i < 4; i++ {
		status, created := s.do(t, "POST", "/api/docs", token, map[string]any{
			"kind": "doc", "title": fmt.Sprintf("压缩测试文档 %d", i), "abstract": longAbstract,
			"content": "正文", "status": "published",
		})
		if status != http.StatusCreated {
			t.Fatalf("创建压缩测试文档失败: %d %v", status, created)
		}
	}
	req := httptest.NewRequest("GET", "/api/site", nil)
	req.Host = "example.com"
	req.Header.Set("Accept-Encoding", "gzip")
	// 走真实路由 + gzip 中间件，确保 Content-Type 由 handler 侧写出。
	engine := gin.New()
	engine.Use(handlers.Gzip())
	s.api.Routes(engine)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)

	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("文本响应应被 gzip 压缩，实际 Content-Encoding=%q", got)
	}
	if got := rec.Header().Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
		t.Fatalf("压缩响应必须带 Vary: Accept-Encoding，实际 %q", got)
	}
	zr, err := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatalf("响应体不是合法 gzip: %v", err)
	}
	defer zr.Close()
	raw, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("解压失败: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("解压后不是合法 JSON: %v (%s)", err, raw)
	}
}

// TestGzipSkipsSmall 验证小于 1KB 的文本响应不压缩：压缩后的头开销反而更大。
func TestGzipSkipsSmall(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(handlers.Gzip())
	engine.GET("/tiny", func(c *gin.Context) {
		c.String(http.StatusOK, "ok")
	})
	req := httptest.NewRequest("GET", "/tiny", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("小响应不应压缩，实际 Content-Encoding=%q", got)
	}
	if rec.Body.String() != "ok" {
		t.Fatalf("小响应正文被破坏: %q", rec.Body.String())
	}
}

// TestGzipSkipsStreams 验证 WS 与 SSE 路径不压缩也不缓冲。
func TestGzipSkipsStreams(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(handlers.Gzip())
	written := func(c *gin.Context) { c.String(http.StatusOK, "stream") }
	engine.GET("/api/ws", written)
	engine.POST("/api/ai/ask/stream", written)
	for _, path := range []string{"/api/ws", "/api/ai/ask/stream"} {
		method := "GET"
		if path != "/api/ws" {
			method = "POST"
		}
		req := httptest.NewRequest(method, path, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		if got := rec.Header().Get("Content-Encoding"); got != "" {
			t.Fatalf("%s 不应压缩，实际 Content-Encoding=%q", path, got)
		}
		if rec.Body.String() != "stream" {
			t.Fatalf("%s 正文被破坏: %q", path, rec.Body.String())
		}
	}
}

// TestGzipSkipsUnsupported 验证未声明 gzip 的客户端拿到原样响应。
func TestGzipSkipsUnsupported(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(handlers.Gzip())
	engine.GET("/big", func(c *gin.Context) {
		c.String(http.StatusOK, strings.Repeat("文本", 2000))
	})
	req := httptest.NewRequest("GET", "/big", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("未声明 Accept-Encoding 不应压缩，实际 %q", got)
	}
}

// TestAssetsImmutableCache 验证 /assets 下的构建产物带一年不可变缓存头，且缺失文件仍是 404。
func TestAssetsImmutableCache(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "app-abc123.js"), []byte("console.log(1)"), 0o644); err != nil {
		t.Fatalf("写入测试静态文件失败: %v", err)
	}
	engine := gin.New()
	engine.GET("/assets/*filepath", handlers.StaticAssets(dir))

	req := httptest.NewRequest("GET", "/assets/app-abc123.js", nil)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("静态资源应返回 200，实际 %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") || !strings.Contains(got, "max-age=31536000") {
		t.Fatalf("静态资源应带长缓存头，实际 %q", got)
	}
	if body := rec.Body.String(); body != "console.log(1)" {
		t.Fatalf("静态资源正文异常: %q", body)
	}

	missing := httptest.NewRequest("GET", "/assets/nope.js", nil)
	rec = httptest.NewRecorder()
	engine.ServeHTTP(rec, missing)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("缺失静态资源应返回 404，实际 %d", rec.Code)
	}
}

// TestIndexETag304 验证首页 ETag 稳定，且命中 If-None-Match 时返回 304 无正文。
func TestIndexETag304(t *testing.T) {
	s := newTestAPI(t)
	dist := t.TempDir()
	index := `<!doctype html><html><head><!--folio:meta--><title>旧标题</title></head><body></body></html>`
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte(index), 0o644); err != nil {
		t.Fatalf("写入测试 index.html 失败: %v", err)
	}
	// 用真实引擎驱动：gin 在 handler 返回后才补写状态行，304 无正文依赖这一行为。
	engine := gin.New()
	engine.GET("/", func(c *gin.Context) { s.api.ServeIndex(c, dist) })
	fetch := func(etag string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("GET", "/", nil)
		req.Host = "example.com"
		if etag != "" {
			req.Header.Set("If-None-Match", etag)
		}
		engine.ServeHTTP(rec, req)
		return rec
	}

	first := fetch("")
	etag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || etag == "" {
		t.Fatalf("首页应返回 200 且带 ETag，实际 %d ETag=%q", first.Code, etag)
	}
	if !strings.HasPrefix(etag, `"`) || !strings.HasSuffix(etag, `"`) {
		t.Fatalf("ETag 必须用双引号包裹，实际 %q", etag)
	}
	if got := first.Header().Get("Cache-Control"); !strings.Contains(got, "no-cache") {
		t.Fatalf("首页仍需 no-cache，实际 %q", got)
	}

	second := fetch(etag)
	if second.Code != http.StatusNotModified {
		t.Fatalf("If-None-Match 命中应返回 304，实际 %d", second.Code)
	}
	if second.Body.Len() != 0 {
		t.Fatalf("304 响应不应带正文，实际 %q", second.Body.String())
	}
	if got := second.Header().Get("ETag"); got != etag {
		t.Fatalf("304 的 ETag 应与首次一致，实际 %q != %q", got, etag)
	}
}

// homeTestEngine 用临时 dist + 真实 gin 引擎驱动 ServeIndex，供首屏直出断言复用。
func homeTestEngine(t *testing.T, s *testAPI) *gin.Engine {
	t.Helper()
	dist := t.TempDir()
	index := `<!doctype html><html><head><!--folio:meta--><title>旧标题</title></head><body><div id="app"></div><script type="module" src="/assets/app.js"></script></body></html>`
	if err := os.WriteFile(filepath.Join(dist, "index.html"), []byte(index), 0o644); err != nil {
		t.Fatalf("写入测试 index.html 失败: %v", err)
	}
	engine := gin.New()
	engine.GET("/", func(c *gin.Context) { s.api.ServeIndex(c, dist) })
	engine.GET("/docs", func(c *gin.Context) { s.api.ServeIndex(c, dist) })
	return engine
}
