package handlers

import (
	_ "embed"
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

//go:embed site_help.json
var siteHelpRaw []byte

type siteHelpCatalog struct {
	Version    string             `json:"version"`
	UpdatedAt  string             `json:"updatedAt"`
	Intro      string             `json:"intro"`
	Categories []siteHelpCategory `json:"categories"`
}

type siteHelpCategory struct {
	ID       string            `json:"id"`
	Title    string            `json:"title"`
	Summary  string            `json:"summary"`
	Icon     string            `json:"icon"`
	Features []siteHelpFeature `json:"features"`
}

type siteHelpFeature struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Audience    string   `json:"audience"`
	Route       string   `json:"route"`
	Summary     string   `json:"summary"`
	Details     []string `json:"details"`
	Keywords    []string `json:"keywords"`
	Screenshots []string `json:"screenshots,omitempty"`
	Video       string   `json:"video,omitempty"`
	// Impl 是「这是怎么实现的」的可选解剖信息；所有字段可空，空则不渲染对应行。
	Impl *siteHelpImpl `json:"impl,omitempty"`
}

type siteHelpImpl struct {
	Component  string `json:"component,omitempty"`
	API        string `json:"api,omitempty"`
	Table      string `json:"table,omitempty"`
	Decision   string `json:"decision,omitempty"`
	SourcePath string `json:"sourcePath,omitempty"`
}

type siteHelpEntry struct {
	Category siteHelpCategory
	Feature  siteHelpFeature
}

var siteHelpData siteHelpCatalog

// init 初始化站点帮助内容的缓存。
func init() {
	if err := json.Unmarshal(siteHelpRaw, &siteHelpData); err != nil {
		log.Printf("站点帮助目录解析失败: %v", err)
	}
}

// SiteFeatures 返回站点功能与使用说明。
func (a *API) SiteFeatures(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, gin.H{"catalog": publicSiteHelpCatalog(siteHelpData)})
}

// publicSiteHelpCatalog 返回只含公开条目的目录副本：关于页是给访客看的，
// 后台管理、存储设置、部署运维这些 audience=staff 的条目一律不出境。
// 缺省 audience（空串）按公开处理，旧数据不会因为没写字段而整体消失。
// 过滤后为空的分类整块去掉，避免页面上出现只有标题的空组。
func publicSiteHelpCatalog(catalog siteHelpCatalog) siteHelpCatalog {
	out := catalog
	out.Categories = make([]siteHelpCategory, 0, len(catalog.Categories))
	for _, category := range catalog.Categories {
		features := make([]siteHelpFeature, 0, len(category.Features))
		for _, feature := range category.Features {
			if feature.Audience == "staff" {
				continue
			}
			// 条目内的「管理后台 → …」步骤属于操作说明，公开页不展开这些路径。
			feature.Details = publicDetails(feature.Details)
			// impl 里的 sourcePath/component 若指向 staff 区域，公开页同样不应展示。
			feature.Impl = publicImpl(feature.Impl)
			features = append(features, feature)
		}
		if len(features) == 0 {
			continue
		}
		category.Features = features
		out.Categories = append(out.Categories, category)
	}
	return out
}

// publicDetails 丢弃正文里直接指导进管理后台的操作细节；摘要与标题不动，
// 因此公开条目描述「读者能做什么」的能力仍然完整。
func publicDetails(details []string) []string {
	if len(details) == 0 {
		return details
	}
	kept := make([]string, 0, len(details))
	for _, detail := range details {
		if strings.Contains(detail, "管理后台") {
			continue
		}
		kept = append(kept, detail)
	}
	return kept
}

// publicImpl 过滤 impl 里可能指向管理端/服务端的路径：public 条目不能借解剖
// 信息把 staff 目录、后台组件暴露给访客。任一字段命中敏感词就整体丢弃 impl。
func publicImpl(impl *siteHelpImpl) *siteHelpImpl {
	if impl == nil {
		return nil
	}
	sensitive := []string{"admin", "管理后台", "super_admin"}
	for _, field := range []string{impl.Component, impl.SourcePath, impl.API, impl.Table} {
		lower := strings.ToLower(field)
		for _, word := range sensitive {
			if strings.Contains(lower, strings.ToLower(word)) {
				return nil
			}
		}
	}
	return impl
}

// siteHelpEntries 根据权限返回可见的帮助条目。
func siteHelpEntries(staff bool) []siteHelpEntry {
	entries := make([]siteHelpEntry, 0, 48)
	for _, category := range siteHelpData.Categories {
		for _, feature := range category.Features {
			if feature.Audience == "staff" && !staff {
				continue
			}
			entries = append(entries, siteHelpEntry{Category: category, Feature: feature})
		}
	}
	return entries
}
