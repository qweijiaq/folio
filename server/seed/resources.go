package seed

import (
	"strings"
	"time"

	"folio/server/models"

	"gorm.io/gorm"
)

// seedExtras 为演示库补齐问答、合集和项目。
// 它与 seedData 分开、独立成函数，是因为 seedData 只在空库时跑一次，
// 而这些内容需要在老库上逐条判存在后补齐：任何一条已存在（按标题/正文判）
// 就跳过，重复启动不会重复插入。
func seedExtras(gdb *gorm.DB) error {
	var owner models.User
	if err := gdb.Where("username = ?", "weijia").First(&owner).Error; err != nil {
		// 演示用户不在（真实站点或已被改名）时宁可不种，也不要凭空造作者。
		return nil
	}
	if err := seedResourceDocs(gdb, owner); err != nil {
		return err
	}
	if err := seedAllDocReferences(gdb); err != nil {
		return err
	}
	if err := seedSeries(gdb, owner); err != nil {
		return err
	}
	return seedProjects(gdb)
}

// seedResource 是一条问答文档的种子定义。
type seedResource struct {
	kind, title, abstract, content string
	tags                           []string
	sort, daysAgo, views           int
}

// seedResourceDocs 按 kind + 标题判存在，逐条补 FAQ。
func seedResourceDocs(gdb *gorm.DB, owner models.User) error {
	now := time.Now()
	items := faqSeeds()
	for _, item := range items {
		var count int64
		if err := gdb.Model(&models.Document{}).
			Where("kind = ? AND title = ?", item.kind, item.title).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		created := now.AddDate(0, 0, -item.daysAgo)
		doc := models.Document{
			Base:        models.Base{CreatedAt: created, UpdatedAt: created},
			Kind:        item.kind,
			Title:       item.title,
			Abstract:    item.abstract,
			Content:     md(item.content),
			AuthorID:    owner.ID,
			Tags:        item.tags,
			Status:      models.StatusPublished,
			Sort:        item.sort,
			OpenComment: true,
			ViewCount:   item.views,
			PublishedAt: &created,
		}
		if err := gdb.Create(&doc).Error; err != nil {
			return err
		}
		if err := seedDocReferences(gdb, &doc); err != nil {
			return err
		}
	}
	return nil
}

// seedAllDocReferences 为全部已发布内容重建 [[标题]] 引用索引。
// 为什么不是只给新内容补：反链在「索引非空」时不再走正文兜底，
// 只补一部分会让原有的双向链接整片消失。索引是纯派生数据，重建是幂等的。
func seedAllDocReferences(gdb *gorm.DB) error {
	var docs []models.Document
	if err := gdb.Select("id", "content").Where("status = ?", models.StatusPublished).
		Find(&docs).Error; err != nil {
		return err
	}
	for i := range docs {
		if err := gdb.Where("source_id = ?", docs[i].ID).Delete(&models.DocReference{}).Error; err != nil {
			return err
		}
		if err := seedDocReferences(gdb, &docs[i]); err != nil {
			return err
		}
	}
	return nil
}

// seedDocReferences 为直接写库的内容补一份 [[标题]] 引用索引。
// 正常发布走 handler 里的 rebuildDocReferences；种子绕过它，若不补索引，
// 反链只能靠正文 LIKE 兜底。
func seedDocReferences(gdb *gorm.DB, doc *models.Document) error {
	titles := make([]string, 0)
	seen := map[string]bool{}
	rest := doc.Content
	for {
		start := strings.Index(rest, "[[")
		if start < 0 {
			break
		}
		end := strings.Index(rest[start:], "]]")
		if end < 0 {
			break
		}
		title := strings.TrimSpace(rest[start+2 : start+end])
		rest = rest[start+end+2:]
		if title == "" || seen[title] || len([]rune(title)) > 200 {
			continue
		}
		seen[title] = true
		titles = append(titles, title)
		if len(titles) == 200 {
			break
		}
	}
	if len(titles) == 0 {
		return nil
	}
	rows := make([]models.DocReference, 0, len(titles))
	for _, title := range titles {
		rows = append(rows, models.DocReference{SourceID: doc.ID, Title: title})
	}
	return gdb.Create(&rows).Error
}

// faqSeeds 是「这个站自己就能证明」的六个问题：答案只用站内可核实的事实，
// 不写作者的经历、客户或数据。
func faqSeeds() []seedResource {
	return []seedResource{
		{
			kind: models.KindDoc, daysAgo: 26, views: 312, sort: 6,
			title:    "这个站是怎么搭起来的？",
			abstract: "一个 Go 二进制加一个 SQLite 文件，前端是 Vue 3 与手写 CSS。",
			tags:     []string{"工程", "技术选型"},
			content: `服务端是 Go，路由用 Gin，数据访问用 GORM，默认数据库是 SQLite，需要时换成 MySQL 只改驱动。前端是 Vue 3 + Vite，样式全部手写，没有引入组件库。

构建时前端产物交给 Go 服务托管，最后只剩一个二进制和一份数据库文件。完整的取舍写在 [[用 Go 写一个足够小的个人站点]] 里。`,
		},
		{
			kind: models.KindDoc, daysAgo: 24, views: 268, sort: 5,
			title:    "为什么选择自托管，而不是现成平台？",
			abstract: "数据、渲染链路和性能预算都在自己手里，代价是全部维护也归自己。",
			tags:     []string{"站点", "自托管"},
			content: `自托管意味着文章、评论、图片都在自己的数据库和磁盘上，随时可以整库备份、整站迁移，不必担心平台改规则或关停。

代价也很直接：部署、备份、安全更新都要自己做。这个站的部署与备份步骤整理在知识库的「工程手册」里，可以照着复现。`,
		},
		{
			kind: models.KindDoc, daysAgo: 22, views: 241, sort: 4,
			title:    "我的数据存在哪里，会不会丢？",
			abstract: "全部内容在一个 SQLite 文件里，备份就是一次 .backup 加一次同步。",
			tags:     []string{"数据", "备份"},
			content: `所有内容存在单文件 SQLite 数据库里：文章、文档、评论、点赞、收藏都在同一份文件中，图片存在本地目录或配置好的对象存储。

开启 WAL 之后，用 §sqlite3 folio.db ".backup ..."§ 生成一致性快照，再同步到另一台机器即可。迁移到 MySQL 时模型不用改，换驱动就好。`,
		},
		{
			kind: models.KindDoc, daysAgo: 20, views: 396, sort: 3,
			title:    "站内 AI 问答是怎么工作的？",
			abstract: "先从文章、文档和问答里检索相关段落，再交给模型作答，并标出来源。",
			tags:     []string{"AI", "问答"},
			content: `问答不是把整站丢给模型：提问时先在已发布的文章、文档与问答里做关键词检索，取出最相关的若干段落，连同问题一起交给模型。

回答里的每个论点都会标注来源，可以点回原文核对。模型服务商由读者自己在页面里选择并填写 API Key，站点不代管密钥。`,
		},
		{
			kind: models.KindDoc, daysAgo: 18, views: 187, sort: 2,
			title:    "怎么订阅更新或者联系你？",
			abstract: "订阅 RSS 或邮件周报，登录后可发站内私信。",
			tags:     []string{"订阅", "联系"},
			content: `订阅有两条路：文章全文走 RSS（页脚与关于页都有入口），每周整理一次的邮件周报可以在订阅页登记。

登录后可以发站内私信，也可以在文章下发表评论。`,
		},
		{
			kind: models.KindDoc, daysAgo: 16, views: 154, sort: 1,
			title:    "文档和文章到底有什么区别？",
			abstract: "文章是时间线上的一篇，文档是有层级、会被反复修订的一页。",
			tags:     []string{"内容", "知识库"},
			content: `两者存在同一张表里，靠一个 kind 字段区分：文章是扁平的、按时间排列，适合被订阅和讨论；文档有上级层级，适合长期维护和查阅。

所以文档有目录树和修订历史，文章有分类与合集。为什么当初把两者合并，写在 [[为什么我把博客和文档放在一起]] 里。`,
		},
	}
}

// seedSeries 建两个系列，把现有文章按主题归入并给好顺序。
// 只动 SeriesID 为空的文章：作者自己排过序的不覆盖。
func seedSeries(gdb *gorm.DB, owner models.User) error {
	type member struct {
		title string
		order int
	}
	defs := []struct {
		title, description string
		members            []member
	}{
		{
			title:       "一个人的站点",
			description: "从合并数据表、选后端到把互动做轻：这个站做减法的那几篇。",
			members: []member{
				{"用 Go 写一个足够小的个人站点", 1},
				{"为什么我把博客和文档放在一起", 2},
				{"给个人站点做一次信息架构复盘", 3},
				{"把评论和私信做轻一点", 4},
			},
		},
		{
			title:       "纸墨与排版",
			description: "封面、CSS 与留白：这个站看起来像一张纸的几个决定，部分由林间与月白合写。",
			members: []member{
				{"一张好的封面，为什么不需要设计", 1},
				{"手写 CSS 的克制与自由", 2},
				{"留白不是空白", 3},
			},
		},
	}
	for _, def := range defs {
		var series models.Series
		err := gdb.Where("title = ?", def.title).First(&series).Error
		if err == nil {
			continue
		}
		if err != gorm.ErrRecordNotFound {
			return err
		}
		series = models.Series{Title: def.title, Description: def.description, AuthorID: owner.ID}
		if err := gdb.Create(&series).Error; err != nil {
			return err
		}
		for _, m := range def.members {
			var docs []models.Document
			if err := gdb.Where("kind = ? AND status = ? AND title = ? AND series_id IS NULL",
				models.KindArticle, models.StatusPublished, m.title).Limit(1).Find(&docs).Error; err != nil {
				return err
			}
			if len(docs) == 0 {
				continue
			}
			if err := gdb.Model(&models.Document{}).Where("id = ?", docs[0].ID).
				Updates(map[string]any{"series_id": series.ID, "series_order": m.order}).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

// seedProjects 只写站点自身能验证的事实：技术栈、做了哪些部分。
// 仓库没有可公开的地址，RepoURL 留空——项目墙会显示「整理中」，而不是假链接。
func seedProjects(gdb *gorm.DB) error {
	projects := []models.Project{
		{
			Title:   "Folio：自托管知识站",
			Summary: "把文章、文档、问答与合集放进同一个 Go 进程：Gin 路由、GORM 访问 SQLite，前端 Vue 3 + 手写 CSS，构建后单二进制交付。",
			Role:    "独立开发",
			Period:  "2025 – 至今",
			Outcome: "内容、互动、检索与 AI 问答在同一个二进制里跑起来，备份就是复制一个数据库文件。",
			Tags:    []string{"Go", "Vue", "SQLite"},
			Visible: true, Status: models.ProjectStatusActive, Sort: 1, Featured: true,
		},
		{
			Title:   "生成式封面与头像",
			Summary: "不给文章选图，而是按内容编号画一张：前端用 rough.js 在 Canvas 上画，服务端提供同风格的 SVG 兜底，同一种子永远得到同一张图。",
			Role:    "独立开发",
			Period:  "2025 – 至今",
			Outcome: "每篇内容的封面与头像自动生成，风格一致，不依赖任何图库。",
			Tags:    []string{"rough.js", "SVG", "Canvas"},
			Visible: true, Status: models.ProjectStatusActive, Sort: 2,
		},
	}
	for _, p := range projects {
		var count int64
		if err := gdb.Model(&models.Project{}).Where("title = ?", p.Title).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		if err := gdb.Create(&p).Error; err != nil {
			return err
		}
	}
	return nil
}
