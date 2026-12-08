# Folio 项目约定

给在本仓库工作的编码 agent 的硬性约定。与代码冲突时以本文件为准，改动前先读。

## 前端 UI

- **禁止原生 `<select>`**：所有下拉一律用 `web/src/components/SelectBox.vue`
  （自绘、支持键盘、深色主题、与站点手绘纸墨风格一致）。原生 select 在不同
  浏览器/系统下外观不一致，破坏 UI 统一。改旧页面时若遇到原生 select，顺手替换。
  - 用法：`:options="[{ value, label, description? }]"` + `v-model`，可传 `id`、`disabled`、`aria-label`。
- **复选框/单选框**沿用项目既有的自绘样式（见 `styles/components.css` 的 switch/tag 类），
  不直接裸露浏览器默认控件。
- 新增交互控件先查 `web/src/components/` 是否已有可复用组件，没有才新建；新建的
  控件要同时支持浅色/深色主题与键盘操作。
- 颜色、间距、字号一律用设计 token（`--ink`、`--space-*`、`--fs-*` 等），不写死色值。

## 内容与检索

- 新增一种“可被浏览的内容/资源”时，必须同时接入两处，否则会“存在但搜不到/问不到”：
  1. `server/handlers/search_global.go` 的分组搜索；
  2. 若适合做问答语料的，`models.AskKinds()` / `ai_retrieval.go`。
- 外链型资源（内容托管在站外）用 `ExternalWork`，不要塞进 `media_assets`。
- **作者页边批注**：在 Markdown 里，把 `^^[批注文字]` 作为**独立一段、紧跟**在被批注的
  段落/标题/列表/引用/表格之后即可。渲染时该块会带 `data-annotated` 标记，右侧批注栏
  （`components/ArticleAnnotations.vue`）量出位置画大括号 + 红字；≤1240px 屏自动隐藏批注列。
  语法解析在 `utils/markdown.js` 的 `renderMarkdown`（返回 `annotations`），改协议时同步改
  `utils/markdownAnnotation.test.js`。

## 后端

- GORM 更新用 map 时注意：MySQL 从左到右赋同一行里的列，`status=x, published_at=publish_at`
  这种“先改后读同一列”的写法在 SQLite 与 MySQL 行为不同，需先读后写。
- 数据库读取失败必须返回错误（500/502），不得伪装成“空列表/没有”。
