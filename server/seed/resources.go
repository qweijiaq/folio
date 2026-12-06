package seed

import (
	"fmt"
	"strings"
	"time"

	"folio/server/models"

	"gorm.io/gorm"
)

// seedExtras 补齐演示站里「入口在但列表是空的」那几页：FAQ、书单、报告，
// 以及系列、官方策展、项目、留言与提问。
//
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
	if err := seedCollections(gdb, owner); err != nil {
		return err
	}
	if err := seedProjects(gdb); err != nil {
		return err
	}
	if err := seedUGC(gdb); err != nil {
		return err
	}
	// 报告放最后：正文里的数字要按当前库现查，前面几步写入的内容都应计入。
	return seedReport(gdb, owner)
}

// seedResource 是一条资源型内容（faq/reading/report）的种子定义。
type seedResource struct {
	kind, title, abstract, content string
	tags                           []string
	sort, daysAgo, views           int
}

// seedResourceDocs 按 kind + 标题判存在，逐条补 FAQ 与书单。
func seedResourceDocs(gdb *gorm.DB, owner models.User) error {
	now := time.Now()
	items := append(faqSeeds(), readingSeeds()...)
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
// 为什么不是只给新内容补：图谱与反链在「索引非空」时不再走正文兜底，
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
// 反链与知识图谱只能靠正文 LIKE 兜底。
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
			kind: models.KindFAQ, daysAgo: 26, views: 312, sort: 6,
			title:    "这个站是怎么搭起来的？",
			abstract: "一个 Go 二进制加一个 SQLite 文件，前端是 Vue 3 与手写 CSS。",
			tags:     []string{"工程", "技术选型"},
			content: `服务端是 Go，路由用 Gin，数据访问用 GORM，默认数据库是 SQLite，需要时换成 MySQL 只改驱动。前端是 Vue 3 + Vite，样式全部手写，没有引入组件库。

构建时前端产物交给 Go 服务托管，最后只剩一个二进制和一份数据库文件。完整的取舍写在 [[用 Go 写一个足够小的个人站点]] 里。`,
		},
		{
			kind: models.KindFAQ, daysAgo: 24, views: 268, sort: 5,
			title:    "为什么选择自托管，而不是现成平台？",
			abstract: "数据、渲染链路和性能预算都在自己手里，代价是全部维护也归自己。",
			tags:     []string{"站点", "自托管"},
			content: `自托管意味着文章、评论、图片都在自己的数据库和磁盘上，随时可以整库备份、整站迁移，不必担心平台改规则或关停。

代价也很直接：部署、备份、安全更新都要自己做。这个站的部署与备份步骤整理在知识库的「工程手册」里，可以照着复现。`,
		},
		{
			kind: models.KindFAQ, daysAgo: 22, views: 241, sort: 4,
			title:    "我的数据存在哪里，会不会丢？",
			abstract: "全部内容在一个 SQLite 文件里，备份就是一次 .backup 加一次同步。",
			tags:     []string{"数据", "备份"},
			content: `所有内容存在单文件 SQLite 数据库里：文章、文档、评论、点赞、收藏都在同一份文件中，图片存在本地目录或配置好的对象存储。

开启 WAL 之后，用 §sqlite3 folio.db ".backup ..."§ 生成一致性快照，再同步到另一台机器即可。迁移到 MySQL 时模型不用改，换驱动就好。`,
		},
		{
			kind: models.KindFAQ, daysAgo: 20, views: 396, sort: 3,
			title:    "站内 AI 问答是怎么工作的？",
			abstract: "先从文章、文档和问答里检索相关段落，再交给模型作答，并标出来源。",
			tags:     []string{"AI", "问答"},
			content: `问答不是把整站丢给模型：提问时先在已发布的文章、文档与问答里做关键词检索，取出最相关的若干段落，连同问题一起交给模型。

回答里的每个论点都会标注来源，可以点回原文核对。模型服务商由读者自己在页面里选择并填写 API Key，站点不代管密钥。`,
		},
		{
			kind: models.KindFAQ, daysAgo: 18, views: 187, sort: 2,
			title:    "怎么订阅更新或者联系你？",
			abstract: "RSS、邮件周报、站内私信与留言墙，都是常开的入口。",
			tags:     []string{"订阅", "联系"},
			content: `订阅有两条路：文章全文走 RSS（页脚与关于页都有入口），每周整理一次的邮件周报可以在订阅页登记。

联系则走站内：登录后可以发私信、在留言墙留言，或在提问箱提问；提问可以选择匿名，回答后会公开在这里。`,
		},
		{
			kind: models.KindFAQ, daysAgo: 16, views: 154, sort: 1,
			title:    "文档和文章到底有什么区别？",
			abstract: "文章是时间线上的一篇，文档是有层级、会被反复修订的一页。",
			tags:     []string{"内容", "知识库"},
			content: `两者存在同一张表里，靠一个 kind 字段区分：文章是扁平的、按时间排列，适合被订阅和讨论；文档有上级层级，适合长期维护和查阅。

所以文档有目录树和修订历史，文章有分类与合集。为什么当初把两者合并，写在 [[为什么我把博客和文档放在一起]] 里。`,
		},
	}
}

// readingSeeds 是三本真书 + 一句自己的短评。tags 里的 type:book 是列表页的分类键，
// rating 走前端约定的 rating:1..5。
func readingSeeds() []seedResource {
	return []seedResource{
		{
			kind: models.KindReading, daysAgo: 30, views: 173, sort: 3,
			title:    "《Designing Data-Intensive Applications》",
			abstract: "Martin Kleppmann 著。把分布式系统里那些模糊的取舍，讲成了可以逐条对照的账。",
			tags:     []string{"type:book", "rating:5", "分布式"},
			content: `读完最大的变化是不再迷信任何一种存储：副本、分区、一致性、批处理与流处理，每一章都在说同一件事——每个选择都在拿一种故障换另一种便利。

适合在选型之前读一遍，也适合在线上出事之后回头读一遍。`,
		},
		{
			kind: models.KindReading, daysAgo: 34, views: 158, sort: 2,
			title:    "《The Go Programming Language》",
			abstract: "Donovan 与 Kernighan 著。语言本身的每个角落都被讲到了，而且讲得很克制。",
			tags:     []string{"type:book", "rating:5", "Go"},
			content: `不是速查手册，而是把接口、并发、反射、测试各写一章，例子短但都是真能跑的程序。

并发那一章值得反复看：channel 的用法被写成了模式，而不是语法点的堆砌。`,
		},
		{
			kind: models.KindReading, daysAgo: 38, views: 141, sort: 1,
			title:    "《Refactoring UI》",
			abstract: "Wathan 与 Schoger 著。把「看起来不对劲」拆成间距、层级与颜色三件可以改的事。",
			tags:     []string{"type:book", "rating:4", "设计"},
			content: `书里很少谈审美，更像一份排查清单：元素之间没有留白、层级靠加粗而不是尺寸、强调色用在了三个地方。

做这个站时，很多细节决定是从它这里来的，比如正文行高和禁用纯白背景。`,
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
				{"把评论、私信和关注做轻一点", 4},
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

// seedCollections 建两个官方策展：条目按标题解析成当前库里的真实 ID，
// 解析不到（文章被改名或删除）的条目直接跳过，不留死链。
func seedCollections(gdb *gorm.DB, owner models.User) error {
	type ref struct {
		kind, title, note string
	}
	defs := []struct {
		title, description string
		items              []ref
	}{
		{
			title:       "从零搭一个自托管站点",
			description: "按这个顺序读，能把这个站的技术底子走一遍：为什么合并内容、后端怎么选、数据长什么样、怎么部署。",
			items: []ref{
				{models.KindArticle, "为什么我把博客和文档放在一起", "先看取舍：两套系统为什么合并成一张表。"},
				{models.KindArticle, "用 Go 写一个足够小的个人站点", "再往后端看：一个二进制、一份 SQLite。"},
				{models.KindDoc, "数据模型速查", "九张表与它们的关系，随时回来查。"},
				{models.KindDoc, "部署与备份", "最后是落地：systemd、备份与迁移。"},
			},
		},
		{
			title:       "纸墨风格的设计笔记",
			description: "纸色、宋体、一笔墨蓝：这个站的视觉决定，以及每个决定背后的理由。",
			items: []ref{
				{models.KindDoc, "设计系统", "先从颜色、字体与间距的变量看起。"},
				{models.KindArticle, "手写 CSS 的克制与自由", "不用组件库之后，像素从哪来。"},
				{models.KindArticle, "留白不是空白", "留白在替读者分配注意力。"},
				{models.KindArticle, "一张好的封面，为什么不需要设计", "封面只负责让列表有一点呼吸。"},
			},
		},
	}
	for _, def := range defs {
		var count int64
		if err := gdb.Model(&models.Collection{}).Where("title = ?", def.title).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		items := make([]models.CollectionItem, 0, len(def.items))
		for _, it := range def.items {
			var doc models.Document
			if err := gdb.Select("id").Where("kind = ? AND status = ? AND title = ?",
				it.kind, models.StatusPublished, it.title).First(&doc).Error; err != nil {
				continue
			}
			items = append(items, models.CollectionItem{Kind: it.kind, ID: doc.ID, Note: it.note})
		}
		if len(items) == 0 {
			continue
		}
		collection := models.Collection{
			Title:       def.title,
			Description: def.description,
			OwnerID:     owner.ID,
			Official:    true,
			Visibility:  "public",
			Status:      models.ModerationApproved,
			Items:       items,
		}
		if err := gdb.Create(&collection).Error; err != nil {
			return err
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
			Summary: "把文章、文档、问答与策展放进同一个 Go 进程：Gin 路由、GORM 访问 SQLite，前端 Vue 3 + 手写 CSS，构建后单二进制交付。",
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

// seedUGC 补三条留言与两条已答复的提问，都用现有演示用户。
// 留言按「用户 + 内容」判重，提问按内容判重。
func seedUGC(gdb *gorm.DB) error {
	now := time.Now()
	shouts := []struct {
		username, content string
		hoursAgo          int
	}{
		{"lin", "文档右侧的目录会跟着滚动高亮，这一点比很多文档站都好用。", 30},
		{"chen", "照着「部署与备份」那篇在测试机上跑通了，.backup 那一步确实省心。", 52},
		{"zhou", "留言墙和提问箱放在同一个导航里，像把门和信箱装在一起。", 74},
	}
	for _, s := range shouts {
		var u models.User
		if err := gdb.Select("id").Where("username = ?", s.username).First(&u).Error; err != nil {
			continue
		}
		var count int64
		if err := gdb.Model(&models.Shout{}).
			Where("user_id = ? AND content = ?", u.ID, s.content).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		shout := models.Shout{
			Base:    models.Base{CreatedAt: now.Add(-time.Duration(s.hoursAgo) * time.Hour)},
			UserID:  u.ID,
			Content: s.content,
			Status:  models.ModerationApproved,
		}
		if err := gdb.Create(&shout).Error; err != nil {
			return err
		}
	}

	questions := []struct {
		username, content, answer string
		anonymous                 bool
		daysAgo                   int
	}{
		{
			username: "yue",
			content:  "文档树里的「私密文档」是怎么授权的？读者能看到子文档吗？",
			answer: `私密权限沿文档树向下继承：一处私密节点会挡住它下面的整棵子树。

读者可以在被挡住的页面发起阅读申请，由站主逐级审批；链上每个私密节点各自放行，不会因为批了一层就把里面全部打开。审批通过后该用户才看得见对应部分，其他访客仍然 404。`,
			daysAgo: 11,
		},
		{
			username:  "zhou",
			anonymous: true,
			content:   "站内 AI 问答用的是自己的语料，会不会把评论和私信也读进去？",
			answer: `不会。问答的语料只取已发布的文章、文档与问答三类，评论、私信、收藏这些互动数据都不在检索范围里，私密和隐藏内容同样被排除。

另外，检索只搬运相关段落，密钥也由提问者自己提供，站点不留存。`,
			daysAgo: 6,
		},
	}
	for _, q := range questions {
		var u models.User
		if err := gdb.Select("id").Where("username = ?", q.username).First(&u).Error; err != nil {
			continue
		}
		var count int64
		if err := gdb.Model(&models.Question{}).Where("content = ?", q.content).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			continue
		}
		asked := now.AddDate(0, 0, -q.daysAgo)
		answered := asked.Add(30 * time.Hour)
		question := models.Question{
			Base:       models.Base{CreatedAt: asked},
			UserID:     u.ID,
			Anonymous:  q.anonymous,
			Content:    q.content,
			Answer:     q.answer,
			Status:     models.QuestionAnswered,
			AnsweredAt: &answered,
			Public:     true,
		}
		if err := gdb.Create(&question).Error; err != nil {
			return err
		}
	}
	return nil
}

// seedReport 写一份年度小结。数字全部从库里现查，不写死：
// 演示库和真实库长什么样，报告就是什么样。
func seedReport(gdb *gorm.DB, owner models.User) error {
	const title = "2026 年度站点小结"
	var count int64
	if err := gdb.Model(&models.Document{}).Where("kind = ? AND title = ?", models.KindReport, title).
		Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	countOf := func(kind string) (int64, error) {
		var n int64
		err := gdb.Model(&models.Document{}).Where("kind = ? AND status = ?", kind, models.StatusPublished).
			Count(&n).Error
		return n, err
	}
	articles, err := countOf(models.KindArticle)
	if err != nil {
		return err
	}
	docs, err := countOf(models.KindDoc)
	if err != nil {
		return err
	}
	faqs, err := countOf(models.KindFAQ)
	if err != nil {
		return err
	}
	var links int64
	if err := gdb.Model(&models.DocReference{}).Count(&links).Error; err != nil {
		return err
	}
	var views int64
	if err := gdb.Model(&models.Document{}).Where("status = ?", models.StatusPublished).
		Select("COALESCE(SUM(view_count), 0)").Scan(&views).Error; err != nil {
		return err
	}

	content := fmt.Sprintf(`这一年站点多了一件更重要的事：把「写下来的东西」和「长期查阅的资料」放进了同一个地方。

## 现在有多少内容

| 类型 | 数量 |
| --- | --- |
| 已发布文章 | %d 篇 |
| 已发布文档 | %d 篇 |
| 问答 | %d 条 |
| 正文双向链接 | %d 条 |

正文里的双链把文章与文档串在一起，「说的其实是同一件事」的两篇之间都能一条路走到。所有已发布内容的阅读量累计 %d 次。

## 这一年做的几件事

- 把博客与文档合并进一张表，评论、点赞、收藏只维护一套；
- 导航从五个入口收到三个，其余收进页面内部；
- 文档目录、反向链接与知识图谱打通，写一篇新文章时能顺手补上旧文的引用；
- 封面与头像改成按内容生成，不再依赖图库。

## 明年想做什么

- 正文索引再加一层，让「我记得他写过一篇讲留白的文章」也能搜到；
- 书单与报告继续攒条目，这两块是今年才补齐的；
- 把部署与备份脚本再简化一遍，做到换一台机器半小时能恢复。

文中的数字都来自站点自己的统计，没有估算。`,
		articles, docs, faqs, links, views)

	created := time.Now().AddDate(0, 0, -3)
	report := models.Document{
		Base:        models.Base{CreatedAt: created, UpdatedAt: created},
		Kind:        models.KindReport,
		Title:       title,
		Abstract:    "按库里的真实统计，把这一年的内容规模、做过的事和明年的计划摊开来看。",
		Content:     content,
		AuthorID:    owner.ID,
		Tags:        []string{"period:2026", "年度"},
		Status:      models.StatusPublished,
		OpenComment: true,
		PublishedAt: &created,
	}
	if err := gdb.Create(&report).Error; err != nil {
		return err
	}
	return seedDocReferences(gdb, &report)
}
