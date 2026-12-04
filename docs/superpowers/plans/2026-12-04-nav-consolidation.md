# 入口导航收编与性能面板 Repair 计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development。Steps use checkbox（`- [ ]`）语法。

**Goal:** 把堆在 footer 的 18 个资源入口收进头部「资源」下拉（桌面 hover/点击）与移动端分组子列表，footer 只留 6-8 个核心入口；修复性能面板不随 SPA 路由更新的问题。

**Architecture:** `web/src/data/siteMenu.js` 作为唯一入口清单（分组 + 每项 label/to + 是否 staff 专属），App.vue 导航与 footer 均消费它；下拉用现有 `useModal`/portaled 方案或轻量 hover+click 组合。useWebVitals 增加 route 订阅（切页清空并重新采集）。

**Tech Stack:** Vue 3、原生 CSS 令牌、现有 composables。

**Spec:** 本对话 2026-12-04 决策：头部下拉菜单；主栏五项 + 资源；footer 收编为核心。

---

### Task 1: 入口清单单一来源

**Files:**
- Create: `web/src/data/siteMenu.js`
- Test: `web/src/data/siteMenu.test.js`

**Interfaces:**
- `siteMenu = [{ group: '读', items: [{label, to, external?, staffOnly?}] }, ...]`；分组与草案一致：
  - 读：全部文章 `/articles`、知识库 `/docs`、书单影音 `/reading`、问答 `/faq`
  - 看：项目 `/projects`、时间线 `/timeline`、合集 `/series`、策展 `/collections`
  - 玩：留言墙 `/shouts`、提问箱 `/questions`、知识地图 `/knowledge-map`、报告 `/reports`
  - 工具：链接导航 `/links`、变更日志 `/changelog`、搜索 `/search`、RSS `/feed.xml`（external）
  - 参与（staffOnly 整组）：写文章 `/write`、发布助手 `/publish`、管理后台 `/admin`、媒体库 `/media`
- `coreFooter = ['/articles','/docs','/projects','/timeline','/about']`（footer 核心五链）+ `feed.xml`。
- 测试：结构断言（组数、每组非空、to 全部以 `/` 开头或 external 形 `feed.xml`、无重复 to）；**与 router 全局路由对照**（静态导入 web/src/router/index.js 的 routes，断言每个 to 可匹配，external 除外）——失败即说明有死链。

- [ ] Step 1: 测试先行（结构 + 路由可达性）。
- [ ] Step 2: 实现 siteMenu.js；路由可达性测试若失败，报告具体死链并在清单里剔除或标注（不猜路由）。
- [ ] Step 3: 提交 `feat(nav): 入口清单单一来源与死链校验`。

### Task 2: 头部「资源」下拉 + 移动端分组 + footer 收编

**Files:**
- Modify: `web/src/App.vue`（primaryNav 增资源项；桌面下拉；移动菜单分组；footer 用 coreFooter）
- Modify: `web/src/styles/base.css`（下拉面板与移动分组样式，令牌化）
- Test: `web/e2e/tabs.spec.js` 或新 `web/e2e/nav.spec.js`

**Interfaces:**
- 桌面：`<button class="nav-resource" aria-haspopup="true" :aria-expanded>`；hover 打开（`@mouseenter` / `@mouseleave`，200ms 关闭延迟）且点击也能开（键盘/触屏）；面板内分组标题 + 链接网格；Esc 关闭；点击外部关闭；`route` 变化自动关闭。**不做 full modal**，用绝对定位 `--z-drawer` 面板 + `useModal` 的焦点/滚动锁不放（轻量）。
- 移动：菜单里 "资源" 渲染为分组子标题 + 链接列表（staffOnly 组按 `staff` 条件）。
- footer：第一列只渲染 coreFooter（label 从 siteMenu 取名），保留"参与"列（staff 项）+ "RSS"；删除 18 链倾倒。
- e2e：桌面 hover/点击打开资源面板出现"书单影音"；Esc 关闭；移动 390 菜单含分组标题"读"与"知识地图"；footer 主列链接数 ≤ 6（断言 `.footer-col` 内 a 数量）。

- [ ] Step 1: e2e 先行（会红）。
- [ ] Step 2: 实现下拉/移动分组/footer 收编；CSS 用既有令牌与 `--z-drawer`。
- [ ] Step 3: 全绿（vitest/build/playwright）；提交 `feat(nav): 头部资源下拉与 footer 收编`。

### Task 3: 性能面板随路由更新

**Files:**
- Modify: `web/src/composables/useWebVitals.js`、`web/src/components/PerfHud.vue`（文案区分）
- Test: `web/e2e/perf.spec.js`（或并入 nav.spec）

**Interfaces:**
- `useWebVitals` 增加 `watch(route.fullPath)`：切页后 `resources` 重置并从当前 `performance.getEntriesByType('resource')` 重新过滤（按 `startTime >= routeChangedAt` 统计"本次路由新增请求数"，另保留会话总数）；LCP/CLS 标注"本次加载"不变（它们本就是 load 级指标，跨路由无法重置——README 注释说明）。
- PerfHud 显示两行：本次路由请求数 / 会话累计；LCP/CLS 后缀"（本次加载）"。
- e2e：打开 HUD → 记下请求数 → 点进一篇文章 → HUD 数值变化（poll 断言）。

- [ ] Step 1: e2e 先行。
- [ ] Step 2: 实现；确保 observer 只注册一次（onMounted），route watch 只做快照对比，不泄漏。
- [ ] Step 3: 全绿；提交 `fix(perf): 性能面板随路由更新`。

### 最终验证

- [ ] `npx vitest run && npm run build && PATH=/usr/local/go/bin:$PATH npx playwright test`
- [ ] 桌面/移动双端手测：下拉可开可关、footer 高度明显下降、性能面板切页有变化
