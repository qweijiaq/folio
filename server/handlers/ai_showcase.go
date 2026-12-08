package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"folio/server/models"

	"github.com/gin-gonic/gin"
)

// resolveUserAI 挑一个用户已保存 Key 的服务商（默认 anthropic，找不到就遍历）。
// 站点不提供 Key：没存的用户直接拿到 503。
func (a *API) resolveUserAI(user *models.User, providerID, model string) (qaProviderDef, string, string, error) {
	defs := a.aiProviders()
	order := make([]qaProviderDef, 0, len(defs))
	if providerID != "" {
		if def, ok := a.aiProviderByID(providerID); ok {
			order = append(order, def)
		}
	}
	for _, def := range defs {
		already := false
		for _, picked := range order {
			if picked.ID == def.ID {
				already = true
			}
		}
		if !already {
			order = append(order, def)
		}
	}
	for _, def := range order {
		key, ok, err := a.storedAIKey(user.ID, def.ID)
		if err != nil {
			return qaProviderDef{}, "", "", err
		}
		// 本地 provider 免 Key 只对「用户显式指定」成立；自动兜底遍历时跳过它们，
		// 否则一个什么都没配的用户会被悄悄连到本机 localhost 的推理端口。
		if def.Local {
			if strings.EqualFold(strings.TrimSpace(providerID), def.ID) {
				chosen := strings.TrimSpace(model)
				if chosen == "" && len(def.Models) > 0 {
					chosen = def.Models[0].ID
				}
				return def, "", chosen, nil
			}
			continue
		}
		if !ok || strings.TrimSpace(key) == "" {
			continue
		}
		chosen := strings.TrimSpace(model)
		if chosen == "" && len(def.Models) > 0 {
			chosen = def.Models[0].ID
		}
		if !qaModelValid(chosen) && len(def.Models) > 0 {
			chosen = def.Models[0].ID
		}
		return def, key, chosen, nil
	}
	return qaProviderDef{}, "", "", fmt.Errorf("请先在问答页填写并保存你自己的 API Key")
}

type navigatePick struct {
	ID     uint   `json:"id"`
	Reason string `json:"reason"`
}

// AINavigate 对话式导航：检索候选 → 让模型只从候选里挑，再校验 id 真实存在。
func (a *API) AINavigate(c *gin.Context) {
	me := currentUser(c)
	if ok, retry := a.Limiter.Allow(userRateKey("ai-nav", me.ID), 20, 5*time.Minute); !ok {
		tooMany(c, retry)
		return
	}
	var in struct {
		Query    string `json:"query"`
		Provider string `json:"provider"`
		Model    string `json:"model"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	in.Query = strings.TrimSpace(in.Query)
	if runeLen(in.Query) < 2 {
		bad(c, "请先写下你想找什么")
		return
	}
	if runeLen(in.Query) > 200 {
		bad(c, "描述最多 200 个字")
		return
	}
	provider, key, model, err := a.resolveUserAI(me, in.Provider, in.Model)
	if err != nil {
		fail(c, http.StatusServiceUnavailable, err.Error())
		return
	}

	// 候选：复用站内检索，最多 8 篇；只取可信字段（标题/摘要/kind/id）。
	sources, err := a.retrieveQAContext(in.Query, me, isStaff(me))
	if err != nil {
		// 检索挂了就明说，别回"站内没有明显相关的内容"——那是在撒谎。
		log.Printf("导航助手检索失败: %v", err)
		fail(c, http.StatusBadGateway, "检索暂时不可用，请稍后重试")
		return
	}
	if len(sources) > 8 {
		sources = sources[:8]
	}
	candidates := make([]qaSource, 0, len(sources))
	for _, src := range sources {
		if src.ID > 0 {
			candidates = append(candidates, src)
		}
	}
	if len(candidates) == 0 {
		c.JSON(http.StatusOK, gin.H{"picks": []navigatePick{}, "answer": "站内没有明显相关的内容。"})
		return
	}

	systemPrompt := `你是站内导航助手。用户想找内容，你只能从给定的候选里挑选，不能编造 id。
要求：
1. 只输出一个 JSON 对象，不要 Markdown 代码块，不要解释。
2. 格式严格为 {"picks":[{"id":数字,"reason":"一句话中文理由（不超过40字）"}],"answer":"一段简短中文回答（不超过80字）"}。
3. picks 最多 3 条，id 必须是候选里出现过的 id；不确定就少挑或不挑。`
	var b strings.Builder
	b.WriteString("用户想找：" + in.Query + "\n\n候选：\n")
	for _, cand := range candidates {
		b.WriteString(fmt.Sprintf("- id=%d｜%s｜%s\n", cand.ID, truncateRunes(cand.Title, 60), truncateRunes(cand.Excerpt, 120)))
	}

	ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
	defer cancel()
	var text string
	if provider.APIStyle == "anthropic" {
		text, err = a.callAnthropicQAMax(ctx, provider, key, model, systemPrompt, b.String(), nil, 1024)
	} else {
		text, err = a.callOpenAICompatQAMax(ctx, provider, key, model, systemPrompt, b.String(), nil, 1024, true)
	}
	if err != nil {
		log.Printf("AI 导航请求失败: %v", err)
		fail(c, http.StatusBadGateway, "AI 推荐暂时不可用，请稍后再试")
		return
	}
	raw := extractJSONObject(text)
	if raw == "" {
		fail(c, http.StatusBadGateway, "AI 返回格式异常")
		return
	}
	var out struct {
		Picks  []navigatePick `json:"picks"`
		Answer string         `json:"answer"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		fail(c, http.StatusBadGateway, "AI 返回格式异常")
		return
	}
	// 只保留候选里真实存在的 id，防止模型编造。
	valid := map[uint]bool{}
	for _, cand := range candidates {
		valid[cand.ID] = true
	}
	picks := make([]navigatePick, 0, len(out.Picks))
	for _, pick := range out.Picks {
		if valid[pick.ID] {
			picks = append(picks, navigatePick{ID: pick.ID, Reason: truncateRunes(strings.TrimSpace(pick.Reason), 60)})
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"picks":  picks,
		"answer": truncateRunes(strings.TrimSpace(out.Answer), 200),
	})
}

// AIExplainCode 逐行讲解代码块。code ≤ 8000 字；行数与输入不符时丢弃多余行。
func (a *API) AIExplainCode(c *gin.Context) {
	me := currentUser(c)
	if ok, retry := a.Limiter.Allow(userRateKey("ai-code", me.ID), 20, 5*time.Minute); !ok {
		tooMany(c, retry)
		return
	}
	var in struct {
		Code     string `json:"code"`
		Language string `json:"language"`
		Provider string `json:"provider"`
		Model    string `json:"model"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	in.Code = strings.TrimRight(in.Code, "\n")
	if runeLen(in.Code) > 8000 {
		bad(c, "代码太长，最多 8000 字")
		return
	}
	if strings.TrimSpace(in.Code) == "" {
		bad(c, "没有可讲解的代码")
		return
	}
	provider, key, model, err := a.resolveUserAI(me, in.Provider, in.Model)
	if err != nil {
		fail(c, http.StatusServiceUnavailable, err.Error())
		return
	}

	lineCount := strings.Count(in.Code, "\n") + 1
	systemPrompt := `你是一名中文代码讲解助手。逐行解释代码，每行解释不超过 40 字，先给一句话总结。
要求：
1. 只输出一个 JSON 对象，不要 Markdown 代码块，不要解释。
2. 格式严格为 {"summary":"一句话","lines":[{"line":行号从1开始,"code":"该行原文","note":"解释"}]}。
3. lines 必须覆盖全部非空行，行号对应原始代码行。`
	userPrompt := fmt.Sprintf("语言：%s\n共 %d 行。\n\n代码：\n%s", in.Language, lineCount, in.Code)

	ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
	defer cancel()
	var text string
	if provider.APIStyle == "anthropic" {
		text, err = a.callAnthropicQAMax(ctx, provider, key, model, systemPrompt, userPrompt, nil, 4096)
	} else {
		text, err = a.callOpenAICompatQAMax(ctx, provider, key, model, systemPrompt, userPrompt, nil, 4096, true)
	}
	if err != nil {
		log.Printf("AI 代码讲解请求失败: %v", err)
		fail(c, http.StatusBadGateway, "AI 讲解暂时不可用，请稍后再试")
		return
	}
	raw := extractJSONObject(text)
	if raw == "" {
		fail(c, http.StatusBadGateway, "AI 返回格式异常")
		return
	}
	var out struct {
		Summary string `json:"summary"`
		Lines   []struct {
			Line int    `json:"line"`
			Code string `json:"code"`
			Note string `json:"note"`
		} `json:"lines"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		fail(c, http.StatusBadGateway, "AI 返回格式异常")
		return
	}
	lines := make([]gin.H, 0, len(out.Lines))
	for _, line := range out.Lines {
		// 行号必须落在原始代码范围内，越界的丢弃。
		if line.Line < 1 || line.Line > lineCount {
			continue
		}
		lines = append(lines, gin.H{
			"line": line.Line,
			"code": truncateRunes(strings.TrimSpace(line.Code), 200),
			"note": truncateRunes(strings.TrimSpace(line.Note), 80),
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"summary": truncateRunes(strings.TrimSpace(out.Summary), 120),
		"lines":   lines,
	})
}
