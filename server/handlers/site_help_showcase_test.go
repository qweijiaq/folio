package handlers_test

import (
	"encoding/json"
	"strings"
	"testing"
)

// 公开功能目录里的 impl 是「怎么实现的」，但绝不能借它把管理端路径暴露给访客。
func TestSiteFeaturesImplShape(t *testing.T) {
	s := newTestAPI(t)
	status, data := s.do(t, "GET", "/api/site/features", "", nil)
	if status != 200 {
		t.Fatalf("功能目录应 200: %d", status)
	}
	raw, _ := json.Marshal(data)
	body := strings.ToLower(string(raw))
	for _, leak := range []string{"/admin", "super_admin", "server/handlers/admin"} {
		if strings.Contains(body, leak) {
			t.Fatalf("公开功能目录泄露了 staff 路径 %q", leak)
		}
	}

	catalog, _ := data["catalog"].(map[string]any)
	cats, _ := catalog["categories"].([]any)
	hasImpl := false
	for _, c := range cats {
		cat, _ := c.(map[string]any)
		feats, _ := cat["features"].([]any)
		for _, f := range feats {
			feat, _ := f.(map[string]any)
			if impl, ok := feat["impl"].(map[string]any); ok {
				hasImpl = true
				// impl 的每个字段都应是可公开说明的实现信息，不含空对象以外的敏感值。
				for _, v := range impl {
					if str, ok := v.(string); ok && strings.Contains(strings.ToLower(str), "admin") {
						t.Fatalf("impl 字段含 admin: %v", impl)
					}
				}
			}
		}
	}
	if !hasImpl {
		t.Fatal("至少应有若干公开条目带 impl，用于「看实现」抽屉")
	}
}
