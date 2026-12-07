package handlers

import (
	"fmt"
	"log"
	"math"
	"sort"
	"strings"
	"unicode"

	"folio/server/models"
)

var qaStopWords = map[string]bool{
	"什么": true, "怎么": true, "如何": true, "可以": true, "一个": true,
	"这个": true, "那个": true, "哪些": true, "为什么": true, "请问": true,
	"介绍": true, "一下": true, "是否": true, "有没有": true, "以及": true,
	"现在": true, "这里": true, "就是": true, "还是": true, "关于": true,
}

var qaSynonyms = map[string][]string{
	"登录": {"登陆", "账号", "密码"},
	"注册": {"账号", "邀请"},
	"邀请": {"邀请码", "注册"},
	"私信": {"消息", "聊天"},
	"消息": {"私信", "通知"},
	"收藏": {"收藏夹", "书签"},
	"封面": {"cover", "图片"},
	"存储": {"七牛", "对象存储", "图片"},
	"七牛": {"对象存储", "qiniu", "存储"},
	"部署": {"docker", "容器", "运行"},
	"导出": {"备份", "markdown", "zip"},
	"版本": {"历史", "恢复", "回滚"},
	"通知": {"消息", "提醒"},
	"评论": {"回复", "留言"},
	"主题": {"暗色", "明暗", "theme"},
	"问答": {"ai", "知识库", "提问"},
}

type qaSource struct {
	Ref      string   `json:"ref"`
	ID       uint     `json:"id,omitempty"`
	Kind     string   `json:"kind"`
	Title    string   `json:"title"`
	URL      string   `json:"url"`
	Category string   `json:"category,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Excerpt  string   `json:"excerpt"`
	Context  string   `json:"-"`
}

type qaChunk struct {
	Ref      string
	ID       uint
	Kind     string
	Title    string
	URL      string
	Category string
	Tags     []string
	Abstract string
	Text     string
	Keywords string
	Score    float64
}

func qaTerms(question string) []string {
	lower := strings.ToLower(question)
	terms := make([]string, 0, 32)
	seen := map[string]bool{}
	add := func(term string) {
		term = strings.TrimSpace(term)
		if runeLen(term) < 2 || qaStopWords[term] || seen[term] {
			return
		}
		seen[term] = true
		terms = append(terms, term)
	}
	var ascii strings.Builder
	var han []rune
	flushASCII := func() {
		if ascii.Len() >= 2 {
			add(ascii.String())
		}
		ascii.Reset()
	}
	flushHan := func() {
		for i := 0; i+1 < len(han); i += 1 {
			add(string(han[i : i+2]))
		}
		if len(han) >= 3 && len(han) <= 8 {
			add(string(han))
		}
		han = han[:0]
	}
	for _, r := range lower {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			flushHan()
			ascii.WriteRune(r)
		case unicode.Is(unicode.Han, r):
			flushASCII()
			han = append(han, r)
		default:
			flushASCII()
			flushHan()
		}
	}
	flushASCII()
	flushHan()

	expanded := append([]string(nil), terms...)
	for _, term := range terms {
		for _, synonym := range qaSynonyms[term] {
			if !seen[synonym] {
				seen[synonym] = true
				expanded = append(expanded, synonym)
			}
		}
	}
	return expanded
}

func qaNormalize(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func qaASCIIWord(term string) bool {
	if term == "" {
		return false
	}
	for _, r := range term {
		if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func qaASCIIAlnum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func qaContainsTerm(text, term string) bool {
	if !qaASCIIWord(term) {
		return strings.Contains(text, term)
	}
	for offset := 0; offset < len(text); {
		idx := strings.Index(text[offset:], term)
		if idx < 0 {
			return false
		}
		start := offset + idx
		end := start + len(term)
		beforeOK := start == 0 || !qaASCIIAlnum(text[start-1])
		afterOK := end >= len(text) || !qaASCIIAlnum(text[end])
		if beforeOK && afterOK {
			return true
		}
		offset = start + len(term)
	}
	return false
}

func qaCountTerm(text, term string) int {
	if !qaASCIIWord(term) {
		return strings.Count(text, term)
	}
	count := 0
	for offset := 0; offset < len(text); {
		idx := strings.Index(text[offset:], term)
		if idx < 0 {
			break
		}
		start := offset + idx
		end := start + len(term)
		beforeOK := start == 0 || !qaASCIIAlnum(text[start-1])
		afterOK := end >= len(text) || !qaASCIIAlnum(text[end])
		if beforeOK && afterOK {
			count += 1
		}
		offset = start + len(term)
	}
	return count
}

func qaFieldScore(text string, terms []string, idf map[string]float64) float64 {
	if text == "" {
		return 0
	}
	lower := strings.ToLower(text)
	score := 0.0
	for _, term := range terms {
		count := qaCountTerm(lower, term)
		if count > 0 {
			score += idf[term] * (1 + math.Log(float64(count)))
		}
	}
	return score
}

func qaChunkText(content string, target int) []string {
	content = strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\r", "\n")
	paragraphs := strings.Split(content, "\n\n")
	chunks := make([]string, 0, 8)
	var current strings.Builder
	flush := func() {
		text := strings.TrimSpace(current.String())
		if text != "" {
			chunks = append(chunks, text)
		}
		current.Reset()
	}
	for _, paragraph := range paragraphs {
		paragraph = strings.TrimSpace(paragraph)
		if paragraph == "" {
			continue
		}
		runes := []rune(paragraph)
		if len(runes) > target {
			for len(runes) > 0 {
				take := target
				if take > len(runes) {
					take = len(runes)
				}
				part := strings.TrimSpace(string(runes[:take]))
				if current.Len() > 0 {
					if runeLen(current.String())+runeLen(part) <= target {
						current.WriteString("\n\n")
						current.WriteString(part)
						flush()
					} else {
						flush()
						current.WriteString(part)
					}
				} else {
					current.WriteString(part)
				}
				runes = runes[take:]
			}
			continue
		}
		if current.Len() > 0 && runeLen(current.String())+runeLen(paragraph) > target {
			flush()
		}
		if current.Len() > 0 {
			current.WriteString("\n\n")
		}
		current.WriteString(paragraph)
	}
	flush()
	if len(chunks) == 0 {
		return nil
	}
	return chunks
}

// qaMatchTermLimit 限制候选过滤 LIKE 的词数：中文双词切分很容易超过十个词，
// 每个词要拼四列 LIKE，截断到前 8 个（原词优先，同义词在尾部）够覆盖问题主干，
// 也避免长问题在 MySQL longtext 上拼出过多无索引扫描条件。
const qaMatchTermLimit = 8

// retrieveQAContext 把已发布内容和站点帮助切块后按相关度排序，返回合并后的引用来源。
// viewer 用于按查看者身份过滤私密文档，需与 focus 分支的 canViewDocument 保持同一套可见性语义。
// 返回错误表示"检索没跑成"（DB 查询失败），调用方必须回 502，不能把它当成"站内没有资料"。
func (a *API) retrieveQAContext(question string, viewer *models.User, staff bool) ([]qaSource, error) {
	terms := qaTerms(question)
	if len(terms) == 0 {
		return nil, nil
	}
	phrase := qaNormalize(question)
	chunks := make([]qaChunk, 0, 160)

	var docs []models.Document
	docQuery := a.DB.Preload("Category").
		Where("status = ?", models.StatusPublished).
		Where("kind IN ?", models.AskKinds()).
		Where("search_hidden = ?", false)
	if hidden := a.hiddenDocIDs(viewer); len(hidden) > 0 {
		docQuery = docQuery.Where("documents.id NOT IN ?", hidden)
	}
	// 候选必须先按命中词过滤再截断：只按浏览数取前 500 条，
	// 新发布、零浏览的内容永远进不了问答语料，用户会误以为“站内没资料”。
	matchTerms := terms
	if len(matchTerms) > qaMatchTermLimit {
		matchTerms = matchTerms[:qaMatchTermLimit]
	}
	if len(matchTerms) > 0 {
		// 拼法与 search.go 的 build 保持一致（likePattern + ESCAPE '!'）。
		// OR 组外层必须显式加括号（同 logs.go / admin.go 的立规）：
		// 去掉后按 SQL 优先级，后面的 OR 分支会绕过 status/search_hidden/NOT IN，
		// 把私密或已隐藏文档泄进问答语料。
		parts := make([]string, 0, len(matchTerms))
		args := make([]any, 0, len(matchTerms)*4)
		for _, term := range matchTerms {
			like := likePattern(term)
			parts = append(parts, `(title LIKE ? ESCAPE '!' OR abstract LIKE ? ESCAPE '!' OR content LIKE ? ESCAPE '!' OR tags LIKE ? ESCAPE '!')`)
			args = append(args, like, like, like, like)
		}
		docQuery = docQuery.Where("("+strings.Join(parts, " OR ")+")", args...)
	}
	// 与列表/搜索同一时间排序（docs.go、search.go）：命中集仍超 500 时，
	// 热度排序会把低浏览的新文档再挤出去，复现按 view_count 截断的原 bug。
	if err := docQuery.Order("COALESCE(published_at, created_at) DESC, id DESC").Limit(500).Find(&docs).Error; err != nil {
		// 查询失败不能伪装成“站内没有相关资料”：把错误交回调用方回 502，
		// 前端才能区分"资料真的没有"和"检索暂时挂了"。
		log.Printf("检索问答语料失败: %v", err)
		return nil, fmt.Errorf("检索问答语料失败: %w", err)
	}
	for _, doc := range docs {
		category := ""
		if doc.Category != nil {
			category = doc.Category.Name
		}
		section := "articles"
		urlPath := ""
		if doc.Kind == models.KindDoc {
			section = "docs"
		}
		if doc.Kind == models.KindFAQ {
			// FAQ 没有独立详情页，引用统一指向问答列表页。
			urlPath = "/faq"
		}
		ref := fmt.Sprintf("%s-%d", doc.Kind, doc.ID)
		parts := qaChunkText(doc.Content, 620)
		if len(parts) == 0 {
			parts = []string{doc.Abstract}
		}
		for _, part := range parts {
			url := urlPath
			if url == "" {
				url = fmt.Sprintf("/%s/%d", section, doc.ID)
			}
			chunks = append(chunks, qaChunk{
				Ref:      ref,
				ID:       doc.ID,
				Kind:     doc.Kind,
				Title:    doc.Title,
				URL:      url,
				Category: category,
				Tags:     doc.Tags,
				Abstract: doc.Abstract,
				Text:     part,
			})
		}
	}

	// 非 documents 表的资源：媒体、项目、合集、策展、外链作品。
	// 早期问答只查 documents，用户问「有没有某个视频/项目/策展」时 AI 答没有，
	// 而这些实际都存在。这里各取标题+摘要做成轻量 chunk，回答只引用原文，不臆断。
	// 用同一 terms 粗筛，避免把整表读进来。
	// likeMatch 用变参列名，内部统一按 matchTerms（截断口径）拼条件，避免与 args 错位。
	likeMatch := func(cols ...string) string {
		parts := make([]string, 0, len(matchTerms))
		for range matchTerms {
			or := make([]string, 0, len(cols))
			for _, col := range cols {
				or = append(or, col+" LIKE ? ESCAPE '!'")
			}
			parts = append(parts, "("+strings.Join(or, " OR ")+")")
		}
		return "(" + strings.Join(parts, " OR ") + ")"
	}

	if len(matchTerms) > 0 {
		var media []models.MediaAsset
		a.DB.Where("status = ?", models.MediaStatusPublished).
			Where(likeMatch("title", "description", "tags"), mediaArgs(matchTerms, 3)...).
			Limit(120).Find(&media)
		for _, m := range media {
			chunks = append(chunks, qaChunk{
				Ref: "media-" + itoaUint(m.ID), ID: m.ID, Kind: "media",
				Title: m.Title, URL: "/media/" + m.AssetType,
				Tags: m.Tags, Abstract: clipRunesStr(m.Description, 200),
				Text: m.Description,
			})
		}

		var projects []models.Project
		a.DB.Where("visible = ?", true).
			Where(likeMatch("title", "summary", "outcome", "tags"), mediaArgs(matchTerms, 4)...).
			Limit(80).Find(&projects)
		for _, pr := range projects {
			url := pr.URL
			if url == "" {
				url = "/projects"
			}
			chunks = append(chunks, qaChunk{
				Ref: "project-" + itoaUint(pr.ID), ID: pr.ID, Kind: "project",
				Title: pr.Title, URL: url, Tags: pr.Tags,
				Abstract: clipRunesStr(pr.Summary, 200), Text: pr.Summary + " " + pr.Outcome,
			})
		}

		var seriesList []models.Series
		a.DB.Where(likeMatch("title", "description", "tags"), mediaArgs(matchTerms, 3)...).
			Limit(80).Find(&seriesList)
		for _, se := range seriesList {
			chunks = append(chunks, qaChunk{
				Ref: "series-" + itoaUint(se.ID), ID: se.ID, Kind: "series",
				Title: se.Title, URL: "/series/" + itoaUint(se.ID), Tags: se.Tags,
				Abstract: clipRunesStr(se.Description, 200), Text: se.Description,
			})
		}

		var cols []models.Collection
		a.DB.Where("visibility = ? AND status = ?", "public", models.ModerationApproved).
			Where(likeMatch("title", "description", "tags"), mediaArgs(matchTerms, 3)...).
			Limit(80).Find(&cols)
		for _, col := range cols {
			chunks = append(chunks, qaChunk{
				Ref: "collection-" + itoaUint(col.ID), ID: col.ID, Kind: "collection",
				Title: col.Title, URL: "/collections/" + itoaUint(col.ID), Tags: col.Tags,
				Abstract: clipRunesStr(col.Description, 200), Text: col.Description,
			})
		}

		var works []models.ExternalWork
		a.DB.Where("visible = ?", true).
			Where(likeMatch("title", "summary", "tags"), mediaArgs(matchTerms, 3)...).
			Limit(80).Find(&works)
		for _, w := range works {
			label := "人生轨迹"
			if w.Channel == models.WorkChannelWatch {
				label = "影音观止"
			}
			chunks = append(chunks, qaChunk{
				Ref: "work-" + itoaUint(w.ID), ID: w.ID, Kind: "work",
				Title: w.Title, URL: w.SourceURL, Tags: w.Tags,
				Abstract: clipRunesStr(w.Summary, 200), Text: w.Summary + " " + label + " " + w.Origin,
			})
		}
	}

	for _, entry := range siteHelpEntries(staff) {
		feature := entry.Feature
		route := feature.Route
		if route == "" {
			route = "/about#" + feature.ID
		}
		details := strings.Join(feature.Details, "\n")
		chunks = append(chunks, qaChunk{
			Ref:      "help-" + feature.ID,
			Kind:     "help",
			Title:    feature.Title,
			URL:      route,
			Category: entry.Category.Title,
			Abstract: feature.Summary,
			Text:     details,
			Keywords: strings.Join(feature.Keywords, " "),
		})
	}

	if len(chunks) == 0 {
		return nil, nil
	}
	// 每个 chunk 的检索文本只拼一次并小写化，避免按词重复分配大字符串。
	haystacks := make([]string, len(chunks))
	for i, chunk := range chunks {
		haystacks[i] = strings.ToLower(chunk.Title + "\n" + chunk.Abstract + "\n" + chunk.Text + "\n" + chunk.Keywords + "\n" + strings.Join(chunk.Tags, " "))
	}
	df := make(map[string]int, len(terms))
	for _, term := range terms {
		for _, haystack := range haystacks {
			if qaContainsTerm(haystack, term) {
				df[term] += 1
			}
		}
	}
	total := float64(len(chunks))
	idf := make(map[string]float64, len(terms))
	for _, term := range terms {
		idf[term] = math.Log(1 + total/float64(df[term]+1))
	}

	scored := make([]qaChunk, 0, len(chunks))
	for _, chunk := range chunks {
		tags := strings.Join(chunk.Tags, " ")
		titleLike := strings.ToLower(chunk.Title + "\n" + chunk.Keywords + "\n" + tags + "\n" + chunk.Category)
		bodyLike := strings.ToLower(chunk.Abstract + "\n" + chunk.Text)
		titleHits := 0
		matched := 0
		for _, term := range terms {
			inTitle := qaContainsTerm(titleLike, term)
			inBody := qaContainsTerm(bodyLike, term)
			if inTitle {
				titleHits += 1
			}
			if inTitle || inBody {
				matched += 1
			}
		}
		// 归一化结果只算一次：正文本就最重，重复归一化会明显放大短请求的开销。
		var normTitle, normTags, normText string
		phraseMatch := false
		if phrase != "" {
			normTitle = qaNormalize(chunk.Title)
			normTags = qaNormalize(tags)
			normText = qaNormalize(chunk.Text)
			phraseMatch = strings.Contains(normTitle, phrase) ||
				strings.Contains(normTags, phrase) ||
				strings.Contains(normText, phrase)
		}
		// 中文双字词很容易在无关段落里偶然出现；没有标题/关键词命中时，至少要有两个词命中才保留。
		if titleHits == 0 && matched < 2 && !phraseMatch {
			continue
		}
		score := qaFieldScore(chunk.Title, terms, idf)*8 +
			qaFieldScore(tags, terms, idf)*6 +
			qaFieldScore(chunk.Category, terms, idf)*4 +
			qaFieldScore(chunk.Abstract, terms, idf)*3 +
			qaFieldScore(chunk.Text, terms, idf)
		if chunk.Keywords != "" {
			score += qaFieldScore(chunk.Keywords, terms, idf) * 7
		}
		if phrase != "" {
			if strings.Contains(normTitle, phrase) {
				score += 16
			}
			if strings.Contains(normTags, phrase) {
				score += 10
			}
			if strings.Contains(normText, phrase) {
				score += 5
			}
		}
		if score <= 0 {
			continue
		}
		chunk.Score = score
		scored = append(scored, chunk)
	}
	if len(scored) == 0 {
		return nil, nil
	}
	sort.SliceStable(scored, func(i, j int) bool { return scored[i].Score > scored[j].Score })

	selected := make([]qaChunk, 0, 10)
	perRef := map[string]int{}
	helpCount := 0
	for _, chunk := range scored {
		if len(selected) >= 10 {
			break
		}
		if perRef[chunk.Ref] >= 2 {
			continue
		}
		// 站点帮助最多占 3 段，避免内容类问题被功能说明淹没。
		if chunk.Kind == "help" {
			if helpCount >= 3 {
				continue
			}
			helpCount += 1
		}
		selected = append(selected, chunk)
		perRef[chunk.Ref] += 1
	}

	sources := make([]qaSource, 0, len(selected))
	index := map[string]int{}
	totalChars := 0
	for _, chunk := range selected {
		excerpt := plainText(chunk.Text, 900)
		if excerpt == "" {
			excerpt = plainText(chunk.Abstract, 900)
		}
		if idx, ok := index[chunk.Ref]; ok {
			remaining := 7200 - totalChars
			if remaining <= 0 {
				break
			}
			add := truncateRunes(excerpt, remaining)
			if add != "" {
				sources[idx].Excerpt += "\n…\n" + add
				totalChars += runeLen(add)
			}
			continue
		}
		if totalChars+runeLen(excerpt) > 7200 {
			continue
		}
		sources = append(sources, qaSource{
			Ref:      chunk.Ref,
			ID:       chunk.ID,
			Kind:     chunk.Kind,
			Title:    chunk.Title,
			URL:      chunk.URL,
			Category: chunk.Category,
			Tags:     chunk.Tags,
			Excerpt:  excerpt,
		})
		index[chunk.Ref] = len(sources) - 1
		totalChars += runeLen(excerpt)
		if len(sources) >= 8 {
			break
		}
	}
	return sources, nil
}

// mediaArgs 把每个 term 重复 n 次（每列一个 like），顺序与 likeMatch 的列一致。
func mediaArgs(terms []string, n int) []any {
	out := make([]any, 0, len(terms)*n)
	for _, term := range terms {
		like := likePattern(term)
		for i := 0; i < n; i++ {
			out = append(out, like)
		}
	}
	return out
}
