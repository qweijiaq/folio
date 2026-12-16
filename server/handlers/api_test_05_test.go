package handlers_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"folio/server/config"
	"folio/server/models"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStorageSettingsEnvFallback(t *testing.T) {
	s := newTestAPI(t, func(cfg *config.Config) {
		cfg.StorageProvider = "qiniu"
		cfg.QiniuAccessKey = "env-access"
		cfg.QiniuSecretKey = "env-secret"
		cfg.QiniuBucket = "env-bucket"
		cfg.QiniuDomain = "cdn.env.example.com"
		cfg.QiniuPrefix = "env"
	})
	token, _ := s.register(t, "envstorage")
	status, data := s.do(t, "GET", "/api/admin/storage", token, nil)
	if status != http.StatusOK {
		t.Fatalf("读取环境变量存储配置失败: %d %v", status, data)
	}
	storage := obj(data, "storage")
	if storage["source"] != "env" || storage["active"] != "qiniu" || storage["hasAccessKey"] != true {
		t.Fatalf("环境变量配置未正确显示: %v", storage)
	}
	status, data = s.do(t, "PUT", "/api/admin/storage", token, map[string]any{
		"provider":    "local",
		"qiniuBucket": "env-bucket",
		"qiniuDomain": "https://cdn.env.example.com",
		"qiniuPrefix": "env",
	})
	if status != http.StatusOK || obj(data, "storage")["active"] != "local" {
		t.Fatalf("从环境变量切换本地失败: %d %v", status, data)
	}
	if obj(data, "storage")["source"] != "database" {
		t.Fatalf("保存后应以数据库配置为准: %v", data)
	}
}

func TestStorageSettingsRejectsIncomplete(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "incompletestorage")
	status, _ := s.do(t, "PUT", "/api/admin/storage", token, map[string]any{
		"provider":    "qiniu",
		"qiniuBucket": "bucket",
		"qiniuDomain": "cdn.example.com",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("缺少七牛密钥时应拒绝，实际 %d", status)
	}
}

func TestAIHelpRetrievalAndModes(t *testing.T) {
	var calls int
	var seenBody string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		body, _ := io.ReadAll(r.Body)
		seenBody = string(body)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"msg_help","type":"message","role":"assistant","model":"claude-sonnet-5-5","content":[{"type":"text","text":"按步骤操作即可。"}],"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":10,"output_tokens":10}}`)
	}))
	defer fake.Close()

	s := newTestAPI(t, func(cfg *config.Config) { cfg.AIBaseURL = fake.URL })
	adminToken, _ := s.register(t, "helpstaff")
	readerToken, _ := s.register(t, "helpreader")

	status, answer := s.do(t, "POST", "/api/ai/ask", readerToken, map[string]any{
		"question": "怎么邀请注册？", "apiKey": "user-secret-key", "model": "claude-sonnet-5-5",
	})
	if status != http.StatusOK {
		t.Fatalf("帮助问答失败: %d %v", status, answer)
	}
	foundHelp := false
	for _, item := range list(answer, "sources") {
		source := item.(map[string]any)
		if source["kind"] == "help" && source["title"] == "邀请注册与管理员建号" {
			foundHelp = true
		}
	}
	if !foundHelp {
		t.Fatalf("应检索到邀请注册的站点帮助: %v", answer["sources"])
	}
	if !strings.Contains(seenBody, "邀请码") || !strings.Contains(seenBody, "站点帮助") {
		t.Fatalf("请求上下文应包含站点帮助: %s", seenBody)
	}

	calls = 0
	status, answer = s.do(t, "POST", "/api/ai/ask", readerToken, map[string]any{
		"question": "第一个问题：火星土壤的化学成分是什么？", "apiKey": "user-secret-key", "model": "claude-sonnet-5-5", "mode": "strict",
	})
	if status != http.StatusOK || calls != 0 {
		t.Fatalf("严格模式无资料时不应调用上游: status=%d calls=%d %v", status, calls, answer)
	}
	if len(list(answer, "sources")) != 0 {
		t.Fatalf("严格模式无资料时不应返回来源: %v", answer)
	}

	calls = 0
	status, answer = s.do(t, "POST", "/api/ai/ask", readerToken, map[string]any{
		"question": "第一个问题：火星土壤的化学成分是什么？", "apiKey": "user-secret-key", "model": "claude-sonnet-5-5", "mode": "expanded",
	})
	if status != http.StatusOK || calls != 1 {
		t.Fatalf("通用知识模式应调用上游: status=%d calls=%d %v", status, calls, answer)
	}
	if !strings.Contains(seenBody, "没有检索到站内资料") {
		t.Fatalf("通用知识模式上下文不正确: %s", seenBody)
	}

	status, answer = s.do(t, "POST", "/api/ai/ask", readerToken, map[string]any{
		"question": "七牛云存储怎么配置？", "apiKey": "user-secret-key", "model": "claude-sonnet-5-5", "mode": "expanded",
		"history": []map[string]string{
			{"role": "user", "content": "先问一句"},
			{"role": "assistant", "content": "先答一句"},
		},
	})
	if status != http.StatusOK {
		t.Fatalf("带历史问答失败: %d %v", status, answer)
	}
	for _, item := range list(answer, "sources") {
		source := item.(map[string]any)
		if source["kind"] == "help" && source["title"] == "存储设置" {
			t.Fatalf("普通读者不应检索到管理员存储帮助: %v", answer["sources"])
		}
	}
	if !strings.Contains(seenBody, "先问一句") || !strings.Contains(seenBody, "先答一句") {
		t.Fatalf("多轮历史没有传给模型: %s", seenBody)
	}

	status, answer = s.do(t, "POST", "/api/ai/ask", adminToken, map[string]any{
		"question": "七牛云存储怎么配置？", "apiKey": "user-secret-key", "model": "claude-sonnet-5-5",
	})
	if status != http.StatusOK {
		t.Fatalf("管理员帮助问答失败: %d %v", status, answer)
	}
	foundStaffHelp := false
	for _, item := range list(answer, "sources") {
		source := item.(map[string]any)
		if source["kind"] == "help" && source["title"] == "存储设置" {
			foundStaffHelp = true
		}
	}
	if !foundStaffHelp {
		t.Fatalf("管理员应检索到存储设置帮助: %v", answer["sources"])
	}

	status, meta := s.do(t, "GET", "/api/ai/meta", readerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("读取 AI 知识库信息失败: %d %v", status, meta)
	}
	if number(obj(meta, "knowledge")["help"]) <= 0 || len(list(meta, "modes")) != 2 {
		t.Fatalf("AI 知识库信息不完整: %v", meta)
	}
}

func TestSiteFeaturesCatalog(t *testing.T) {
	s := newTestAPI(t)
	status, data := s.do(t, "GET", "/api/site/features", "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取站点功能目录失败: %d %v", status, data)
	}
	catalog := obj(data, "catalog")
	// 公开目录整体隐藏「管理与运营」「部署与数据」两个后台分组，
	// 因此数量上限低于原始数据的 9 组；这里只守住内容侧的分组仍在。
	if catalog["version"] == "" || len(list(catalog, "categories")) < 7 {
		t.Fatalf("站点功能目录不完整: %v", catalog)
	}
	found := false
	for _, item := range list(catalog, "categories") {
		category := item.(map[string]any)
		for _, f := range list(category, "features") {
			feature := f.(map[string]any)
			if feature["id"] == "invite-register" {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("站点功能目录缺少邀请注册")
	}
}

func TestSiteFeaturesPublicOnly(t *testing.T) {
	s := newTestAPI(t)
	status, data := s.do(t, "GET", "/api/site/features", "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取站点功能目录失败: %d %v", status, data)
	}
	catalog := obj(data, "catalog")

	staffIDs := map[string]bool{"dashboard": true, "storage-settings": true, "docker-deploy": true}
	var ids, titles, details []string
	for _, item := range list(catalog, "categories") {
		category := item.(map[string]any)
		if category["id"] == "admin" || category["id"] == "operations" {
			t.Fatalf("公开目录不应包含后台分组: %v", category["id"])
		}
		for _, f := range list(category, "features") {
			feature := f.(map[string]any)
			id, _ := feature["id"].(string)
			title, _ := feature["title"].(string)
			if feature["audience"] == "staff" || staffIDs[id] {
				t.Fatalf("公开目录泄露了后台条目: %s %s", id, title)
			}
			ids = append(ids, id)
			titles = append(titles, title)
			for _, d := range list(feature, "details") {
				text, _ := d.(string)
				details = append(details, text)
			}
		}
	}
	// 标题与正文里都不能出现「管理后台 / 存储设置」这类后台措辞。
	blob := strings.Join(append(append([]string{}, titles...), details...), "\n")
	for _, banned := range []string{"管理后台", "存储设置"} {
		if strings.Contains(blob, banned) {
			t.Fatalf("公开目录含有后台措辞「%s」", banned)
		}
	}
	// 公开能力不能因为过滤而整体消失。
	if len(ids) < 40 {
		t.Fatalf("公开条目过少: %d", len(ids))
	}
}

func TestAIAskStream(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "user-stream-key" {
			t.Errorf("流式请求没有使用用户 Key: %q", r.Header.Get("x-api-key"))
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, "event: message_start\n")
		fmt.Fprint(w, `data: {"type":"message_start","message":{"id":"msg_stream","type":"message","role":"assistant","model":"claude-sonnet-5-5","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":10,"output_tokens":0}}}`+"\n\n")
		fmt.Fprint(w, "event: content_block_start\n")
		fmt.Fprint(w, `data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`+"\n\n")
		fmt.Fprint(w, "event: content_block_delta\n")
		fmt.Fprint(w, `data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"流式"}}`+"\n\n")
		fmt.Fprint(w, "event: content_block_delta\n")
		fmt.Fprint(w, `data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"回答"}}`+"\n\n")
		fmt.Fprint(w, "event: content_block_stop\n")
		fmt.Fprint(w, `data: {"type":"content_block_stop","index":0}`+"\n\n")
		fmt.Fprint(w, "event: message_delta\n")
		fmt.Fprint(w, `data: {"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":2}}`+"\n\n")
		fmt.Fprint(w, "event: message_stop\n")
		fmt.Fprint(w, `data: {"type":"message_stop"}`+"\n\n")
	}))
	defer fake.Close()

	s := newTestAPI(t, func(cfg *config.Config) { cfg.AIBaseURL = fake.URL })
	readerToken, _ := s.register(t, "streamreader")
	payload, _ := json.Marshal(map[string]any{
		"question": "怎么邀请注册？", "apiKey": "user-stream-key", "model": "claude-sonnet-5-5",
	})
	req := httptest.NewRequest("POST", "/api/ai/ask/stream", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+readerToken)
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("流式问答失败: %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"event: meta", "邀请注册与管理员建号", "event: delta", "流式", "回答", "event: done"} {
		if !strings.Contains(body, want) {
			t.Fatalf("流式响应缺少 %q: %s", want, body)
		}
	}
}

func TestAIAskStreamOpenAICompatible(t *testing.T) {
	var seenAuth string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"兼容"}}]}`+"\n\n")
		fmt.Fprint(w, `data: {"choices":[{"delta":{"content":"流式"}}]}`+"\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer fake.Close()

	s := newTestAPI(t, func(cfg *config.Config) { cfg.DeepSeekBaseURL = fake.URL })
	readerToken, _ := s.register(t, "streamcompat")
	payload, _ := json.Marshal(map[string]any{
		"question": "怎么邀请注册？", "apiKey": "user-compat-key", "provider": "deepseek", "model": "deepseek-chat",
	})
	req := httptest.NewRequest("POST", "/api/ai/ask/stream", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+readerToken)
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("兼容流式问答失败: %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if seenAuth != "Bearer user-compat-key" {
		t.Fatalf("兼容流式请求没有使用用户 Key: %q", seenAuth)
	}
	for _, want := range []string{"event: meta", "event: delta", "兼容", "流式", "event: done"} {
		if !strings.Contains(body, want) {
			t.Fatalf("兼容流式响应缺少 %q: %s", want, body)
		}
	}
}

func TestAccessSettings(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "accessowner")

	status, data := s.do(t, "GET", "/api/admin/access", token, nil)
	if status != http.StatusOK {
		t.Fatalf("读取注册设置失败: %d %v", status, data)
	}
	if data["allowRegister"] != true || data["qqLogin"] != false || data["qqConfigured"] != false {
		t.Fatalf("默认注册设置不正确: %v", data)
	}

	status, data = s.do(t, "PUT", "/api/admin/access", token, map[string]any{
		"allowRegister": false, "qqLogin": true,
	})
	if status != http.StatusBadRequest {
		t.Fatalf("未配置凭据时不应允许开启 QQ 登录: %d %v", status, data)
	}

	status, data = s.do(t, "PUT", "/api/admin/access", token, map[string]any{
		"allowRegister": false, "qqLogin": false,
	})
	if status != http.StatusOK || obj(data, "access")["allowRegister"] != false {
		t.Fatalf("保存注册开关失败: %d %v", status, data)
	}

	// 保存其他站点设置时，不应把未提交的注册开关重置。
	status, data = s.do(t, "PUT", "/api/admin/settings", token, map[string]any{
		"siteName": "测试站", "siteDesc": "描述", "siteOwner": "tester", "loginCaptcha": false,
	})
	if status != http.StatusOK || obj(data, "settings")["allowRegister"] != false {
		t.Fatalf("更新站点设置不应重置注册开关: %d %v", status, data)
	}

	status, _ = s.do(t, "POST", "/api/auth/register", "", map[string]string{
		"username": "closedreader", "nickname": "closedreader", "email": "closed@example.com", "password": "password123",
	})
	if status != http.StatusForbidden {
		t.Fatalf("关闭注册后新用户应被拒绝，实际 %d", status)
	}
}

func TestQQLoginSwitch(t *testing.T) {
	s := newTestAPI(t, func(cfg *config.Config) {
		cfg.QQAppID = "qq-app"
		cfg.QQAppKey = "qq-key"
		cfg.QQRedirect = "http://example.com/api/auth/qq/callback"
	})
	token, _ := s.register(t, "qqswitch")

	status, data := s.do(t, "GET", "/api/admin/access", token, nil)
	if status != http.StatusOK || data["qqConfigured"] != true || data["qqLogin"] != true {
		t.Fatalf("配置凭据后 QQ 登录应默认开启: %d %v", status, data)
	}
	status, data = s.do(t, "GET", "/api/auth/qq/status", "", nil)
	if status != http.StatusOK || data["enabled"] != true {
		t.Fatalf("QQ 登录状态应为开启: %d %v", status, data)
	}

	status, data = s.do(t, "PUT", "/api/admin/access", token, map[string]any{
		"allowRegister": true, "qqLogin": false,
	})
	if status != http.StatusOK {
		t.Fatalf("关闭 QQ 登录失败: %d %v", status, data)
	}
	status, data = s.do(t, "GET", "/api/auth/qq/status", "", nil)
	if status != http.StatusOK || data["enabled"] != false {
		t.Fatalf("QQ 登录状态应为关闭: %d %v", status, data)
	}
	status, _ = s.do(t, "GET", "/api/auth/qq/url", "", nil)
	if status != http.StatusServiceUnavailable {
		t.Fatalf("关闭后 QQ 授权入口应不可用，实际 %d", status)
	}

	status, data = s.do(t, "PUT", "/api/admin/access", token, map[string]any{
		"allowRegister": true, "qqLogin": true,
	})
	if status != http.StatusOK {
		t.Fatalf("重新开启 QQ 登录失败: %d %v", status, data)
	}
	status, data = s.do(t, "GET", "/api/auth/qq/status", "", nil)
	if status != http.StatusOK || data["enabled"] != true {
		t.Fatalf("QQ 登录状态应重新开启: %d %v", status, data)
	}
}

func TestTagCountsByKind(t *testing.T) {
	s := newTestAPI(t)
	token, _ := s.register(t, "tagcountowner")
	for _, doc := range []map[string]any{
		{"kind": "article", "title": "带共用标签的文章", "content": "正文", "tags": []string{"共用"}, "status": "published"},
		{"kind": "doc", "title": "带共用标签的文档", "content": "正文", "tags": []string{"共用"}, "status": "published"},
		{"kind": "article", "title": "只有文章标签", "content": "正文", "tags": []string{"只文章"}, "status": "published"},
	} {
		status, created := s.do(t, "POST", "/api/docs", token, doc)
		if status != http.StatusCreated {
			t.Fatalf("创建标签测试内容失败: %d %v", status, created)
		}
	}
	counts := func(query string) map[string]int {
		status, data := s.do(t, "GET", "/api/tags"+query, "", nil)
		if status != http.StatusOK {
			t.Fatalf("读取标签失败: %d %v", status, data)
		}
		out := map[string]int{}
		for _, item := range list(data, "items") {
			tag := item.(map[string]any)
			out[tag["name"].(string)] = int(number(tag["count"]))
		}
		return out
	}
	articles := counts("?kind=article")
	if articles["共用"] != 1 || articles["只文章"] != 1 {
		t.Fatalf("文章标签计数不正确: %v", articles)
	}
	docs := counts("?kind=doc")
	if docs["共用"] != 1 || docs["只文章"] != 0 {
		t.Fatalf("文档标签计数不正确: %v", docs)
	}
	all := counts("")
	if all["共用"] != 2 {
		t.Fatalf("全站标签计数不正确: %v", all)
	}
}

func TestAIKeysPersistence(t *testing.T) {
	var seenKey string
	var calls int
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		seenKey = r.Header.Get("x-api-key")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"msg_key","type":"message","role":"assistant","model":"claude-sonnet-5-5","content":[{"type":"text","text":"已使用保存的 Key。"}],"stop_reason":"end_turn","stop_sequence":null,"usage":{"input_tokens":10,"output_tokens":10}}`)
	}))
	defer fake.Close()

	s := newTestAPI(t, func(cfg *config.Config) { cfg.AIBaseURL = fake.URL })
	token, _ := s.register(t, "keyowner")
	status, data := s.do(t, "GET", "/api/ai/keys", token, nil)
	if status != http.StatusOK {
		t.Fatalf("读取已保存 Key 失败: %d %v", status, data)
	}
	if saved := obj(data, "saved"); len(saved) != 0 {
		t.Fatalf("初始不应有保存的 Key: %v", data)
	}

	status, data = s.do(t, "PUT", "/api/ai/keys", token, map[string]string{
		"provider": "anthropic", "apiKey": "stored-user-key",
	})
	if status != http.StatusOK {
		t.Fatalf("保存 AI Key 失败: %d %v", status, data)
	}
	var row models.AIProviderKey
	if err := s.api.DB.Where("provider = ?", "anthropic").First(&row).Error; err != nil {
		t.Fatalf("读取 AI Key 记录失败: %v", err)
	}
	if !strings.HasPrefix(row.Key, "enc:v1:") || strings.Contains(row.Key, "stored-user-key") {
		t.Fatalf("AI Key 应加密保存: %s", row.Key)
	}
	status, data = s.do(t, "GET", "/api/ai/keys", token, nil)
	if status != http.StatusOK || obj(data, "saved")["anthropic"] != true {
		t.Fatalf("已保存 Key 状态不正确: %d %v", status, data)
	}

	status, answer := s.do(t, "POST", "/api/ai/ask", token, map[string]string{
		"question": "怎么邀请注册？", "model": "claude-sonnet-5-5",
	})
	if status != http.StatusOK || calls != 1 || seenKey != "stored-user-key" {
		t.Fatalf("应使用已保存的 Key: status=%d calls=%d key=%q %v", status, calls, seenKey, answer)
	}

	status, data = s.do(t, "DELETE", "/api/ai/keys/anthropic", token, nil)
	if status != http.StatusOK || obj(data, "saved")["anthropic"] == true {
		t.Fatalf("删除已保存 Key 失败: %d %v", status, data)
	}
	status, _ = s.do(t, "POST", "/api/ai/ask", token, map[string]string{
		"question": "怎么邀请注册？", "model": "claude-sonnet-5-5",
	})
	if status != http.StatusBadRequest || calls != 1 {
		t.Fatalf("删除后缺少 Key 应拒绝，实际 status=%d calls=%d", status, calls)
	}

	reader, _ := s.register(t, "keyreader")
	status, data = s.do(t, "GET", "/api/ai/keys", reader, nil)
	if status != http.StatusOK || len(obj(data, "saved")) != 0 {
		t.Fatalf("用户之间不应共享 Key: %d %v", status, data)
	}
	status, _ = s.do(t, "PUT", "/api/ai/keys", token, map[string]string{"provider": "unknown", "apiKey": "stored-user-key"})
	if status != http.StatusBadRequest {
		t.Fatalf("未知服务商应拒绝，实际 %d", status)
	}
}

func TestPrivateDocuments(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "privacyowner")
	readerToken, _ := s.register(t, "privacyreader")

	create := func(body map[string]any) uint {
		status, data := s.do(t, "POST", "/api/docs", ownerToken, body)
		if status != http.StatusCreated {
			t.Fatalf("创建私密测试文档失败: %d %v", status, data)
		}
		return uint(number(obj(data, "doc")["id"]))
	}

	privateRoot := create(map[string]any{
		"kind": "doc", "title": "量子土豆根", "content": "量子土豆根的私密内容。",
		"tags": []string{"私密测试"}, "status": "published", "private": true,
	})
	publicChild := create(map[string]any{
		"kind": "doc", "title": "私密根下的公开子文档", "content": "子文档内容。",
		"status": "published", "parentID": privateRoot, "private": false,
	})
	publicParent := create(map[string]any{
		"kind": "doc", "title": "公开父文档", "content": "公开父文档内容。",
		"status": "published", "private": false,
	})
	privateChild := create(map[string]any{
		"kind": "doc", "title": "公开父下的私密子文档", "content": "私密子文档内容。",
		"status": "published", "parentID": publicParent, "private": true,
	})

	listIDs := func(token string) map[uint]bool {
		status, data := s.do(t, "GET", "/api/docs?kind=doc&pageSize=100", token, nil)
		if status != http.StatusOK {
			t.Fatalf("读取文档列表失败: %d %v", status, data)
		}
		ids := map[uint]bool{}
		for _, item := range list(data, "items") {
			ids[uint(number(item.(map[string]any)["id"]))] = true
		}
		return ids
	}
	readerIDs := listIDs(readerToken)
	if readerIDs[privateRoot] || readerIDs[publicChild] || readerIDs[privateChild] {
		t.Fatalf("读者不应看到私密文档或私密父级下的子文档: %v", readerIDs)
	}
	if !readerIDs[publicParent] {
		t.Fatalf("公开父文档应可见: %v", readerIDs)
	}
	ownerIDs := listIDs(ownerToken)
	for _, id := range []uint{privateRoot, publicChild, publicParent, privateChild} {
		if !ownerIDs[id] {
			t.Fatalf("作者应看到自己的文档 %d: %v", id, ownerIDs)
		}
	}

	for _, id := range []uint{privateRoot, publicChild, privateChild} {
		status, _ := s.do(t, "GET", fmt.Sprintf("/api/docs/%d", id), readerToken, nil)
		if status != http.StatusForbidden {
			t.Fatalf("读者访问私密文档 %d 应返回 403 并提供申请入口，实际 %d", id, status)
		}
	}
	status, _ := s.do(t, "GET", fmt.Sprintf("/api/docs/%d", privateRoot), ownerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("作者应能访问自己的私密文档，实际 %d", status)
	}
	status, _ = s.do(t, "GET", fmt.Sprintf("/api/docs/%d", publicParent), "", nil)
	if status != http.StatusOK {
		t.Fatalf("公开父文档应允许匿名访问，实际 %d", status)
	}

	status, treeData := s.do(t, "GET", "/api/doc-tree", "", nil)
	if status != http.StatusOK {
		t.Fatalf("读取目录树失败: %d %v", status, treeData)
	}
	treeIDs := map[uint]bool{}
	for _, item := range list(treeData, "items") {
		treeIDs[uint(number(item.(map[string]any)["id"]))] = true
	}
	if treeIDs[privateRoot] || treeIDs[publicChild] || treeIDs[privateChild] || !treeIDs[publicParent] {
		t.Fatalf("目录树可见性不正确: %v", treeIDs)
	}

	status, search := s.do(t, "GET", "/api/docs?kind=doc&q=%E9%87%8F%E5%AD%90%E5%9C%9F%E8%B1%86%E6%A0%B9", readerToken, nil)
	if status != http.StatusOK || number(search["total"]) != 0 {
		t.Fatalf("搜索不应命中私密文档: %d %v", status, search)
	}

	status, _, sitemap := s.raw(t, "GET", "/sitemap.xml", "")
	if status != http.StatusOK || strings.Contains(sitemap, "量子土豆根") || strings.Contains(sitemap, "私密根下的公开子文档") || strings.Contains(sitemap, "公开父下的私密子文档") {
		t.Fatalf("sitemap 不应包含私密文档: %s", sitemap)
	}

	for _, path := range []string{"/api/docs/%d/like", "/api/docs/%d/favorite"} {
		status, _ = s.do(t, "POST", fmt.Sprintf(path, privateRoot), readerToken, nil)
		if status != http.StatusNotFound {
			t.Fatalf("读者不应能操作私密文档 %s，实际 %d", path, status)
		}
	}
	status, _ = s.do(t, "POST", fmt.Sprintf("/api/docs/%d/comments", privateRoot), readerToken, map[string]string{"content": "不该出现"})
	if status != http.StatusNotFound {
		t.Fatalf("读者不应能评论私密文档，实际 %d", status)
	}

	status, data := s.do(t, "POST", "/api/ai/ask", readerToken, map[string]string{
		"question": "量子土豆根是什么？", "apiKey": "sk-test-invalid-key", "model": "claude-sonnet-5-5",
	})
	if status != http.StatusOK || len(list(data, "sources")) != 0 {
		t.Fatalf("AI 检索不应返回私密文档: %d %v", status, data)
	}
}

func TestPrivateAccessRequests(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "accessowner2")
	readerToken, readerID := s.register(t, "accessreader2")

	status, created := s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
		"kind": "doc", "title": "私密申请测试根", "content": "私密根内容。", "status": "published", "private": true,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建私密根文档失败: %d %v", status, created)
	}
	rootID := uint(number(obj(created, "doc")["id"]))
	status, childCreated := s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
		"kind": "doc", "title": "私密根下的测试子文档", "content": "子文档内容。", "status": "published", "parentID": rootID,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建私密子文档失败: %d %v", status, childCreated)
	}
	childID := uint(number(obj(childCreated, "doc")["id"]))

	status, _ = s.do(t, "GET", fmt.Sprintf("/api/docs/%d", rootID), readerToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("读者访问私密文档应返回 403，实际 %d", status)
	}
	status, info := s.do(t, "GET", fmt.Sprintf("/api/docs/%d/access", rootID), readerToken, nil)
	if status != http.StatusOK || info["private"] != true || info["canView"] != false || info["status"] != "none" {
		t.Fatalf("阅读申请信息不正确: %d %v", status, info)
	}
	if obj(info, "owner")["username"] != "accessowner2" {
		t.Fatalf("申请人信息不正确: %v", info)
	}

	legacyRequest(t, s, rootID, readerID)
	status, listData := s.do(t, "GET", "/api/me/access-requests", ownerToken, nil)
	if status != http.StatusOK || len(list(listData, "items")) != 1 {
		t.Fatalf("作者阅读申请列表不正确: %d %v", status, listData)
	}
	requestID := uint(number(list(listData, "items")[0].(map[string]any)["id"]))
	status, _ = s.do(t, "PUT", fmt.Sprintf("/api/access-requests/%d", requestID), readerToken, map[string]string{"action": "approve"})
	if status != http.StatusForbidden {
		t.Fatalf("非作者不应处理阅读申请，实际 %d", status)
	}
	status, result := s.do(t, "PUT", fmt.Sprintf("/api/access-requests/%d", requestID), ownerToken, map[string]string{"action": "approve"})
	if status != http.StatusOK || result["status"] != models.AccessApproved {
		t.Fatalf("通过阅读申请失败: %d %v", status, result)
	}
	for _, id := range []uint{rootID, childID} {
		status, _ = s.do(t, "GET", fmt.Sprintf("/api/docs/%d", id), readerToken, nil)
		if status != http.StatusOK {
			t.Fatalf("通过后应能访问私密范围 %d，实际 %d", id, status)
		}
	}
	status, info = s.do(t, "GET", fmt.Sprintf("/api/docs/%d/access", rootID), readerToken, nil)
	if status != http.StatusOK || info["canView"] != true {
		t.Fatalf("通过后 access 信息不正确: %d %v", status, info)
	}
	var resultNotice models.Notification
	if err := s.api.DB.Where("type = ? AND user_id = ?", models.NotifyAccessResult, readerID).Order("id DESC").First(&resultNotice).Error; err != nil {
		var all []models.Notification
		s.api.DB.Order("id DESC").Limit(10).Find(&all)
		t.Fatalf("申请人没有收到处理结果通知: %v; notifications=%v", err, all)
	}
	if resultNotice.DocID == nil || *resultNotice.DocID != rootID {
		t.Fatalf("通过通知应带回私密范围链接: %v", resultNotice)
	}

	status, result = s.do(t, "PUT", fmt.Sprintf("/api/access-requests/%d", requestID), ownerToken, map[string]string{"action": "deny"})
	if status != http.StatusOK || result["status"] != models.AccessDenied {
		t.Fatalf("拒绝阅读申请失败: %d %v", status, result)
	}
	status, _ = s.do(t, "GET", fmt.Sprintf("/api/docs/%d", rootID), readerToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("拒绝后应撤销访问权限，实际 %d", status)
	}
	if code, _, _ := s.raw(t, "POST", "/api/docs/"+itoa(childID)+"/access-requests", readerToken); code != 404 {
		t.Fatalf("仍可提交新申请: %d", code)
	}
}

func TestAccessRequestWithdrawAndRevoke(t *testing.T) {
	s := newTestAPI(t)
	ownerToken, _ := s.register(t, "accessowner3")
	readerToken, readerID := s.register(t, "accessreader3")
	status, created := s.do(t, "POST", "/api/docs", ownerToken, map[string]any{
		"kind": "doc", "title": "撤回申请测试", "content": "私密内容。", "status": "published", "private": true,
	})
	if status != http.StatusCreated {
		t.Fatalf("创建私密文档失败: %d %v", status, created)
	}
	docID := uint(number(obj(created, "doc")["id"]))
	legacyRequest(t, s, docID, readerID)
	if code, session := s.do(t, "GET", "/api/session", readerToken, nil); code != 200 || obj(session, "user")["hasAccessHistory"] != true {
		t.Fatalf("历史授权入口不可见: %d %v", code, session)
	}
	status, outgoing := s.do(t, "GET", "/api/me/access-requests/outgoing", readerToken, nil)
	if status != http.StatusOK || len(list(outgoing, "items")) != 1 {
		t.Fatalf("我的申请列表不正确: %d %v", status, outgoing)
	}
	requestID := uint(number(list(outgoing, "items")[0].(map[string]any)["id"]))
	status, result := s.do(t, "DELETE", fmt.Sprintf("/api/access-requests/%d", requestID), readerToken, nil)
	if status != http.StatusOK || result["status"] != models.AccessCancelled {
		t.Fatalf("撤回申请失败: %d %v", status, result)
	}
	status, outgoing = s.do(t, "GET", "/api/me/access-requests/outgoing", readerToken, nil)
	if status != http.StatusOK || list(outgoing, "items")[0].(map[string]any)["status"] != models.AccessCancelled {
		t.Fatalf("撤回状态不正确: %d %v", status, outgoing)
	}

	if code, _ := s.do(t, "PUT", "/api/access-requests/"+itoa(requestID), ownerToken, map[string]string{"action": "approve"}); code != 400 {
		t.Fatal("撤回后不能再批准")
	}
	readerToken, readerID = s.register(t, "priorreader")
	requestID = legacyRequest(t, s, docID, readerID)
	status, _ = s.do(t, "PUT", fmt.Sprintf("/api/access-requests/%d", requestID), ownerToken, map[string]string{"action": "approve"})
	if status != http.StatusOK {
		t.Fatalf("通过申请失败: %d", status)
	}
	status, _ = s.do(t, "GET", fmt.Sprintf("/api/docs/%d", docID), readerToken, nil)
	if status != http.StatusOK {
		t.Fatalf("通过后应能访问，实际 %d", status)
	}
	status, result = s.do(t, "PUT", fmt.Sprintf("/api/access-requests/%d", requestID), ownerToken, map[string]string{"action": "deny"})
	if status != http.StatusOK || result["status"] != models.AccessDenied {
		t.Fatalf("撤销访问失败: %d %v", status, result)
	}
	status, _ = s.do(t, "GET", fmt.Sprintf("/api/docs/%d", docID), readerToken, nil)
	if status != http.StatusForbidden {
		t.Fatalf("撤销后应失去访问权限，实际 %d", status)
	}
	var notice models.Notification
	if err := s.api.DB.Where("type = ?", models.NotifyAccessResult).Order("id DESC").First(&notice).Error; err != nil {
		t.Fatalf("撤销通知不存在: %v", err)
	}
	if !strings.Contains(notice.Content, "撤销") {
		t.Fatalf("撤销通知内容不正确: %v", notice)
	}
}
