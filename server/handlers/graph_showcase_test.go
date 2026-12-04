package handlers_test

import (
	"net/http"
	"testing"
)

func TestGraphEdgeDirectionAndBidirectional(t *testing.T) {
	s := newTestAPI(t)
	owner, _ := s.register(t, "graphowner")

	create := func(title, content string, private bool) uint {
		status, data := s.do(t, "POST", "/api/docs", owner, map[string]any{
			"kind": "article", "title": title, "content": content, "status": "published", "private": private,
		})
		if status != http.StatusCreated {
			t.Fatalf("创建内容失败 %s: %d %v", title, status, data)
		}
		return uint(number(obj(data, "doc")["id"]))
	}

	a := create("节点甲", "正文引用 [[节点乙]]。", false)
	b := create("节点乙", "正文引用 [[节点甲]]。", false)
	c := create("节点丙", "单向引用 [[节点乙]]。", false)

	status, data := s.do(t, "GET", "/api/graph", "", nil)
	if status != http.StatusOK {
		t.Fatalf("图谱应 200: %d", status)
	}
	nodes := list(data, "nodes")
	if len(nodes) < 3 {
		t.Fatalf("应至少 3 个节点: %v", nodes)
	}
	edges := list(data, "edges")
	find := func(src, dst uint) map[string]any {
		for _, e := range edges {
			edge, _ := e.(map[string]any)
			if uint(number(edge["source"])) == src && uint(number(edge["target"])) == dst {
				return edge
			}
		}
		return nil
	}
	ab := find(a, b)
	ba := find(b, a)
	cb := find(c, b)
	if ab == nil || ba == nil {
		t.Fatalf("甲→乙 与 乙→甲 两条边都应存在: %v", edges)
	}
	if ab["bidirectional"] != true || ba["bidirectional"] != true {
		t.Fatalf("双向引用应标 bidirectional: ab=%v ba=%v", ab["bidirectional"], ba["bidirectional"])
	}
	if cb == nil || cb["bidirectional"] == true {
		t.Fatalf("丙→乙 是单向，不应标双向: %v", cb)
	}
}

func TestGraphRespectsVisibility(t *testing.T) {
	s := newTestAPI(t)
	owner, _ := s.register(t, "graphvis")

	// 文章的 private 不参与访问控制（见 DocList：kind=article 不套 hiddenDocIDs），
	// 真正会从公开读口径里消失的是私密 doc 子树。这里用 doc + 私密父级验证。
	status, data := s.do(t, "POST", "/api/docs", owner, map[string]any{
		"kind": "article", "title": "公开图谱文章", "content": "公开内容。", "status": "published",
	})
	if status != http.StatusCreated {
		t.Fatalf("创建公开文章失败: %d %v", status, data)
	}

	status, data = s.do(t, "POST", "/api/docs", owner, map[string]any{
		"kind": "doc", "title": "私密图谱父文档", "content": "私密内容。", "status": "published", "private": true,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建私密文档失败: %d %v", status, data)
	}
	privateID := uint(number(obj(data, "doc")["id"]))

	// 匿名访客看不到私密文档节点。
	status, data = s.do(t, "GET", "/api/graph", "", nil)
	if status != http.StatusOK {
		t.Fatalf("图谱应 200: %d", status)
	}
	for _, n := range list(data, "nodes") {
		node, _ := n.(map[string]any)
		if uint(number(node["id"])) == privateID {
			t.Fatalf("匿名访客不应看到私密节点 %d", privateID)
		}
	}
	// 作者本人可见私密文档节点。
	_, own := s.do(t, "GET", "/api/graph", owner, nil)
	found := false
	for _, n := range list(own, "nodes") {
		node, _ := n.(map[string]any)
		if uint(number(node["id"])) == privateID {
			found = true
		}
	}
	if !found {
		t.Fatal("作者应能在图谱里看到自己的私密文档节点")
	}
}

// 超过节点上限时必须置 truncated，且节点数不超过 200。
func TestGraphTruncatedFlag(t *testing.T) {
	s := newTestAPI(t)
	owner, _ := s.register(t, "graphmany")
	for i := 0; i < 205; i++ {
		status, data := s.do(t, "POST", "/api/docs", owner, map[string]any{
			"kind": "article", "title": "批量节点 " + itoa(uint(i)), "content": "内容 " + itoa(uint(i)), "status": "published",
		})
		if status != http.StatusCreated {
			t.Fatalf("批量创建失败: %d %v", status, data)
		}
	}
	_, data := s.do(t, "GET", "/api/graph", "", nil)
	if len(list(data, "nodes")) > 200 {
		t.Fatalf("节点数不应超过 200: %d", len(list(data, "nodes")))
	}
	if data["truncated"] != true {
		t.Fatalf("超过上限应置 truncated: %v", data["truncated"])
	}
}
