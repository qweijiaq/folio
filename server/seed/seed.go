package seed

import (
	"errors"
	"log"
	"os"
	"strings"
	"time"

	"folio/server/config"
	"folio/server/models"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// md 让示例正文可以用 § 表示反引号，避免在 Go 原始字符串里出现反引号。
func md(s string) string { return strings.ReplaceAll(s, "§", "`") }

type seedUser struct {
	username, nickname, bio, role string
}

type seedDoc struct {
	key, kind, title, abstract, content, author string
	tags                                        []string
	status, parent                              string
	daysAgo, sort, views                        int
}

// Run 在数据库为空时写入演示内容与默认账号。
func Run(gdb *gorm.DB, cfg config.Config) error {
	var count int64
	if err := gdb.Model(&models.User{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		// 老库：基础演示数据已经写过，这里只把资源型内容（问答、
		// 系列与项目）按标题逐条补齐；每一条都先查存在，
		// 重复启动不会重复插入，也不会覆盖作者自己改过的内容。
		return seedExtras(gdb)
	}
	seedPwd, err := seedPassword(cfg)
	if err != nil {
		return err
	}
	// 整个种子过程跑在一个事务里：任一步失败都整体回滚，不留半套演示数据。
	return gdb.Transaction(func(tx *gorm.DB) error {
		return seedData(tx, cfg, seedPwd)
	})
}

// seedData 在事务内写入全部演示数据。
func seedData(tx *gorm.DB, cfg config.Config, seedPwd string) error {
	log.Println("首次启动，写入演示内容…")
	// seedFirstErr 收集首个写入错误：事务里吞掉 err 会让半套演示数据提交成功。
	var seedFirstErr error
	must := func(err error) {
		if err != nil && seedFirstErr == nil {
			seedFirstErr = err
		}
	}
	now := time.Now()
	hash, err := bcrypt.GenerateFromPassword([]byte(seedPwd), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	users := map[string]*models.User{}
	defs := []seedUser{
		{"weijia", "微嘉", "在代码与文字之间，搭一座自己的知识花园。", models.RoleSuperAdmin},
		{"lin", "林间", "前端工程师，关心排版、留白与阅读体验。", models.RoleAdmin},
		{"chen", "陈默", "写 Go，做后端，偶尔翻译一些文章。", models.RoleUser},
		{"yue", "月白", "界面设计师，研究字、留白与动效。", models.RoleUser},
		{"zhou", "周行", "产品经理，业余做一档慢访谈播客。", models.RoleUser},
	}
	for i, d := range defs {
		u := models.User{
			Base:     models.Base{CreatedAt: now.AddDate(0, 0, -120+i*10), UpdatedAt: now},
			Username: d.username,
			Nickname: d.nickname,
			Email:    d.username + "@example.com",
			Password: string(hash),
			Bio:      d.bio,
			Role:     d.role,
		}
		if err := tx.Create(&u).Error; err != nil {
			return err
		}
		users[d.username] = &u
	}

	categories := map[string]*models.Category{}
	for i, name := range []string{"工程", "设计", "阅读", "产品", "写作"} {
		category := models.Category{
			Base: models.Base{CreatedAt: now.AddDate(0, 0, -100), UpdatedAt: now},
			Name: name,
			Sort: i + 1,
		}
		if err := tx.Create(&category).Error; err != nil {
			return err
		}
		categories[name] = &category
	}

	docs := seedDocs()

	byKey := map[string]*models.Document{}
	for i, sd := range seedDocList(docs) {
		created := now.AddDate(0, 0, -sd.daysAgo).Add(-time.Duration(i) * 37 * time.Minute)
		d := models.Document{
			Base:        models.Base{CreatedAt: created, UpdatedAt: created},
			Kind:        sd.kind,
			Title:       sd.title,
			Abstract:    sd.abstract,
			Content:     sd.content,
			AuthorID:    users[sd.author].ID,
			Tags:        sd.tags,
			Status:      sd.status,
			Sort:        sd.sort,
			OpenComment: true,
			ViewCount:   sd.views,
			Pinned:      sd.key == "together",
		}
		if sd.status == models.StatusPublished {
			t := created
			d.PublishedAt = &t
		}
		if sd.parent != "" {
			if p, ok := byKey[sd.parent]; ok {
				pid := p.ID
				d.ParentID = &pid
			}
		}
		if err := tx.Create(&d).Error; err != nil {
			return err
		}
		byKey[sd.key] = &d
	}

	articleCategories := map[string]string{
		"together": "写作", "cover": "设计", "goserver": "工程", "css": "设计",
		"cards": "阅读", "light": "产品", "infoarch": "产品", "whitespace": "设计",
		"reader": "阅读", "podcast": "写作",
	}
	for key, categoryName := range articleCategories {
		article, ok := byKey[key]
		if !ok {
			continue
		}
		category, ok := categories[categoryName]
		if !ok {
			continue
		}
		article.CategoryID = &category.ID
		must(tx.Model(article).UpdateColumn("category_id", category.ID).Error)
	}

	doc := func(key string) *models.Document { return byKey[key] }
	user := func(name string) *models.User { return users[name] }

	type likeSeed struct{ user, doc string }
	likes := []likeSeed{
		{"lin", "together"}, {"lin", "cover"}, {"lin", "goserver"}, {"lin", "css"},
		{"chen", "together"}, {"chen", "cards"}, {"chen", "light"},
		{"weijia", "css"}, {"weijia", "design"},
		{"lin", "design"}, {"lin", "handbook"}, {"chen", "models"},
		{"lin", "whitespace"}, {"chen", "whitespace"}, {"weijia", "whitespace"},
		{"weijia", "reader"}, {"yue", "reader"}, {"lin", "reader"},
		{"zhou", "podcast"}, {"weijia", "infoarch"}, {"yue", "infoarch"},
		{"weijia", "motion"}, {"yue", "design"}, {"zhou", "together"},
		{"chen", "emptystate"}, {"lin", "emptystate"},
	}
	for _, l := range likes {
		d := doc(l.doc)
		if d == nil {
			continue
		}
		must(tx.Create(&models.Like{Base: models.Base{CreatedAt: now.Add(-48 * time.Hour)}, UserID: user(l.user).ID, DocID: d.ID}).Error)
	}
	favs := []likeSeed{
		{"lin", "cover"}, {"chen", "together"}, {"chen", "light"}, {"weijia", "components"},
		{"yue", "reader"}, {"zhou", "reader"}, {"lin", "whitespace"}, {"chen", "motion"},
		{"weijia", "reader"},
	}
	for _, f := range favs {
		d := doc(f.doc)
		if d == nil {
			continue
		}
		must(tx.Create(&models.Favorite{Base: models.Base{CreatedAt: now.Add(-24 * time.Hour)}, UserID: user(f.user).ID, DocID: d.ID}).Error)
	}

	// 评论：一篇根评论 + 两条回复
	root := models.Comment{
		Base: models.Base{CreatedAt: now.Add(-40 * time.Hour)}, DocID: doc("together").ID,
		UserID: user("lin").ID, Content: "看到“分类是给读者看的，不是给数据库看的”这句，突然想通了自己项目里那些奇怪的分类字段。",
	}
	must(tx.Create(&root).Error)
	tx.Create(&models.Comment{
		Base: models.Base{CreatedAt: now.Add(-38 * time.Hour)}, DocID: doc("together").ID,
		UserID: user("weijia").ID, Content: "对，很多结构其实是历史遗留，不是内容真的需要。",
		ParentID: &root.ID, ReplyToName: "林间",
	})
	tx.Create(&models.Comment{
		Base: models.Base{CreatedAt: now.Add(-30 * time.Hour)}, DocID: doc("together").ID,
		UserID: user("chen").ID, Content: "从后端角度看，少一张表真的能少很多同步逻辑。",
	})
	tx.Create(&models.Comment{
		Base: models.Base{CreatedAt: now.Add(-22 * time.Hour)}, DocID: doc("cover").ID,
		UserID: user("lin").ID, Content: "“统一不是让所有东西长得一样，而是让所有东西看起来像来自同一个地方。”收藏了。",
	})

	spaceRoot := models.Comment{
		Base: models.Base{CreatedAt: now.Add(-18 * time.Hour)}, DocID: doc("whitespace").ID,
		UserID: user("lin").ID, Content: "留白和空状态确实是同一件事的两面：一个处理空间，一个处理预期。",
	}
	must(tx.Create(&spaceRoot).Error)
	tx.Create(&models.Comment{
		Base: models.Base{CreatedAt: now.Add(-16 * time.Hour)}, DocID: doc("whitespace").ID,
		UserID: user("yue").ID, Content: "对，空状态其实是“内容缺席时的留白”。",
		ParentID: &spaceRoot.ID, ReplyToName: "林间",
	})
	tx.Create(&models.Comment{
		Base: models.Base{CreatedAt: now.Add(-14 * time.Hour)}, DocID: doc("reader").ID,
		UserID: user("weijia").ID, Content: "“盒子之间的通道”这个说法很准确。我的问题往往不是盒子太少，而是通道太长。",
	})
	tx.Create(&models.Comment{
		Base: models.Base{CreatedAt: now.Add(-11 * time.Hour)}, DocID: doc("infoarch").ID,
		UserID: user("zhou").ID, Content: "三个入口的划分很清楚。我自己的站还停在“全部塞进导航”的阶段。",
	})
	tx.Create(&models.Comment{
		Base: models.Base{CreatedAt: now.Add(-9 * time.Hour)}, DocID: doc("motion").ID,
		UserID: user("lin").ID, Content: "时长那组数字很实用，尤其是微反馈 80–120ms。",
	})

	// 私信
	tx.Create(&models.Message{
		Base: models.Base{CreatedAt: now.Add(-6 * time.Hour)}, SenderID: user("lin").ID, ReceiverID: user("weijia").ID,
		Content: "封面生成器那段代码有开源吗？想用在自己的站点里。",
	})
	tx.Create(&models.Message{
		Base: models.Base{CreatedAt: now.Add(-5 * time.Hour)}, SenderID: user("weijia").ID, ReceiverID: user("lin").ID,
		Content: "就在这个项目里，server/art/art.go。可以直接拿走，记得换一组调色板。",
	})
	tx.Create(&models.Message{
		Base: models.Base{CreatedAt: now.Add(-3 * time.Hour)}, SenderID: user("lin").ID, ReceiverID: user("weijia").ID,
		Content: "好，周末试试。另外文档树的侧边栏也很好用。",
	})
	tx.Create(&models.Message{
		Base: models.Base{CreatedAt: now.Add(-26 * time.Hour)}, SenderID: user("chen").ID, ReceiverID: user("weijia").ID,
		Content: "数据模型那篇我补充了一条评论，有空看看。",
	})
	tx.Create(&models.Message{
		Base: models.Base{CreatedAt: now.Add(-4 * time.Hour)}, SenderID: user("yue").ID, ReceiverID: user("weijia").ID,
		Content: "首页的排版我很喜欢，动效那篇要不要一起写？",
	})
	tx.Create(&models.Message{
		Base: models.Base{CreatedAt: now.Add(-2 * time.Hour)}, SenderID: user("weijia").ID, ReceiverID: user("yue").ID,
		Content: "好啊，我先把结构列出来，你来补动效部分。",
	})
	tx.Create(&models.Message{
		Base: models.Base{CreatedAt: now.Add(-8 * time.Hour)}, SenderID: user("zhou").ID, ReceiverID: user("weijia").ID,
		Content: "播客那篇可以转载到我的 newsletter 吗？会附上原文链接。",
	})

	// 通知
	docTogether := doc("together")
	tx.Create(&models.Notification{
		Base: models.Base{CreatedAt: now.Add(-39 * time.Hour)}, UserID: user("weijia").ID,
		ActorID: user("lin").ID, Type: models.NotifyComment, DocID: &docTogether.ID,
		DocKind: docTogether.Kind, DocTitle: docTogether.Title, Content: "看到“分类是给读者看的”这句……",
	})
	docCover := doc("cover")
	tx.Create(&models.Notification{
		Base: models.Base{CreatedAt: now.Add(-12 * time.Hour)}, UserID: user("weijia").ID,
		ActorID: user("lin").ID, Type: models.NotifyLike, DocID: &docCover.ID,
		DocKind: docCover.Kind, DocTitle: docCover.Title, Read: true,
	})
	docWhitespace := doc("whitespace")
	tx.Create(&models.Notification{
		Base: models.Base{CreatedAt: now.Add(-18 * time.Hour)}, UserID: user("yue").ID,
		ActorID: user("lin").ID, Type: models.NotifyComment, DocID: &docWhitespace.ID,
		DocKind: docWhitespace.Kind, DocTitle: docWhitespace.Title, Content: "留白和空状态确实是同一件事的两面……",
	})
	docReader := doc("reader")
	tx.Create(&models.Notification{
		Base: models.Base{CreatedAt: now.Add(-14 * time.Hour)}, UserID: user("zhou").ID,
		ActorID: user("weijia").ID, Type: models.NotifyComment, DocID: &docReader.ID,
		DocKind: docReader.Kind, DocTitle: docReader.Title, Content: "“盒子之间的通道”这个说法很准确……",
	})

	// 重新计算计数，保证互动与数字一致
	for _, d := range byKey {
		var likeCount, favCount, commentCount int64
		must(tx.Model(&models.Like{}).Where("doc_id = ?", d.ID).Count(&likeCount).Error)
		must(tx.Model(&models.Favorite{}).Where("doc_id = ?", d.ID).Count(&favCount).Error)
		must(tx.Model(&models.Comment{}).Where("doc_id = ?", d.ID).Count(&commentCount).Error)
		must(tx.Model(&models.Document{}).Where("id = ?", d.ID).Updates(map[string]any{
			"like_count":     likeCount,
			"favorite_count": favCount,
			"comment_count":  commentCount,
			"updated_at":     d.UpdatedAt,
		}).Error)
	}
	// 资源型内容与 UGC 在基础数据之后补：它们依赖上面的用户与内容 ID，
	// 所以放在同一个事务里，任一步失败整体回滚。
	if err := seedExtras(tx); err != nil {
		return err
	}
	if seedFirstErr != nil {
		return seedFirstErr
	}
	if cfg.Demo {
		log.Printf("演示数据已写入：%d 位用户、%d 篇内容；账号 weijia / %s", len(users), len(byKey), seedPwd)
	} else {
		log.Printf("演示数据已写入：%d 位用户、%d 篇内容", len(users), len(byKey))
	}
	return nil
}

// seedPassword 决定演示账号口令：优先环境变量；没设置时只有演示模式
// 才沿用固定口令（scripts/dev-mock.sh 依赖它），否则要求显式配置。
func seedPassword(cfg config.Config) (string, error) {
	if pwd := strings.TrimSpace(os.Getenv("FOLIO_SEED_PASSWORD")); pwd != "" {
		return pwd, nil
	}
	if cfg.Demo {
		return "folio1234", nil
	}
	return "", errors.New("未设置 FOLIO_SEED_PASSWORD：非演示模式写入种子数据需要显式指定演示账号口令")
}

// seedDocList 保证父文档先于子文档创建。
func seedDocList(list []seedDoc) []seedDoc {
	out := make([]seedDoc, 0, len(list))
	added := map[string]bool{}
	var add func(d seedDoc)
	add = func(d seedDoc) {
		if added[d.key] {
			return
		}
		if d.parent != "" && !added[d.parent] {
			for _, p := range list {
				if p.key == d.parent {
					add(p)
					break
				}
			}
		}
		added[d.key] = true
		out = append(out, d)
	}
	for _, d := range list {
		add(d)
	}
	return out
}

// EnsureDailyStats 在演示模式下为历史阅读量补一份近 30 天的展示数据。
// 只在统计表为空时执行，不会覆盖真实访问数据；FOLIO_DEMO=0 时不会调用。
func EnsureDailyStats(gdb *gorm.DB) error {
	var count int64
	if err := gdb.Model(&models.DocDailyStat{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	var docs []models.Document
	if err := gdb.Where("status = ? AND view_count > 0", models.StatusPublished).Find(&docs).Error; err != nil {
		return err
	}
	now := time.Now()
	stats := make([]models.DocDailyStat, 0, len(docs)*30)
	for _, doc := range docs {
		weights := make([]int, 30)
		sum := 0
		for i := 0; i < 30; i++ {
			weight := 20 + int((uint64(doc.ID)*37+uint64(i)*19+uint64(doc.ViewCount))%53)
			if i > 22 {
				weight += 18
			}
			weights[i] = weight
			sum += weight
		}
		remaining := doc.ViewCount
		for i := 0; i < 30; i++ {
			views := doc.ViewCount * weights[i] / sum
			if i == 29 {
				views = remaining
			}
			if views > remaining {
				views = remaining
			}
			remaining -= views
			if views <= 0 {
				continue
			}
			stats = append(stats, models.DocDailyStat{
				DocID: doc.ID,
				Day:   now.AddDate(0, 0, i-29).Format("2006-01-02"),
				Views: views,
			})
		}
	}
	if len(stats) == 0 {
		return nil
	}
	return gdb.CreateInBatches(&stats, 100).Error
}
