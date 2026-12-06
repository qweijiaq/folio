package handlers_test

import (
	"net/http"
	"sync"
	"testing"
)

// 点赞/收藏的计数必须是原子增减：
//   - 重复点赞（并发或双击）只应记 1，不能因为唯一键冲突变成 500，也不能把计数叠上去；
//   - 取消后计数回到 0，且不会因为历史漂移减成负数。
// 这是第 5 条（MySQL RR 下 COUNT 回写读到旧快照）的黑盒守卫。
func TestDocLikeIdempotentAndAtomic(t *testing.T) {
	s := newTestAPI(t)
	authorToken, _ := s.register(t, "likeauthor")
	status, created := s.do(t, "POST", "/api/docs", authorToken, map[string]any{
		"kind": "article", "title": "点赞原子性", "content": "x", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d", status)
	}
	docID := uint(number(obj(created, "doc")["id"]))

	readerToken, _ := s.register(t, "likereader")

	// 并发打同一个 toggle 接口，终态本就不确定（偶数次等于取消）；
	// 真正要守的是两件事：① 不能有唯一键冲突导致的 500；② 计数必须与实际点赞行数一致，
	// 不能因为 RR 下 COUNT 读到旧快照而漂移。
	var wg sync.WaitGroup
	codes := make([]int, 12)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			code, _ := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/like", readerToken, nil)
			codes[i] = code
		}(i)
	}
	wg.Wait()
	for i, code := range codes {
		if code != http.StatusOK {
			t.Fatalf("第 %d 次并发点赞返回 %d，期望 200", i, code)
		}
	}
	var rows int64
	if err := s.api.DB.Table("likes").Where("doc_id = ?", docID).Count(&rows).Error; err != nil {
		t.Fatalf("统计点赞行失败: %v", err)
	}
	status, detail := s.do(t, "GET", "/api/docs/"+itoa(docID), readerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("读取文章失败: %d", status)
	}
	if got := int64(number(detail["doc"].(map[string]any)["likeCount"])); got != rows {
		t.Fatalf("冗余计数 %v 与实际点赞行 %d 不一致", got, rows)
	}

	// 并发后的状态不确定，先按当前状态归一，再验证 toggle 的翻面与计数一致性。
	currentLiked := detail["liked"] == true
	flip := func(expect bool) {
		t.Helper()
		status, res := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/like", readerToken, nil)
		want := 0
		if expect {
			want = 1
		}
		if status != http.StatusOK || res["liked"] != expect || int(number(res["likeCount"])) != want {
			t.Fatalf("翻面点赞期望 liked=%v count=%d: %d %v", expect, want, status, res)
		}
	}
	// 从当前态翻一次，再翻回来，验证两个方向都幂等且计数不漂移。
	flip(!currentLiked)
	flip(currentLiked)
}

func TestDocFavoriteMovesWithoutDoubleCount(t *testing.T) {
	s := newTestAPI(t)
	authorToken, _ := s.register(t, "favauthor")
	status, created := s.do(t, "POST", "/api/docs", authorToken, map[string]any{
		"kind": "article", "title": "收藏原子性", "content": "x", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d", status)
	}
	docID := uint(number(obj(created, "doc")["id"]))
	readerToken, _ := s.register(t, "favreader")

	status, fav := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/favorite", readerToken, nil)
	if status != http.StatusOK || number(fav["favoriteCount"]) != 1 {
		t.Fatalf("首次收藏应计数 1: %d %v", status, fav)
	}
	// 换个收藏夹：仍是同一条收藏，计数保持 1（旧实现会重新 COUNT，这里主要防重复插）。
	status, mv := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/favorite", readerToken, map[string]any{"folderID": 0})
	if status != http.StatusOK || number(mv["favoriteCount"]) != 1 {
		t.Fatalf("重复收藏不应叠加计数: %d %v", status, mv)
	}
	// 取消 → 0。
	status, unfav := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/favorite", readerToken, nil)
	if status != http.StatusOK || number(unfav["favoriteCount"]) != 0 {
		t.Fatalf("取消收藏后应为 0: %d %v", status, unfav)
	}
}

// 评论点赞同样必须幂等：并发重复点赞只记 1。
func TestCommentLikeIdempotent(t *testing.T) {
	s := newTestAPI(t)
	authorToken, _ := s.register(t, "clikeauthor")
	status, created := s.do(t, "POST", "/api/docs", authorToken, map[string]any{
		"kind": "article", "title": "评论点赞", "content": "x", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建文章失败: %d", status)
	}
	docID := uint(number(obj(created, "doc")["id"]))
	readerToken, _ := s.register(t, "clikereader")
	status, commented := s.do(t, "POST", "/api/docs/"+itoa(docID)+"/comments", readerToken, map[string]any{"content": "来点个赞"})
	if status != http.StatusCreated {
		t.Fatalf("评论失败: %d", status)
	}
	commentID := uint(number(obj(commented, "comment")["id"]))

	// 并发 toggle：只要没有 500、计数等于实际行数即可。
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			code, _ := s.do(t, "POST", "/api/comments/"+itoa(commentID)+"/like", authorToken, nil)
			if code != http.StatusOK {
				t.Errorf("并发点赞评论返回 %d", code)
			}
		}()
	}
	wg.Wait()

	var rows int64
	if err := s.api.DB.Table("comment_likes").Where("comment_id = ?", commentID).Count(&rows).Error; err != nil {
		t.Fatalf("统计评论点赞行失败: %v", err)
	}

	status, list := s.do(t, "GET", "/api/docs/"+itoa(docID)+"/comments", authorToken, nil)
	if status != http.StatusOK {
		t.Fatalf("评论列表失败: %d", status)
	}
	items := list["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("应有 1 条根评论，实际 %d", len(items))
	}
	if got := int64(number(items[0].(map[string]any)["likeCount"])); got != rows {
		t.Fatalf("评论冗余计数 %v 与实际点赞行 %d 不一致", got, rows)
	}
}
