# About 强化 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development.
> Steps use checkbox (`- [ ]`) syntax。

**Goal:** 把 About 页从"四个通用区块"强化为有真实内容的个人页：长介绍、问答式自我介绍、/now、可编辑里程碑、本站性能卡。

**Architecture:** 全部存入现有 `SiteSetting`（JSON 序列化切片 + 文本列），`siteInfo()` 以 `about` 对象输出；空白字段不渲染。后台 SettingsPanel 新增"关于我（强化）"编辑区；默认草稿在 `EnsureSiteSetting` 首次为空时写入，后台可逐条改。性能卡用前端静态常量（实测值）+ 现有 `/api/site` 内容统计（混合模式）。

**Tech Stack:** Go 1.26 + GORM（serializer:json）、Vue 3、现有设计令牌。

**Spec:** 本对话 2026-12-04 决策：问答自动生成草稿；性能卡混合静态常量+真实内容数；沿用门面计划的 Global Constraints（无新依赖、中文文案、每任务全绿）。

---

### Task 1: 后端字段与草稿种子

**Files:**
- Modify: `server/models/models.go`（SiteSetting +5 列）
- Modify: `server/handlers/identity.go`（校验/清洗助手）
- Modify: `server/handlers/settings.go`（siteInfo 输出 about 对象；AdminSettings 读写）
- Modify: `server/handlers/seed/` 或 `server/db/db.go` 的 `EnsureSiteSetting`（首次空值写入草稿）
- Test: `server/handlers/api_test.go`

**Interfaces:**
- `SiteSetting` 新增：
  - `OwnerIntro string gorm:"type:text" json:"ownerIntro"`（≤3000 rune，按空行分段）
  - `OwnerStatus string gorm:"size:200" json:"ownerStatus"`（≤200 rune）
  - `AboutQA []AboutQAItem gorm:"type:text;serializer:json" json:"aboutQA"`：`{Question string; Answer string; Link string}`，≤8 条，q ≤80 rune、a ≤400、link 须站内路径 `/` 开头
  - `AboutMilestones []AboutMilestone gorm:"type:text;serializer:json" json:"aboutMilestones"`：`{At string; Title string; Note string}`，≤12 条，at ≤16、title ≤40、note ≤160
  - `AboutNow []string gorm:"type:text;serializer:json" json:"aboutNow"`：≤5 条，每条 ≤80；`NowUpdated string gorm:"size:16" json:"nowUpdated"`（`2026-12-04` 形式或空）
- `siteInfo()` 增 `"about": {intro, status, qa, milestones, now:{items, updated}}`（键名 camelCase）。
- 草稿（EnsureSiteSetting 时 `AboutQA` 为空才写入一次）：
  ```
  Q1 为什么是 Go，而不是 Node？
  A 一个人维护整站时，我优先选部署简单、并发模型清楚、能单二进制交付的技术。这个站从鉴权、内容、搜索到实时消息都在同一个 Go 进程里。
  Q2 为什么自托管，而不是用现成博客平台？
  A 我想完整拥有数据、渲染链路和性能预算，也想验证「一个人能不能把产品做到上线标准」。
  Q3 这个站最难的三个地方？
  A 私密文档的逐级授权、编辑体验的自动保存与竞态处理、以及首屏性能（直出、缓存与 CLS 一起治）。每一处都能在文章或项目里找到记录。
  Q4 你在找什么样的机会？
  A 让我独立负责一块完整产品，或能把工程标准带进团队的角色。可以直接邮件联系。
  Q5 平时怎么工作？
  A 小步提交、先写测试、把决定写下来。这个站的提交历史和变更记录本身就是工作方式。
  Q6 除了写代码还在做什么？
  A 写作、整理知识库、折腾自部署。文档树和知识库就是这些年的积累。
  ```
  Intro 草稿 3 段（第一人称，独立开发者视角，不编造具体公司/学历）；Status 草稿「一个人维护这个站：文章、知识库和工具放在一起。」；Milestones/Now 留空（由用户填，空不渲染）。

- Step 1: 失败测试：`TestAboutFieldsRoundtrip`（保存+回读 siteInfo.about 全字段）、`TestAboutValidation`（qa 第 9 条→400、answer 401 rune→400、link 非 `/` 开头→清空、milestones 超 12→400、intro 3001→400）、`TestAboutDraftSeedsOnce`（空库 EnsureSiteSetting 后 qa 6 条、intro 非空；再次 Ensure 不覆盖用户改动）。
- Step 2: 确认失败；实现模型/校验/输出/种子。
- Step 3: 全绿（含既有测试不回归，注意 siteInfo 结构变化在既有断言里的兼容）；commit `feat(about): 关于我强化字段与草稿种子`。

### Task 2: 后台编辑区

**Files:**
- Modify: `web/src/views/admin/SettingsPanel.vue`
- Test: e2e 不新增（后台表单），但报告需给表单截图描述

- Step 1: "关于我（强化）" 分组：长介绍 textarea（提示按空行分段）、状态行输入、问答列表编辑器（增删行：问题/回答/链接）、里程碑列表（年份/标题/说明）、/now 列表（最多 5 条 + 更新日期）。
- Step 2: 保存走既有 AdminSettingsUpdate（字段并入同一 PUT）；表单样式复用 `field/form-row/hint`，零新 CSS。
- Step 3: build + 手动语义核对（保存后 GET 回显一致）；commit `feat(about): 后台关于我编辑区`。

### Task 3: About 页渲染 + 性能卡

**Files:**
- Modify: `web/src/views/About.vue`、`web/src/styles/pages/ask.css`（about 段）
- Create: `web/src/data/siteMetrics.js`（静态实测常量）
- Test: `web/e2e/about.spec.js` 增断言；vitest 对 metrics 常量做结构断言

**Interfaces:**
- `siteMetrics.js`：`{ measuredAt: '2026-12', firstVisitKB: 106, cls: 0, vitest: 132, goPackages: 4, commits: 51, deploy: '单 Go 二进制 / Docker Compose' }`（数字来自门面任务报告，标注实测日期；后续改动后需人工更新）。
- 渲染规则：QA 非空→渲染问答区（答案 + 可选站内链接）；milestones 非空→渲染里程碑时间线（替代现有 computed 自动节点，保留"至今"）；now.items 非空→渲染 /now 卡（附 updated）；intro 非空→首屏 bio 下渲染多段正文（空行分 `<p>`）；status 非空→替换硬编码"在做的事"句；性能卡常驻（内容统计取 site store，工程指标取 metrics 常量）。

- Step 1: 失败 e2e：/about 出现问答区第一条问题文本、出现性能卡数字、now 区（需先 PUT 设置再访问——沿用现有 e2e 登录与设置 helper）。
- Step 2: 实现渲染 + ask.css 新块（≤640 单列）。
- Step 3: 全绿（vitest/build/playwright 36+新增）；commit `feat(about): 问答/now/里程碑/性能卡渲染`。

### 最终验证

- [ ] `go vet ./... && go test ./... -count=1`；`npx vitest run && npm run build && PATH=/usr/local/go/bin:$PATH npx playwright test`
- [ ] 禁 JS 打开 /about：首屏身份行仍在（SSR 不回退）
- [ ] 后台保存 → 前台立即生效（/about 本次不进 homeCache，无需缓存刷新）
