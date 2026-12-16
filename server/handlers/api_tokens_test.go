package handlers_test

import (
	"net/http"
	"testing"
)

// API 令牌：创建后能用 Bearer 直接调 staff 接口（替代浏览器会话），
// 且能列出、吊销；吊销后令牌立即失效。
func TestAPITokenCreateUseAndRevoke(t *testing.T) {
	s := newTestAPI(t)
	rootToken, _ := s.register(t, "tokroot")
	adminToken := s.promoteAdmin(t, rootToken, "tokstaff")

	status, created := s.do(t, "POST", "/api/me/api-tokens", adminToken, map[string]any{
		"label": "illustrated-book", "expiresInDays": 365,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建令牌失败: %d %v", status, created)
	}
	token, _ := created["token"].(string)
	if token == "" {
		t.Fatalf("创建令牌应返回明文 token: %v", created)
	}
	record := obj(created, "record")
	if record["label"] != "illustrated-book" {
		t.Fatalf("令牌记录应带 label: %v", record)
	}

	if code, _ := s.do(t, "POST", "/api/me/sessions/revoke-others", adminToken, nil); code != 200 {
		t.Fatal(code)
	}
	_, devices := s.do(t, "GET", "/api/me/sessions", adminToken, nil)
	for _, r := range list(devices, "items") {
		if r.(map[string]any)["kind"] == "api" {
			t.Fatal("令牌不应作为设备展示")
		}
	}
	status, pub := s.do(t, "GET", "/api/admin/projects", token, nil)
	if status != http.StatusOK {
		t.Fatalf("用令牌调 staff 接口应成功（管理员令牌）: %d %v", status, pub)
	}

	// 列表能看到这个令牌。
	_, list := s.do(t, "GET", "/api/me/api-tokens", adminToken, nil)
	if len(list["items"].([]any)) != 1 {
		t.Fatalf("令牌列表应有 1 条: %v", list)
	}
	id := uint(number(list["items"].([]any)[0].(map[string]any)["id"]))

	// 吊销后令牌立即失效。
	if status, _ := s.do(t, "DELETE", "/api/me/api-tokens/"+itoa(id), adminToken, nil); status != http.StatusOK {
		t.Fatalf("吊销失败: %d", status)
	}
	status, _ = s.do(t, "GET", "/api/me/api-tokens", token, nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("吊销后令牌应失效（401），实际 %d", status)
	}
}

func TestReaderCanOnlyManageExistingTokens(t *testing.T) {
	s := newTestAPI(t)
	owner, _ := s.register(t, "tokenowner")
	reader, id := s.register(t, "tokenreader")
	path := "/api/me/api-tokens"
	payload := map[string]any{"label": "old", "expiresInDays": 30}
	if code, _ := s.do(t, "POST", path, reader, payload); code != 403 {
		t.Fatal(code)
	}
	rolePath := "/api/admin/users/" + itoa(id) + "/role"
	change := func(role string) {
		if code, _ := s.do(t, "PUT", rolePath, owner, map[string]any{"role": role}); code != 200 {
			t.Fatal(code)
		}
	}
	change("admin")
	code, created := s.do(t, "POST", path, reader, payload)
	if code != 201 {
		t.Fatal(code)
	}
	change("user")
	if code, _ := s.do(t, "POST", path, reader, payload); code != 403 {
		t.Fatal(code)
	}
	code, rows := s.do(t, "GET", path, reader, nil)
	if code != 200 || len(list(rows, "items")) != 1 {
		t.Fatal(code)
	}
	if code, _ := s.do(t, "DELETE", path+"/"+itoa(uint(number(obj(created, "record")["id"]))), reader, nil); code != 200 {
		t.Fatal(code)
	}
}
