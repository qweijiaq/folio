package handlers

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// translateLangs 是翻译目标语言白名单。
var translateLangs = map[string]string{
	"en":    "English",
	"zh-CN": "简体中文",
	"ja":    "日本語",
}

// translateInput 是翻译请求体：text 为目标段落（前端已按 ≤2000 字分块）。
type translateInput struct {
	Text       string `json:"text"`
	TargetLang string `json:"targetLang"`
	APIKey     string `json:"apiKey"`
	Provider   string `json:"provider"`
	Model      string `json:"model"`
}

// aiTranslatePrompt 是翻译 system prompt：只翻叙述文本、保留代码与 Markdown 结构。
func aiTranslatePrompt(targetName string) string {
	return "你是一个翻译引擎。把用户给出的内容翻译成" + targetName + "。" +
		"只翻译自然语言叙述，所有代码块（``` 包裹）、行内代码、URL、Markdown 结构与占位符都要原样保留。" +
		"不要添加解释、不要改写语气，直接输出译文。"
}

// AITranslate 复用现有 AI provider 与流式通道做实时翻译。
// 与问答同样的 Key 获取逻辑（访客自带 Key 或已保存 Key），非法语言/超长文本 400。
func (a *API) AITranslate(c *gin.Context) {
	me := currentUser(c)
	if me == nil {
		fail(c, http.StatusUnauthorized, "请先登录")
		return
	}
	if ok, retry := a.Limiter.Allow(userRateKey("ai-translate", me.ID), 30, 5*time.Minute); !ok {
		tooMany(c, retry)
		return
	}
	var in translateInput
	if err := c.ShouldBindJSON(&in); err != nil {
		bad(c, "请求格式错误")
		return
	}
	in.Text = strings.TrimSpace(in.Text)
	in.TargetLang = strings.TrimSpace(in.TargetLang)
	in.APIKey = strings.TrimSpace(in.APIKey)
	in.Provider = strings.TrimSpace(in.Provider)
	in.Model = strings.TrimSpace(in.Model)

	targetName, ok := translateLangs[in.TargetLang]
	if !ok {
		bad(c, "不支持的目标语言")
		return
	}
	if in.Text == "" {
		bad(c, "没有可翻译的内容")
		return
	}
	// 前端按 ≤2000 字分块；后端再兜一层，避免绕过前端塞长文。
	if runeLen(in.Text) > 2000 {
		bad(c, "单次翻译不超过 2000 字，请分块")
		return
	}
	provider, ok := a.aiProviderByID(in.Provider)
	if !ok {
		bad(c, "不支持这个服务商")
		return
	}
	if in.Model == "" && len(provider.Models) > 0 {
		in.Model = provider.Models[0].ID
	}
	if !qaModelValid(in.Model) {
		bad(c, "模型名称不合法")
		return
	}
	if in.APIKey == "" {
		stored, found, err := a.storedAIKey(me.ID, provider.ID)
		if err != nil {
			bad(c, "已保存的 API Key 无法解密，请清除后重新填写")
			return
		}
		if found {
			in.APIKey = stored
		}
	}
	if len(in.APIKey) < 10 || len(in.APIKey) > 512 {
		bad(c, fmt.Sprintf("请填写你自己的 %s API Key", provider.Name))
		return
	}

	prepared := qaPrepared{
		Question:     in.Text,
		APIKey:       in.APIKey,
		Model:        in.Model,
		Mode:         "translate",
		Provider:     provider,
		UserPrompt:   in.Text,
		SystemPrompt: aiTranslatePrompt(targetName),
		Sources:      nil,
	}

	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	sseEvent(c, "meta", gin.H{"provider": provider.ID, "model": in.Model, "targetLang": in.TargetLang})

	ctx, cancel := context.WithTimeout(c.Request.Context(), qaTimeout)
	defer cancel()
	var answer string
	var err error
	if prepared.Provider.APIStyle == "anthropic" {
		answer, err = a.streamAnthropicQA(ctx, c, prepared)
	} else {
		answer, err = a.streamOpenAICompatQA(ctx, c, prepared)
	}
	if err != nil {
		switch {
		case errors.Is(err, context.Canceled):
			return
		case errors.Is(err, context.DeadlineExceeded):
			if partial := strings.TrimSpace(answer); partial != "" {
				sseEvent(c, "done", gin.H{"text": partial, "truncated": true})
				return
			}
			sseEvent(c, "error", gin.H{"error": "翻译超时，请缩短后重试"})
			return
		case errors.Is(err, errAIOutputTruncated):
			if partial := strings.TrimSpace(answer); partial != "" {
				sseEvent(c, "done", gin.H{"text": partial, "truncated": true})
				return
			}
		}
		log.Printf("AI 翻译失败 provider=%s model=%s: %v", prepared.Provider.ID, prepared.Model, err)
		sseEvent(c, "error", gin.H{"error": qaErrorMessage(prepared, err)})
		return
	}
	if strings.TrimSpace(answer) == "" {
		sseEvent(c, "error", gin.H{"error": provider.Name + " 没有返回有效译文"})
		return
	}
	sseEvent(c, "done", gin.H{"text": strings.TrimSpace(answer)})
}
