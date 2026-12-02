# Folio 门面升级（Facade Refresh）Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把 Folio 从"内容站点"升级为可信的个人门面：分层叙事首页、人格化的 About/Projects、强化手绘纸墨视觉工艺、首屏性能达标（Go 直出 + 压缩 + 缓存 + canvas 治理），且部署仍是单 Go 二进制。

**Architecture:** 不引入 Node SSR——Go 在 `/` 路由用同一套数据查询渲染首屏静态壳（与 Vue 模板类名一致）注入 `#app`，并注入 `<script type="application/json" id="folio-boot">` 引导数据供前端首帧消费；Vue 挂载后接管交互。CSS 按路由拆包；字体维持系统栈并跨平台修正栈序。视觉工艺以设计令牌统一（字号/间距/线宽/动效）。

**Tech Stack:** Go 1.26 + Gin + GORM（SQLite/MySQL）、Vue 3 + Vite、原生 CSS 变量、rough.js（已有）。

**Spec:** 2026-12-03 门面评估报告（4 主题 32 条，A 叙事 / B 身份分享 / C 视觉工艺 / D 首屏性能）+ 用户四项决策（全选主题、Go 首屏直出、系统字体栈、含结构性工程）。原审计计划：docs/superpowers/plans/2026-12-02-audit-fixes.md。

## Global Constraints

- 不新增 npm / go.mod 依赖（gzip 用 stdlib `compress/gzip`；不自托管字体）。
- CSP 为 `script-src 'self'`（server/handlers/security.go）：禁止内联可执行脚本；`<script type="application/json">` 引导块必须对 `<` 做 HTML 转义（`html.EscapeString` 会破坏 JSON 合法性 → 用 `strings.NewReplacer("<", "\\u003c", ">", "\\u003e", "&", "\\u0026")` 处理序列化结果）。
- 用户可见文案中文；提交 `feat(facade): …` / `fix(perf): …` / `refactor(styles): …` 风格。
- 每任务全绿门禁：`cd server && go vet ./... && go test ./... -count=1`；`cd web && npx vitest run && npm run build`；涉及页面行为追加 `npx playwright test`（17 例基线必须保持全绿）。
- 行号为 main@a32cf24 锚点，动手前 grep 重定位；所有视觉任务用 light/dark 双主题验证。
- 键名/字段命名既有约定：JSON 用 camelCase，GORM 列用 snake_case；新增设置项必须有后端默认值（`EnsureSiteSetting` 兜底）。

## 任务总览（4 波 15 任务）

- **F1 地基与门面结构（T1-T8）**：压缩缓存 → 首屏直出 → SEO 补全 → 主人身份模型 → 首页叙事 → 导航 → About → Projects。
- **F2 视觉工艺（T9-T13）**：封面/canvas → 排版令牌 → 线语法节奏 → 动效 → 字体栈。
- **F3 工程收尾（T14-T15）**：CSS 路由拆包 → 补漏与验证。

并行约束：T5/T6/T7 均改 Home/App/About 边界不重叠但共享 siteInfo 契约（T4 先行）；T9 与 T14 都动样式文件，串行；T10/T11/T12 串行（同文件 base.css/pages/*）。

---

### Task 1: 静态资源压缩与缓存

**Files:**
- Create: `server/handlers/compress.go`
- Modify: `server/main.go`（gin 中间件链）、`server/handlers/routes.go` 或 main.go 静态服务处
- Test: `server/handlers/api_test.go`

**Interfaces:**
- Produces: `compress.Gzip()` 风格的 `func Gzip() gin.HandlerFunc`：仅当请求 `Accept-Encoding` 含 gzip 且响应 Content-Type 属文本类（`text/`, `application/json`, `application/javascript`, `image/svg+xml`）时压缩；`Content-Length < 1024` 不压；设置 `Vary: Accept-Encoding`。
- Produces: `/assets/*` 响应头 `Cache-Control: public, max-age=31536000, immutable`；`ServeIndex` 保持 `no-cache` 并补 `ETag`（SHA1 of body，支持 304）。

- [ ] Step 1: 写失败测试（api_test.go）：`TestGzipCompressesJSON`（请求带 Accept-Encoding: gzip → 响应 `Content-Encoding: gzip` 且解压得原 JSON）、`TestGzipSkipsSmallOrBinary`（<1KB 或不支持编码不压）、`TestAssetsImmutableCache`（GET `/assets/<任意已存在文件>` → `Cache-Control` 含 `immutable`；用 temp dist 目录写假文件）、`TestIndexETag304`（两次 GET `/`，第二次带 If-None-Match → 304）。
- [ ] Step 2: 运行确认失败（404/无头）。
- [ ] Step 3: 实现 gzip 中间件（`compress/gzip` + `gin.ResponseWriter` 包装，WriteHeader 前决定是否压；注意不要包 WebSocket 升级路径 `/api/ws` 与 SSE `/api/ai/ask/stream`——路径白名单跳过）。
- [ ] Step 4: main.go 挂载顺序：`Recovery → SecurityHeaders → Gzip → BodyLimit → CORS`（gzip 在 BodyLimit 之后亦可，二选一注释说明）；静态 assets 用 `r.StaticFS` 前包一层设置头的 handler（`http.FileServer` 外再 Wrap），或对 `/assets` 单独 `r.GET("/assets/*filepath")`。
- [ ] Step 5: ServeIndex 计算 ETag（`crypto/sha1` of page bytes），If-None-Match 命中回 304。
- [ ] Step 6: 全绿 + curl 冒烟：`curl -sI -H 'Accept-Encoding: gzip' localhost:8080/assets/<js>` 验证头；commit `perf(server): 文本响应 gzip 与静态资源长缓存`。

### Task 2: 首页首屏直出（Go shell + boot 数据）

**Files:**
- Create: `server/handlers/home_shell.go`
- Modify: `server/handlers/site.go`（抽出共享查询 `homeData(viewer)` 返回结构化数据，SiteHome 复用之）
- Modify: `server/handlers/seo.go`（ServeIndex：path == "/" 时注入 shell 与 boot JSON）
- Modify: `web/src/stores/site.js`、`web/src/views/Home.vue`（优先读 boot）
- Test: `server/handlers/api_test.go`（首页 HTML 断言）、`web/src/stores/__tests__/boot.test.js`

**Interfaces:**
- Consumes: T1 的 ServeIndex ETag 逻辑（先后可调换，若并行则各自独立）。
- Produces: `homeData(viewer *models.User) (homePayload, error)` 结构体含：Site、Stats{articles,docs,views,users,startYear,lastUpdated}、Featured、Recent[]、Docs[]、Tags[]、Projects[]（T8 前为空）、Curated[]（T5 前为 nil）。SiteHome 序列化不变（向后兼容额外字段）。
- Produces: `renderHomeShell(p homePayload) template.HTML`：输出与 `web/src/views/Home.vue` hero 完全同构的首屏标记（类名 `hero/hero-copy/eyebrow/h1/hero-lede/hero-actions/hero-stats/hero-feature`，含头像 `<img src="/api/art/avatar.svg?seed=...">` 与置顶卡），供 `injectHomeShell(html string, shell template.HTML) string` 替换 `<div id="app"></div>` 为 `<div id="app">shell</div>`。
- Produces: `injectBootData(html, json []byte) string` 在 `</body>` 前插入 `<script type="application/json" id="folio-boot">…</script>`，序列化后做 `<>&` → `\u003c\u003e\u0026` 替换。
- Produces: 前端 `web/src/stores/site.js` 新增 `readBoot()`：解析 `#folio-boot`，返回 `{site,home}` 或 null；Home.vue onMounted 先 `const boot = readBoot(); if (boot?.home) use it` 否则 fetch `/site`。

- [ ] Step 1: api_test 失败用例：`TestHomeSSRShell`——GET `/`（未登录）含 `hero-copy` 且含站名文本、含 `id="folio-boot"`、JSON 可被 `json.Unmarshal` 解析且 `home.stats.articles` 为数字；HTML 中无 `</script>` 注入面（预置一篇标题含 `</script><script>` 的文章后断言其被转义，且 boot JSON 不含裸 `</script>`）。
- [ ] Step 2: 确认失败。
- [ ] Step 3: 重构 site.go：把 SiteHome 内的查询抽成 `homeData()`（错误语义不变），SiteHome 只做 JSON 输出；stats 增加 `startYear`（最早 published 文章年份或站点创建年）与 `lastUpdated`（最新 published_at）。
- [ ] Step 4: home_shell.go 实现渲染与注入；ServeIndex 仅对 `path == "/"` 生效（其余路由原逻辑），注入失败时回落原始 index（记录日志，不 500）。
- [ ] Step 5: 前端 readBoot + Home.vue 消费（有 boot 时 `loading=false` 直接渲染，不请求 /site；保留 fetch 兜底用于导航后重访）；App.vue 的 `loadSite()` 在 boot 存在时跳过。
- [ ] Step 6: 验证：`curl -s localhost:8080/ | grep hero-copy`；禁 JS 的 playwright context 截图（`javaScriptEnabled: false`）断言 hero 文案可见（新增 e2e 用例 `home-ssr.spec.js`）；全绿；commit `feat(facade): 首页首屏 Go 直出与引导数据注入`。

### Task 3: SEO 分享面补全

**Files:**
- Modify: `server/handlers/seo.go`（pageMetaFor 的 case 与 tagsHTML；sitemap；robots）
- Modify: `web/src/composables/usePageMeta.js`（如缺 projects 标题则在客户端补同文案）
- Test: `server/handlers/api_test.go`

**Interfaces:**
- Consumes: T2 的 homeData（项目列表可用于 /projects 的 description 采样，可不依赖）。
- Produces: `pageMetaFor` 新增 `/projects`（标题"项目"、desc 取前 3 项 title 拼接）、`/timeline`、`/series`、`/series/:id`（取系列标题）；og:image 统一走既有 cover.png 路由（`kind=site&seed=<path>`），文章/文档/项目页优先用文档封面 seed（`seed=doc-<id>`）。
- Produces: sitemap 增 `<url>` 系列列表与每个系列；robots 从 Disallow `/ask` 移除（或保留 Disallow 但 About 不再链接 /ask——二选一，定案：**保留 robots 屏蔽 /ask**，A4 重写时 About 改链 `/articles` 与 `/search`）。
- 说明（B3 定格）：OG 图文字渲染需字体栅格化依赖，本轮不做；og:image 采用文档封面图并在 `og:image:alt` 放标题文字。记账本 deferred。

- [ ] Step 1: api_test 失败用例：`/projects`、`/timeline`、`/series` 的 HTML `og:title` 含对应中文标题；sitemap.xml 含 `/series/`；`og:image:alt` 存在。
- [ ] Step 2: 确认失败。
- [ ] Step 3: 实现 pageMetaFor 扩充 + sitemap/robots 调整；`tagsHTML` 补 `og:image:alt`、`twitter:card=summary_large_image`（若缺）。
- [ ] Step 4: 全绿；curl 三个路径核对 head；commit `fix(seo): 项目/时间线/系列页分享元信息与 sitemap 补全`。

### Task 4: 主人身份模型（社交链接与个人资料）

**Files:**
- Modify: `server/models/models.go`（SiteSetting 加 5 列；UserSetting 加 4 列）
- Modify: `server/handlers/settings.go`（siteInfo 输出；AdminSettings 读写校验）
- Modify: `server/handlers/user_settings.go`（MeSettingsUpdate / MeUpdate 接受新字段）
- Modify: `web/src/views/admin/SettingsPanel.vue`、`web/src/views/me/ProfilePanel.vue`
- Test: `server/handlers/api_test.go`

**Interfaces:**
- Produces: `SiteSetting` 新增：`OwnerBio string size:500`、`OwnerGithub string size:200`、`OwnerEmail string size:128`、`OwnerTwitter string size:200`、`OwnerSince int`（开始写作年份，0=自动）。全部 `json` camelCase。
- Produces: `UserSetting` 新增：`Title string size:64`（一句话身份，如"独立开发者 · Go / Vue"）、`Company string size:64`、`Location string size:64`、`GithubURL string size:200`。
- Produces: `siteInfo()` 输出 `owner:{bio,github,email,twitter,since}`；`/users/:username` 的 payload 增 `identity:{title,company,location,githubURL}`（仅公开项）。
- 校验：URL 字段必须 `http(s)://` 前缀否则清空并存空；email 走 `validEmail`；bio ≤500、title ≤64 按 runeLen。

- [ ] Step 1: api_test 失败用例：`TestOwnerIdentityRoundtrip`（admin 保存 → siteInfo 回读）；`TestOwnerIdentityValidation`（`javascript:alert(1)` github 被清空、超长 bio 拒绝 400、非法 email 拒绝）。
- [ ] Step 2: 确认失败；Step 3: 模型 + handler + 前端表单（Admin 站点设置增"关于我"分组；Me 资料面板增身份四字段）。
- [ ] Step 4: 全绿 + 前端 build；commit `feat(identity): 站主与用户的身份字段（社交链接/一句话身份）`。

### Task 5: 首页分层叙事重构

**Files:**
- Modify: `web/src/views/Home.vue`（重排模块）；`server/handlers/home_shell.go`（T2 壳同步新模块）
- Modify: `server/handlers/site.go`（homeData：curated 与身份注入）
- Modify: `web/src/styles/pages/home.css`
- Test: api_test（curated 逻辑）、e2e `home-ssr.spec.js`（禁 JS 首屏含身份行）

**Interfaces:**
- Consumes: T4 的 siteInfo.owner、T2 的 homeData。
- Produces: `curated []doc` 规则：取 `pinned DESC, view_count DESC` 前 3 篇且排除 featured；"推荐理由"用文章 abstract 前 60 字（无 abstract 则用标签拼接），不新增字段。
- 页面骨架（与 T2 壳一致）：`hero(身份行+定位 h1+CTA+可信度 stats)` → `curated 3 篇` → `projects top4`（T8 前渲染占位不显示）→ `recent 6` → `docs` → `tags` → `people 下线` → `footer CTA(关于/联系/RSS)`。
- stats 改口径：`articles/docs/views` 保留；`users` 删除展示；新增 `since`（T4 OwnerSince 或最早文章年）与 `lastUpdated`（"最近更新 X 天前"用 timeAgo）。
- 手机首屏：≤900 时把 `hero-feature`（置顶/代表作卡）提到 hero-copy 的 h1 之后、stats 之前（CSS order 调整，不改 DOM 顺序以免 SSR 壳分叉——用 flex order）。

- [ ] Step 1: api_test 失败用例：`TestHomeCurated`（pinned 文章进 curated 且不与 featured 重复；不足 3 篇时如实返回）。
- [ ] Step 2: site.go homeData 增加 curated；home_shell.go 同步（壳只渲染 hero 段，curated 属 JS 后渲染，保持壳最小）。
- [ ] Step 3: Home.vue 按骨架重排：身份行（`site.owner.bio` + github/email 链接，未配置时隐藏该行）、h1 改定位句（模板：`{{ site.owner.bio }}` 为空时回退现文案）、hero-actions 增第三个次要入口"项目"；删除"最近加入"模块；收尾改 CTA 区（关于/联系 mailto/订阅 RSS 三个链接）。
- [ ] Step 4: 手绘纸墨红线：新模块沿用既有类名体系（section/section-head/eyebrow/doc-grid），不引入新色值。
- [ ] Step 5: e2e 补：首页禁 JS 含身份行文本、含"最近更新"；全绿；commit `feat(home): 分层叙事首页——身份层/精选层/可信度层/CTA 收尾`。
- [ ] Step 6: 阅读时长（B5）：`homeData` 在 `blankContent` 之前用 `runeLen(Content)` 计算 `readingMinutes = max(1, round(clamp(content-到-字数)/400))`，写入 featured/recent/curated 的 `readingMinutes` 字段（模型 `json:"-"` 之外的独立字段——用返回结构体临时字段，不改 DB 列）；首页置顶卡与精选卡 meta 行显示「X 分钟」。列表页 DocCard 不动（无正文可用）。

### Task 6: 导航与命名收敛

**Files:**
- Modify: `web/src/App.vue`（主导航、移动菜单）
- Modify: `web/src/views/Docs.vue`、`web/src/views/SeriesList.vue`（标题文案）
- Modify: `web/src/router/index.js`（重定向别名 `/kb` → `/docs` 可选，定案：不做别名）
- Test: e2e `tabs.spec.js` 增移动菜单断言

- [ ] Step 1: 主导航定案：`文章 / 知识库 / 项目 / 时间线 / 关于`（"合集"并入知识库页内入口；"文档"全部改称"知识库"）。App.vue 导航数组与移动菜单同源。
- [ ] Step 2: 移动菜单补搜索项（触发 `ui.searchOpen`）与 `is-active` 高亮（`route.path.startsWith(item.to)`）。
- [ ] Step 3: Docs.vue hero 标题"知识库"、SeriesList 标题"合集"，删除"系列 · 合集"双写。
- [ ] Step 4: e2e 断言：移动视口打开菜单含"搜索"、当前页高亮；全绿；commit `refactor(nav): 主导航五项与知识库命名统一`。
- [ ] Step 5: `web/src/views/NotFound.vue` 增搜索框（回车跳 `/search?q=…`）与"项目 / 关于"两个次要链接；e2e 断言 404 页含搜索输入。并入同一提交或单独 `feat(404): 未找到页补搜索入口`。

### Task 7: About 页重写为个人页

**Files:**
- Modify: `web/src/views/About.vue`（整页重排）；`server/handlers/site_help.go`（SiteFeatures 过滤 staff 条目 + 默认仅返回公开条目）
- Modify: `web/src/styles/pages/ask.css`（about 段样式）
- Test: api_test（SiteFeatures 过滤）、e2e（关于页无后台条目文案）

**Interfaces:**
- Consumes: T4 identity/owner、T2 stats、既有 `/api/site/features`。
- Produces: `SiteFeatures` 响应只含 `audience:"public"` 条目（site_help.json 加该字段；缺省视为 public；admin 相关条目在数据里标 `admin` 并在 handler 过滤）。

- [ ] Step 1: 页面骨架：① 首屏"人"：头像 + 姓名 + 一句话身份（UserSetting.title 或 owner.bio）+ 状态行（在做的事）；右侧"可以找我聊：Go 后端 / 独立产品 / 自托管"。② 三块并排：擅长领域（≤5 条，各带站内证据链接）、时间线（站点开始年份 + 3-5 个节点，数据来自 owner.since 与精选文章年份，人工文案）。③ 联系方式（mailto/ GitHub / 站内私信，未配置项隐藏）。④ "这个站点怎么搭的"折叠区（SiteFeatures 消费者，默认收起，文案面向开发者）。⑤ 页尾 CTA。
- [ ] Step 2: 移除现 hero 的"体系理解知微的功能"定位描述与统计条置顶。
- [ ] Step 3: site_help.go 过滤 admin 条目；补测试。
- [ ] Step 4: e2e：关于页不含"管理后台""存储设置"文案；全绿；commit `feat(about): 关于页改为个人介绍页`。

### Task 8: 项目墙增密

**Files:**
- Modify: `server/models/models.go`（Project 加 4 列）、`server/handlers/projects.go`（读写校验）、`server/handlers/site.go`（首页 top4）
- Modify: `web/src/views/Projects.vue`、`web/src/views/admin/ProjectsPanel.vue`、`web/src/styles/pages/site-misc.css`
- Test: api_test（新字段 roundtrip + 校验）

**Interfaces:**
- Produces: `Project` 新增：`Role string size:64`、`Period string size:32`（如 "2025 – 至今"）、`Outcome string size:200`（一句成果）、`Featured bool`、`Status string size:16`（`active|archived`，默认 active）。
- Produces: `/api/projects` 返回含新字段；首页 homeData.projects 取 `Featured DESC, Sort ASC` 前 4。
- 卡片结构：标题 → Outcome 一行 → 标签 → 角色·周期（meta 行）→ 站点/仓库双链（无链显示"整理中"且排末位）。分组：`代表作（Featured）/ 在做（active）/ 归档（archived）` 三个小节，空组不渲染。
- 无项目详情页（不做子路由，卡片内展开长说明 `<details>`）。

- [ ] Step 1: api_test：新字段保存回读；`javascript:` URL 被清空；Status 非法值回落 active。
- [ ] Step 2: 模型/接口/Admin 表单三字段 + Featured/Status 开关。
- [ ] Step 3: Projects.vue 分组渲染 + 卡片重构；首页 projects 模块（T5 骨架预留）接通。
- [ ] Step 4: 空态改写为访客友好文案（"项目整理中"），不再显示后台操作提示。
- [ ] Step 5: 全绿；commit `feat(projects): 项目条目增密与分组展示`。

---

## F2 视觉工艺

### Task 9: 封面重做与 canvas 治理

**Files:**
- Modify: `web/src/utils/sketch.js`（封面绘制）、`web/src/components/CoverImage.vue`、`web/src/components/UserAvatar.vue`
- Test: `web/src/utils/__tests__/sketch.test.js`（折行/尺寸纯函数）、e2e 目检占位

**Interfaces:**
- Produces: `computeCoverSize(cssWidth: number, dpr: number): {w:number,h:number}`——`w = min(1200, round(cssWidth * min(dpr,2)))`，`h = round(w/2)`；导出以便测试。
- Produces: 封面文字三档改为画布比例制：`title = w*0.062`（Clamp 34..72）、`abstract = w*0.026`（≥22）、`tag = w*0.022`（≥19）；副文字最多 2 行 abstract、1 行 tags。
- Produces: 手绘化：卡框改用 rough.js 画（`rough.canvas(canvas)` + `rectangle` with roughness 1.2 / bowing 0.8，seed 由 doc.id 派生保证稳定），保留 1 条平直基线；grain 线宽随 w 缩放 `max(1, w/900)`。
- Produces: `UserAvatar.vue`/`CoverImage.vue` 合并首次绘制：`onMounted` 里先 `requestAnimationFrame(render)` 并跳过 ResizeObserver 的首次同尺寸回调（缓存上次 signed size）；新增 `IntersectionObserver`（rootMargin 200px）懒绘制首屏外封面。
- rough 引入：`import rough from 'roughjs` 已在 utils/sketch.js（静态 import），因 T14 CSS 拆包不涉及 JS；**不做动态 import**（首页标题/头像骨架依赖，动态化收益 15KB gz，成本高，记账本 deferred）。

- [ ] Step 1: sketch.test 失败用例：`computeCoverSize(352,3)` → `{w:704,h:352}`；`computeCoverSize(508,1)` → `{w:508,h:254}`；折行函数 `wrapCoverText` 在给定宽度下副文字 ≤2 行。
- [ ] Step 2: 实现 computeCoverSize/wrapCoverText 纯函数（导出）→ 测试绿。
- [ ] Step 3: 重写封面绘制（比例字号 + rough 卡框 + 缩放 grain）；在 352px 卡宽下目检摘要/标签可读（报告给三档实际画布字号 px 数）。
- [ ] Step 4: canvas 尺寸改按 DPR≤2 与 CSS 宽计算；懒绘制 + 首绘去重；验收：首页 canvas backing store 从 ~22MB 降到 ≤8MB（在报告给出 DevTools 内存估算）。
- [ ] Step 5: 全绿 + e2e；commit `feat(visual): 封面比例字号与手绘框，canvas 按 DPR 与懒绘制`。

### Task 10: 排版与间距令牌

**Files:**
- Modify: `web/src/styles/base.css`（:root 令牌）、六个页面文件中的 h1 clamp 与 section 间距
- Test: 目检 + `npm run build`（无自动化，报告列替换表）

**Interfaces:**
- Produces: 字号令牌（base.css :root）：`--fs-display: clamp(2.2rem, 1.6rem + 2.4vw, 3.4rem)`、`--fs-title: clamp(1.6rem, 1.3rem + 1.2vw, 2.2rem)`、`--fs-subtitle: 1.25rem`、`--fs-body: 1.0625rem`、`--fs-meta: 0.8125rem`；六个 h1 改 `font-size: var(--fs-display)`（或 hero 用 display、子页用 title，映射表写报告）。
- Produces: 间距令牌：`--space-1: 8px … --space-12: 96px`（8pt 网格）；section 上距统一 `--space-8/--space-10`（64/80px），hero 下距 `--space-10`；footer `--space-12`。替换现有 92/100/110/96/80。
- 行宽（C12）：正文 `max-width` 从 740-760 收窄为 `44rem`（约 38-40 字/行），中文行高 2.05 保留。

- [ ] Step 1: base.css 增令牌定义（light/dark 不需分主题）。
- [ ] Step 2: 逐页替换 h1 与 section 间距（报告列"原值→令牌"映射表）；不改色值、不改类名。
- [ ] Step 3: 目检 light/dark 六个页面无溢出、无层级跳变；全绿；commit `refactor(styles): 字号与 8pt 间距令牌统一`。

### Task 11: 线语法与手写体收敛

**Files:**
- Modify: `web/src/styles/base.css`（--hand 使用范围从标题白名单化）、`web/src/styles/components.css`、`pages/*.css` 中手写体与线宽散点
- Test: 目检 + grep 统计报告

**Interfaces:**
- Produces: `--hand` 使用白名单：`h1,h2,.eyebrow,.brand` 保留；`h3-h6`、`.badge`、`.tag`、`.doc-kind`、表单元数据、正文级（`about-note`, `hero-stats dd`, 12px 徽标）改 `--sans`/`--serif`。
- Produces: 线宽三档：`--line-width: 1px`（默认虚线）、`--line-width-strong: 1.3px`（卡片主框）、`--line-width-heavy: 1.5px`（hero 分隔）；现有 1/1.2/1.3/1.4/1.5 五档归一；实线分区（about-stats）改虚线或内嵌无框。
- Produces: sketch 半径只保留 `--radius/--radius-sm/--radius-lg` 三组；`components.css` nth-child 与 hero-feature 自定义不对称半径改为从三组轮换（奇数卡用 --radius、偶数卡 --radius-sm）。

- [ ] Step 1: 统计报告：`--hand` 使用点从 ~100 收敛到白名单数（给出前后 grep 计数）。
- [ ] Step 2: 线宽/半径替换；目检卡片边框在 2x 屏不发虚。
- [ ] Step 3: 装饰色归一（C9）：`pages/home.css` 的 success 渐变改 `--accent-soft` 或删除；`site-misc.css` 项目 fallback 的 tint-4 改 `--tint-1`；全站装饰色回落到单墨蓝 + 中性纸面。
- [ ] Step 4: 中文排印（C12）：`docs-side-head` 的 uppercase+0.16em 与 `project-cover-note` 的 0.12em 移除字距（中文不影响字形，保留会显松散）；About 页手写/衬线混用随 T7 重写一并消解。
- [ ] Step 5: 全绿；commit `refactor(styles): 手写体白名单化与铅笔线三档语法`。

### Task 12: 动效基调

**Files:**
- Modify: `web/src/styles/base.css`（新增 `--dur-*/--ease` 令牌）；页面 CSS 中 transition 散点
- Test: 目检（含 `prefers-reduced-motion` 已存在的尊重）

**Interfaces:**
- Produces: `--dur-fast: 160ms; --dur-base: 200ms; --dur-slow: 320ms; --ease-out: cubic-bezier(0.22,0.61,0.36,1); --ease-in-out: cubic-bezier(0.4,0,0.2,1)`；全站 transition 时长归三档、缓动归两值。
- Produces: 首页模块入场上移 12px 淡入（`.section` 加 `.reveal`，IntersectionObserver 一次性触发；尊重 `prefers-reduced-motion` 直接显示）；hover 封面 `scale(1.02)` 统一；doc-card hover-shadow 与 project-card 常驻阴影统一（二选一：都常驻 shadow-xs，hover 加深）。

- [ ] Step 1: base.css 增令牌 + `@media (prefers-reduced-motion: reduce)` 全局兜底（禁用 .reveal 位移动画）。
- [ ] Step 2: transition 替换（报告给出散点数量）。
- [ ] Step 3: Home 接入 reveal；目检入场不遮挡 SSR 首屏（SSR 壳不带动画类，JS 挂载后才加）。
- [ ] Step 4: hover 旋转角归一：`components.css` 的 -0.35° 与 `global.css` 的 -0.3° 统一为 -0.3°（同一 `--card-tilt: -0.3deg` 令牌）。
- [ ] Step 5: 全绿；commit `refactor(motion): 动效三档时长与统一缓动令牌`。

### Task 13: 系统字体栈跨平台修正

**Files:**
- Modify: `web/src/styles/base.css`（--hand/--serif/--sans 栈序）；`web/src/utils/sketch.js`（canvas 字体栈同源）
- Test: 报告给三平台回退链（macOS/Windows/Android），无自动化

**Interfaces:**
- Produces: `--hand: "Hannotate SC","HanziPen SC","Kaiti SC","KaiTi","STKaiti","Noto Serif CJK SC","Source Han Serif SC","Songti SC","SimSun",Georgia,serif`——把当前会落到 Songti 的路径改为优先 KaiTi/Hannotate，Windows 落 KaiTi 而非宋体；`--sans` 增 `"Noto Sans SC","Source Han Sans SC"` 前缀 Android 已有项。
- Produces: sketch.js 的 canvas `fontFamily` 常量与 CSS `--hand` 完全一致（抽为 `web/src/utils/fonts.js` 导出 `HAND_FONT_STACK` 字符串，CSS 无法引用 JS——保持两处同序并在报告标注"双写约定"）。

- [ ] Step 1: base.css 栈序调整；sketch.js 引 fonts.js。
- [ ] Step 2: 报告：三平台模拟字体链（CDP `getPlatformFonts` 或文档级推演），确认无 LOS。
- [ ] Step 3: 全绿 + 目检标题气质；commit `fix(fonts): 手写字体栈跨平台回退修正`。

---

## F3 工程收尾

### Task 14: CSS 按路由拆包

**Files:**
- Modify: `web/src/main.js`（移除全局 pages/index.css 引入）、`web/src/App.vue`（仅引 base+components）
- Modify: 各 view（Home/Articles/ArticleDetail/Docs/DocDetail/Ask/Write/Publish/Admin/Me/Profile/Messages/Search/Timeline/SeriesList/SeriesDetail/Projects/About/Login/Register/Forgot/NotFound）顶部 `import '../styles/pages/<name>.css'`
- Modify: `web/src/styles/pages/index.css`（删除或仅留共享 global.css）
- Test: `npm run build` 产物体积对比；e2e 全量

**Interfaces:**
- Produces: 共享样式（global.css：按钮/表单/通用 section/卡片基线）仍全局引入（App.vue）；页面专属样式随路由 chunk 加载。
- 顺序风险：同选择器跨文件覆盖（如 articles 覆写 global）——拆分后**页面文件不能依赖"排在全局之后"**；实施时对每页面文件检查其覆写对象是否在 global 中定义；有依赖的覆写改为更高特异性（`.page-articles .x`）或保留在 global。报告列出处理的覆写点。

- [ ] Step 1: 清点 pages/*.css 中被跨页使用的选择器（grep 类名出现在多个 view 的情况），先把跨页共享规则移入 global.css。
- [ ] Step 2: 各 view 引入自身 CSS；main.js 去掉聚合引入；build 对比首页 chunk：CSS 应 ≤ 60KB raw（目标 -55%）。
- [ ] Step 3: e2e 17 例 + 目检六个页面样式无丢失（尤其 admin 面板与 me 面板，它们拆分后 CSS 属独立 chunk）。
- [ ] Step 4: commit `perf(styles): CSS 按路由拆包，共享基线收敛到 global`。

### Task 15: 首页数据重复请求与 CLS

**Files:**
- Modify: `web/src/App.vue`（boot 存在时跳过 loadSite）、`web/src/views/Home.vue`（boot 时跳过 fetch，已含于 T2）
- Modify: `web/src/styles/base.css`（footer/hero 最小高度预留）、`web/src/components/CoverImage.vue`（骨架保留宽高比）
- Modify: `web/src/main.js` 或 index.html（如有：图片资源 width/height）
- Test: e2e（CLS 无法自动断言，报告用 DevTools 实测值）

- [ ] Step 1: 消除 `/api/site` 双请求（合并到 boot/site store 单例 in-flight）。
- [ ] Step 2: 首屏模块预留 min-height（hero-feature 骨架与真实卡同高；footer 前内容 `min-height` 防跳动）；About 截图补 `loading="lazy" decoding="async"` 与 `width/height`。
- [ ] Step 3: 报告：移动 4x 节流实测 CLS（目标 <0.1）、FCP/LCP 前后对比（T1 压缩生效前提下）。
- [ ] Step 4: 全绿；commit `fix(web): 首页重复请求与首屏 CLS 治理`。

---

## 最终验证

- [ ] `cd server && go vet ./... && go test ./... -count=1`
- [ ] `cd web && npx vitest run && npm run build && npx playwright test`（基线 17 例 + 新增 home-ssr 等）
- [ ] `curl -sI -H 'Accept-Encoding: gzip' localhost:8080/`（Content-Encoding: gzip、ETag）与 `/assets/*`（immutable）
- [ ] 禁 JS 打开首页：身份行、置顶卡、CTA 均可见（SSR 壳）
- [ ] 移动 4x 节流：FCP <1.5s、LCP <2.0s、CLS <0.1（本机 + 4x 节流近似）
- [ ] 双主题 × 六页目检：字号阶梯、线宽三档、hover、动效、封面可读
- [ ] `docker compose up -d --build` 冒烟（单二进制部署未变）



