# 全站走查修复（Site Polish）实施计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development。Steps use checkbox（`- [ ]`）。

**Goal:** 修复 2026-12-05 全站走查的 31 条问题（P0 4 / P1 10 / P2 9 / P3 8）。

**Architecture:** 按"文件不重叠"合并为 12 任务、4 波串行：S1 SEO → S2 移动菜单与下拉开合 → S3 周报链路 → S4 媒体写入 → S5 跨页样式归位 → S6 列表分页 → S7 资源类创作入口 → S8 导航归属与面包屑 → S9 资源页体积与入口补全 → S10 可见性索引成本 → S11 令牌/空态/卡片术语归一 → S12 杂项。

**Tech Stack:** Go 1.26 + Gin + GORM（`/usr/local/go/bin`）、Vue 3 + Vite、现有令牌体系。

**Spec:** 2026-12-05 四路走查报告（资源库功能面 / 导航入口 / 视觉一致性 / 性能边界态），证据行号均来自该报告。

## Global Constraints

- 不新增依赖；中文文案；每个任务全绿：`cd server && go vet ./... && go test ./... -count=1` + `cd web && npx vitest run && npm run build && PATH=/usr/local/go/bin:$PATH npx playwright test`（基线 49）。
- 提交风格 `fix(scope): 中文`；不动 progress.md；不派 subagent；不新增色值/断点，遵循既有令牌（--fs-*/--space-*/--line-width*/--dur-*/--z-*、h1/h2/.eyebrow/.brand 手写体白名单）。
- 每任务先修复后补测试；视觉修复必须 light/dark 双主题验证。

---

### Task 1: SEO 十页补全（P0-1）

**Files:** `server/handlers/seo.go`（pageMetaFor switch ~:393、Sitemap ~:200）、`server/handlers/api_test.go`、`web/src/views/*`（对应视图的 usePageMeta 若缺）
**做法:** switch 增 case：`/media`（+ `/media/:type` 十三类共用一个 case 前缀匹配）、`/reading`、`/faq`、`/shouts`、`/questions`、`/collections`、`/knowledge-map`、`/links`、`/changelog`、`/reports`——各给中文 title/description（文案从视图页 hero 取）；og:image 用 `seed=site-<name>`；sitemap 追加以上静态 URL。**测试:** 十路径 `curl` 等价断言：`og:title` 非站名、`og:image:alt` 非空；sitemap 含全部十项。

### Task 2: 移动菜单可达 + 下拉开合跳位（P0-2 / P1-9 / P2 抖动 / P3-26）

**Files:** `web/src/styles/base.css`（.mobile-nav ~:1378、.resource-panel ~:1542）、`web/src/App.vue`（dropdown transition 名、dropdown 开合延时、About staff 链接过滤在 About.vue:435）
**做法:** ① `.mobile-nav` 加 `max-height: calc(100dvh - var(--header-h)); overflow-y: auto; overscroll-behavior: contain`（token 化）；菜单打开时 body 滚动锁（复用 useModal 的锁栈或 App 内加/删类）。② `.dropdown-*-from/to` 动画补齐 `translateX(-50%)`（或改面板定位为 left:0;right:0 包裹）。③ 开盘加 120ms 延时防横扫抖动。④ About.vue 的 staff 链接按 `staff` 条件渲染。**e2e:** 390×800 菜单可滚到"参与"组并点到；901px 下开面板 `scrollWidth === clientWidth`。

### Task 3: 周报确认链路（P0-3）

**Files:** `web/src/views/Weekly.vue`、`server/handlers/weekly.go`（link 生成 ~:79/:180 保持）、`web/src/data/siteMenu.js`（工具组加 `/weekly` 入口）、`web/e2e` 或 `api_test`
**做法:** Weekly.vue 读 `route.query.token`：有 token 时调 `POST /api/weekly/confirm` / `DELETE /api/weekly/unsubscribe`（读 weekly.go 实际方法）并显示结果态（成功/失效/已确认）；无 token 显示订阅表单（若已有）。siteMenu 工具组加「邮件周报」。**测试:** 后端已有则补前端 e2e（mock token 走真实链路），或 api_test 断言 confirm 幂等。

### Task 4: 媒体写入链路（P0-4 / P3-24）

**Files:** 新建 `web/src/views/admin/MediaPanel.vue`（Admin tab 注册 `web/src/views/Admin.vue`）、`web/src/views/Media.vue`（空态文案改访客友好）、`web/src/views/media/*`（若灯箱在子组件）
**做法:** MediaPanel 支持：上传（POST /api/media，multipart 或现有 images 上传模式——读 routes.go:114-115 的实际接口签名）、列表（分页/筛选 kind）、编辑 meta、删除；Admin tabs 增"媒体"。Media.vue 灯箱点击改调 `POST /api/media/:id/download` 再跳转（保持新窗口），下载计数可见。**e2e:** 管理员上传一条 → /media 列表出现 → 前台点开灯箱计数 +1（若 e2e 成本高，API 层测试 + 手工路径写报告）。

### Task 5: 跨页样式归位（P1-5/6 + P1-7 + P2-23）

**Files:** `web/src/styles/pages/static-pages.css`、`ugc.css`、`resources.css`、`media.css`、`collections.css` → `web/src/styles/components.css` / `base.css`；`markdown.css`（--code-bg terminal/paper）
**做法:** ① SiteTerminal/TranslateToggle/LiveDocAsk/ErrataNotice 样式迁入 components.css（从 static-pages/ugc 删除）；② `resources-loading`、`media-chip`、`filter-tags` 迁入 components.css（或 global），删页面副本；③ media.css:188 徽标改 `color: var(--ink)` 底 `var(--ink-faint)` 或 surface-2 反转组合（dark 下可读）；④ markdown.css 的 `--code-bg` 补齐 terminal/paper 主题值；⑤ static-pages.css 终端面板 12 处 hex → `--code-*` 同类令牌（无对应先在 base :root 补）。**验证:** 未访问过任何资源页时直接打开文章详情，终端/翻译/勘误样式完整（Playwright 断言计算样式非默认）。

### Task 6: 列表分页与上限（P1-10 / P1-14 / P2 知识地图截断）

**Files:** `server/handlers/resources.go`（ReportList :143 无 Limit、ReadingList :100-106 500 截断）、`web/src/views/ShoutWall.vue`、`AskBox.vue`、`Collections.vue`、`Faq.vue`、`Reading.vue`、`Reports.vue`、`KnowledgeMap.vue`
**做法:** ① ReportList 用 pageParams + 排序在 SQL（更新序）；ReadingList 分页下推到 SQL（category 过滤进 WHERE，total 用同条件 count）；② 六个列表页接 Pagination 组件（Me 面板同款），pageSize 统一 20；③ KnowledgeMap 文档拉取加说明"最新 N 篇"或改为分页加载（选说明文案 + limit 参数化 100）。**测试:** api_test 分页 total/page 行为；e2e 每页翻到第 2 页至少一例。

### Task 7: 资源类创作与访问边界（P1-11/12 + P2-15/16）

**Files:** `web/src/views/Write.vue` + `write/SettingsSidebar.vue`（kind 选择）、`web/src/views/admin/ContentsPanel.vue` + `server/handlers/docs.go`（AdminDocs kinds、ArticleDetail 守卫 ~:108）、`server/handlers/collections.go`（CollectionCreate 加限流+审核 pending）、`web/src/views/Collections.vue`（新建表单）
**做法:** ① Write 支持 kind=faq/reading/report（编辑器复用；SettingsSidebar 的 kind 三选一；保存后跳对应列表页）；② liveDoc 开关进发布设置（仅 doc 显示）；③ ArticleDetail 对非 article kind 重定向到其资源页（faq→/faq 等映射）；④ CollectionCreate：限流（userRateKey 10/日）+ 默认 `pending` 状态进统一审核队列，前台只列 approved；⑤ Collections 页加"新建策展"按钮（登录可见）。**测试:** api_test 策展 pending 不可见于公开列表；e2e 写一篇 FAQ 出现在 /faq。

### Task 8: 资源页导航归属与面包屑（P1-13 / P2/P3 返回）

**Files:** `web/src/App.vue`（activeNav 判定）、新建 `web/src/components/PageBreadcrumb.vue`、资源视图接入
**做法:** ① activeNav：资源页命中 `isNavActive` 扩展（/media /reading /faq /shouts /questions /collections /knowledge-map /links /changelog /reports → 「资源」按钮高亮）；② PageBreadcrumb（首页 / 分组名 / 当前页）接到十个资源页 hero 上方；③ ArticleDetail 正文末尾加"返回文章列表"（滚动后可见）。**e2e:** 打开 /media 断言资源按钮 aria-current/active 类。

### Task 9: 资源页首屏体积与入口补全（P2-17/18）

**Files:** `web/src/views/Faq.vue`、`Reading.vue`（MarkdownView → defineAsyncComponent）、`web/src/data/siteMenu.js`（工具组加 `/color-schemes` 配色方案）
**做法:** Faq/Reading 的 MarkdownView 改 `defineAsyncComponent(() => import('../components/MarkdownView.vue'))`（或仅在展开答案时渲染）；build 后 `/faq` 首屏 JS 应 < 60KB。**测试:** build 体积对比写报告；e2e /faq 打开仍渲染 markdown。

### Task 10: 可见性索引成本（P2-19）

**Files:** `server/handlers/doc_visibility.go`（:104-150 全量扫 documents）
**做法:** 低成本方案二选一（读现状定）：a) 查询只取 `id,parent_id,private,author_id`（已是）→ 加覆盖索引迁移（GORM index tag 或 db 迁移）；b) 缓存 TTL 2s→10s + invalidate 已有（写入即失效），并将 `visibilityGen` 设为写入路径唯一失效点（读代码确认）。**测试:** 现有可见性矩阵全绿；报告给索引/缓存前后查询次数（GORM 回调计数可复用 home_cache_test 模式）。

### Task 11: 令牌/空态/卡片术语归一（P2-20/21/22 / P3-31）

**Files:** `web/src/styles/pages/{ugc,resources,collections,static-pages,media}.css`、`Links.vue`、`Graph.vue`、`CodeHistory.vue`、`web/src/components/EmptyState.vue` 消费方、`KnowledgeMap.vue` + `static-pages.css`（touch-action/wheel）
**做法:** ① `var(--space-X, 旧值)` 24 处 fallback 改真值或删 fallback；② Links/Graph/CodeHistory 空态改用 EmptyState；③ 新页卡片 dashed → solid（与 doc-card 统一，抽 `.sketch-card` 或直接改 border-style），hover 位移统一 `translateY(-1px)`；④ KnowledgeMap：touch-action 保留但补 Pointer Events（pointerdown/move/up）拖拽 + 滚轮缩放（passive:false）+ 双指捏合可 P3 不做（注明）。**e2e:** 390 视口在地图页能拖动节点、页面可滚动。

### Task 12: 杂项收尾（P3-25/27/28/29/30）

**Files:** `web/src/views/admin/ModerationPanel.vue`（prompt→内联回复框）、`web/src/views/Search.vue` + CommandPalette（搜索语义标注：浮层"快速跳转"/页面"完整搜索"）、`web/src/views/ColorSchemes.vue`（主按钮 btn-primary）、`web/src/App.vue`（footer「参与」列去重：仅留不在下拉中的项或整列移除）、`web/src/views/ArticleDetail.vue`（底部返回，若 S8 已做则跳过）
**做法:** 各小修；footer 参与列与下拉参与组：定案**删除 footer 参与列**（下拉已承载，staff 与登录项均可达）。**验证:** e2e 全量 + 目检。

## 最终验证

- [ ] 全套门禁绿（Go / vitest / build / playwright ≥49）
- [ ] 十资源页 curl 有独立 title；390 移动菜单可滚；/faq 首屏 JS <60KB
- [ ] 未访问资源页时文章详情终端/翻译/勘误样式完整（light/dark）
- [ ] 管理员上传媒体 → 前台可见 → 下载计数 +1
