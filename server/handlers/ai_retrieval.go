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

// qaTerms 对问题分词并生成检索词项。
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

// qaNormalize 规范化文本以用于匹配。
func qaNormalize(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// qaASCIIWord 判断词项是否由 ASCII 字母数字组成。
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

// qaASCIIAlnum 判断字节是否为 ASCII 字母或数字。
func qaASCIIAlnum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// qaFindASCII 从 offset 起查找带词边界的 ASCII 词项，返回起始字节位置，找不到返回 -1。
func qaFindASCII(text, term string, offset int) int {
	for offset < len(text) {
		idx := strings.Index(text[offset:], term)
		if idx < 0 {
			return -1
		}
		start := offset + idx
		end := start + len(term)
		beforeOK := start == 0 || !qaASCIIAlnum(text[start-1])
		afterOK := end >= len(text) || !qaASCIIAlnum(text[end])
		if beforeOK && afterOK {
			return start
		}
		offset = start + len(term)
	}
	return -1
}

// qaContainsTerm 判断文本是否包含指定词项。
func qaContainsTerm(text, term string) bool {
	if !qaASCIIWord(term) {
		return strings.Contains(text, term)
	}
	return qaFindASCII(text, term, 0) >= 0
}

// qaCountTerm 统计词项在文本中出现的次数。
func qaCountTerm(text, term string) int {
	if !qaASCIIWord(term) {
		return strings.Count(text, term)
	}
	count := 0
	for offset := 0; ; {
		start := qaFindASCII(text, term, offset)
		if start < 0 {
			return count
		}
		count++
		offset = start + len(term)
	}
}

// qaFieldScore 按词项权重计算字段相关性得分。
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

// qaChunkText 将长文本按目标长度切分为检索片段。
func qaChunkText(content string, target int) []string {
	content = strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\r", "\n")
	paragraphs := strings.Split(content, "\n\n")
	chunks := make([]string, 0, 8)
	var current strings.Builder
	currentRunes := 0
	flush := func() {
		if text := strings.TrimSpace(current.String()); text != "" {
			chunks = append(chunks, text)
		}
		current.Reset()
		currentRunes = 0
	}
	// flushAfter 用于超长段落的片段：和上一段拼满后立刻收尾，不再留给下一段。
	appendPart := func(part string, runes int, flushAfter bool) {
		if currentRunes > 0 && currentRunes+runes <= target {
			current.WriteString("\n\n")
			current.WriteString(part)
			currentRunes += 2 + runes
			if flushAfter {
				flush()
			}
			return
		}
		if currentRunes > 0 {
			flush()
		}
		current.WriteString(part)
		currentRunes = runes
	}
	for _, paragraph := range paragraphs {
		paragraph = strings.TrimSpace(paragraph)
		if paragraph == "" {
			continue
		}
		runes := []rune(paragraph)
		if len(runes) > target {
			for len(runes) > 0 {
				take := min(target, len(runes))
				part := strings.TrimSpace(string(runes[:take]))
				appendPart(part, runeLen(part), true)
				runes = runes[take:]
			}
			continue
		}
		appendPart(paragraph, len(runes), false)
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
		cond, args := likeMatchWhere(matchTerms, "title", "abstract", "content", "tags")
		docQuery = docQuery.Where(cond, args...)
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
		if doc.Kind == models.KindDoc {
			section = "docs"
		}
		ref := fmt.Sprintf("%s-%d", doc.Kind, doc.ID)
		parts := qaChunkText(doc.Content, 620)
		if len(parts) == 0 {
			parts = []string{doc.Abstract}
		}
		for _, part := range parts {
			url := fmt.Sprintf("/%s/%d", section, doc.ID)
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

	// 用同一 terms 粗筛，避免把整表读进来；条件与参数统一由 likeMatchWhere 生成。
	if len(matchTerms) > 0 {
		var projects []models.Project
		cond, args := likeMatchWhere(matchTerms, "title", "summary", "outcome", "tags")
		if err := a.DB.Where("visible = ?", true).
			Where(cond, args...).
			Limit(80).Find(&projects).Error; err != nil {
			return nil, err
		}
		for _, pr := range projects {
			url := pr.URL
			if url == "" {
				url = "/#projects"
			}
			chunks = append(chunks, qaChunk{
				Ref: "project-" + fmt.Sprint(pr.ID), ID: pr.ID, Kind: "project",
				Title: pr.Title, URL: url, Tags: pr.Tags,
				Abstract: clipRunesStr(pr.Summary, 200), Text: pr.Summary + " " + pr.Outcome,
			})
		}

		var seriesList []models.Series
		cond, args = likeMatchWhere(matchTerms, "title", "description", "tags")
		if err := a.DB.Where(cond, args...).
			Limit(80).Find(&seriesList).Error; err != nil {
			return nil, err
		}
		for _, se := range seriesList {
			chunks = append(chunks, qaChunk{
				Ref: "series-" + fmt.Sprint(se.ID), ID: se.ID, Kind: "series",
				Title: se.Title, URL: "/series/" + fmt.Sprint(se.ID), Tags: se.Tags,
				Abstract: clipRunesStr(se.Description, 200), Text: se.Description,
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
