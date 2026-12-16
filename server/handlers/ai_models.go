package handlers

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// 模型列表代理：后端代用户向服务商的 /models 端点取一次可用模型列表。
//
// 为什么放后端而不是前端直连：
//   1. 多数服务商不放行浏览器跨域（CORS），前端直连只会拿到 CORS 报错；
//   2. 本地推理服务（Ollama / LM Studio）跑在服务器本机端口，浏览器根本到不了；
//   3. API Key 已按用户加密存在后端（/api/ai/keys），这里能复用，前端无需再收集。
// 失败一律返回可读中文原因，而不是把上游原始英文 body 拼给用户。

const (
	modelsListTimeout  = 15 * time.Second
	modelsMaxBodyBytes = 1 << 20 // 1MB：模型列表远小于此，超出多半是网关返回了 HTML
	modelsMaxListed    = 200     // 与前端下拉可承受的规模对齐
)

var modelsHTTPClient = &http.Client{
	Timeout: modelsListTimeout,
	// 显式不跟随重定向：跨源重定向时部分客户端不剥离自定义鉴权头，会泄露给第三方。
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

type modelsListResponse struct {
	Models []string `json:"models"`
	Error  string   `json:"error,omitempty"`
	Note   string   `json:"note,omitempty"`
}

// modelsEndpoint 由服务商定义拼出 /models 地址：Anthropic 用 /v1/models，其余 OpenAI 兼容用 {base}/models。
func modelsEndpoint(provider qaProviderDef) string {
	base := strings.TrimRight(strings.TrimSpace(provider.BaseURL), "/")
	if provider.APIStyle == "anthropic" {
		if strings.HasSuffix(strings.ToLower(base), "/v1") {
			return base + "/models"
		}
		return base + "/v1/models"
	}
	return base + "/models"
}

// extractModelIDs 兼容几种常见返回结构：裸数组、{data:[...]}、{models:[...]}、{items:[...]}。
func extractModelIDs(payload any) []string {
	collect := func(list []any) []string {
		out := make([]string, 0, len(list))
		for _, item := range list {
			switch v := item.(type) {
			case string:
				if s := strings.TrimSpace(v); s != "" {
					out = append(out, s)
				}
			case map[string]any:
				for _, key := range []string{"id", "name", "model"} {
					if s, ok := v[key].(string); ok && strings.TrimSpace(s) != "" {
						out = append(out, strings.TrimSpace(s))
						break
					}
				}
			}
		}
		return out
	}
	switch v := payload.(type) {
	case []any:
		return collect(v)
	case map[string]any:
		for _, key := range []string{"data", "models", "items"} {
			if arr, ok := v[key].([]any); ok {
				return collect(arr)
			}
		}
	}
	return nil
}

// AIListModels 代用户拉取某服务商的模型列表。可用 ?provider= 与 ?baseURL= 覆盖，
// Key 优先用请求体/查询里的、否则用用户已存的。
func (a *API) AIListModels(c *gin.Context) {
	providerID := strings.ToLower(strings.TrimSpace(c.Query("provider")))
	provider, ok := a.aiProviderByID(providerID)
	if !ok {
		c.JSON(http.StatusBadRequest, modelsListResponse{Error: "不支持这个服务商"})
		return
	}
	// baseURL 覆盖只允许 http/https，避免 file:// 之类被当作端点。
	if override := strings.TrimSpace(c.Query("baseURL")); override != "" {
		u, err := url.Parse(override)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
			c.JSON(http.StatusBadRequest, modelsListResponse{Error: "Base URL 只支持 http / https"})
			return
		}
		provider.BaseURL = strings.TrimRight(override, "/")
	}

	apiKey := strings.TrimSpace(c.Query("apiKey"))
	if apiKey == "" {
		if user := currentUser(c); user != nil {
			if stored, has, err := a.storedAIKey(user.ID, provider.ID); err == nil && has {
				apiKey = stored
			}
		}
	}
	if !provider.Local && apiKey == "" {
		c.JSON(http.StatusOK, modelsListResponse{Error: "还没有配置 API Key，填写后即可拉取完整模型列表"})
		return
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), modelsListTimeout)
	defer cancel()
	models, note, err := a.fetchProviderModels(ctx, provider, apiKey)
	if err != nil {
		// 拉取失败不是致命错误：前端会回退到内置建议列表，这里只把原因带回去。
		c.JSON(http.StatusOK, modelsListResponse{Error: err.Error()})
		return
	}
	c.JSON(http.StatusOK, modelsListResponse{Models: models, Note: note})
}

// fetchProviderModels 向服务商查询可用模型列表。
func (a *API) fetchProviderModels(ctx context.Context, provider qaProviderDef, apiKey string) ([]string, string, error) {
	endpoint := modelsEndpoint(provider)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, "", errors.New("Base URL 无效")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "folio-ai-models/1.0")
	if provider.APIStyle == "anthropic" {
		if apiKey != "" {
			req.Header.Set("x-api-key", apiKey)
		}
		req.Header.Set("anthropic-version", "2023-06-01")
	} else if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	client := modelsHTTPClient
	// 本地 http 端点可能是自签证书的 https 网关：仅对 localhost 放行跳过校验。
	if provider.Local && strings.HasPrefix(strings.ToLower(endpoint), "https://") {
		client = &http.Client{
			Timeout:       modelsListTimeout,
			CheckRedirect: modelsHTTPClient.CheckRedirect,
			Transport:     &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}, //nolint:gosec // 仅本地自签
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("读取模型列表失败：%s", describeModelsFetchError(err))
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, "", errors.New("服务端返回了重定向，已拒绝跟随（避免把密钥发给第三方主机），请直接填写最终可用的 Base URL")
	}
	if resp.StatusCode != http.StatusOK {
		detail := readCapped(resp.Body, 4096)
		return nil, "", fmt.Errorf("读取模型列表失败：HTTP %d%s", resp.StatusCode, detailSuffix(detail))
	}

	body, truncated := readCappedTruncated(resp.Body, modelsMaxBodyBytes)
	if truncated {
		return nil, "", errors.New("模型列表响应过大（可能 Base URL 指向的不是模型接口）")
	}
	var payload any
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		return nil, "", errors.New("服务返回的不是合法的模型列表 JSON（可能被网关或登录页拦截），请检查 Base URL 与 API Key")
	}
	all := extractModelIDs(payload)
	if len(all) == 0 {
		return nil, "", errors.New("服务返回了空的模型列表")
	}
	// 去重 + 排序，保证下拉稳定。
	seen := map[string]bool{}
	uniq := make([]string, 0, len(all))
	for _, id := range all {
		if !seen[id] {
			seen[id] = true
			uniq = append(uniq, id)
		}
	}
	sort.Slice(uniq, func(i, j int) bool { return uniq[i] < uniq[j] })

	note := ""
	if len(uniq) > modelsMaxListed {
		note = fmt.Sprintf("共 %d 个模型，只列出前 %d 个", len(uniq), modelsMaxListed)
		uniq = uniq[:modelsMaxListed]
	}
	return uniq, note, nil
}

// readCapped 读取响应体并限制最大字节数。
func readCapped(r io.Reader, max int64) string {
	b, _ := io.ReadAll(io.LimitReader(r, max))
	return strings.TrimSpace(string(b))
}

// readCappedTruncated 读取响应体并报告是否被截断。
func readCappedTruncated(r io.Reader, max int64) (string, bool) {
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return "", false
	}
	truncated := int64(len(b)) > max
	if truncated {
		b = b[:max]
	}
	return string(b), truncated
}

// detailSuffix 提取上游响应中的错误详情片段。
func detailSuffix(detail string) string {
	detail = strings.Join(strings.Fields(detail), " ")
	if detail == "" {
		return ""
	}
	if r := []rune(detail); len(r) > 160 {
		detail = string(r[:160])
	}
	return " " + detail
}

// describeModelsFetchError 把常见网络错误码翻成可操作的中文。
func describeModelsFetchError(err error) string {
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netErr) && netErr.Timeout()) {
		return "连接超时，请检查 Base URL 与网络"
	}
	msg := err.Error()
	hints := []struct{ key, text string }{
		{"no such host", "域名解析失败，请检查 Base URL"},
		{"connection refused", "连接被拒绝，本地服务请确认已启动"},
		{"connection reset", "连接被重置"},
		{"certificate", "HTTPS 证书校验失败"},
		{"x509", "HTTPS 证书校验失败"},
	}
	lower := strings.ToLower(msg)
	for _, h := range hints {
		if strings.Contains(lower, h.key) {
			return h.text
		}
	}
	return "网络请求失败"
}
