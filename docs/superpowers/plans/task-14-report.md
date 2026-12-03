# Task 14 报告：CSS 按路由拆包

分支 `feat/facade-2026-12`，两笔提交：

- `b03bfe8 refactor(styles): 共享基线收敛到 global`
- `c7cefb5 perf(styles): CSS 按路由拆包`

## 一、迁移概览

原 `styles/pages/index.css` 是一个聚合入口，按行区间把一份 `pages.css` 切成 12 个文件，
所有路由都吃同一份 165KB CSS。拆分做了三件事：

1. **共享基线收敛**（阶段一）：把在多个视图里出现的样式移入 `global.css`，共 +540 行
   （含新增的“基础版式”段与 App 壳段），各页面文件净 -547 行。
2. **层叠序修复**：`global.css` 里的响应式段与手绘覆盖段原本排在页面文件**之后**才生效。
   页面 CSS 改为懒加载后会晚于 global 装载，59 处基础声明会反超 `@media` 规则
   （移动端双列布局退回桌面值）。处理方式：
   - 91 处被 global 完全遮蔽的旧声明直接删除；
   - 59 处基础声明上移进 global，插在响应式段之前，保持“基础 → 响应式 → 覆盖”的原有顺序。
   - 校验：对拆分前后逐条比对「计算胜出值」（选择器 × 媒体查询 × 属性），**0 差异**。
3. **入口切换**：`main.js` 只留 `base.css` + `components.css`；`global.css` 与
   `markdown.css` 分别由 `App.vue`、`MarkdownView.vue` 引入；`pages/index.css` 删除
   （无其他引用）。

## 二、视图 → CSS 映射

| 视图 | 引入的页面 CSS |
| --- | --- |
| Home | home |
| Articles | articles, site-misc |
| ArticleDetail | articles, site-misc, docs |
| Docs | docs, site-misc |
| DocDetail | docs, site-misc |
| Search | docs, site-misc |
| About | ask |
| Profile | misc, ask, site-misc, admin |
| Login / Register / Forgot | misc, admin |
| Me | me, admin, ask, site-misc |
| Admin | admin, me, site-misc, ask |
| Messages | messages, admin, ask |
| Write | write, site-misc, admin, ask |
| Publish | publish |
| Timeline / Projects / SeriesList / SeriesDetail | site-misc |
| Ask | ask, site-misc |
| NotFound | （仅共享，无页面文件） |

全局壳：`App.vue` → `global.css`；`MarkdownView.vue` → `markdown.css`。

归属原则是“宁可多带共享，不漏”：映射由脚本按每个视图的组件闭包（含子组件与深层
import）解析所需类名得出，再回填到视图；校验脚本复查 22 个路由，全部覆盖、无遗漏。

搬动两处壳级样式：
- `.back-to-top` + 过渡类：定义在 site-misc，但按钮由 App 壳渲染，所有路由都会出现，
  已移入 `global.css`（否则登录/注册/404 的悬浮钮掉样式）。
- `.highlight-text mark`：共享组件 `DocCard` 使用，已移入 `global.css`，
  首页不必再为它引入整个 site-misc。

## 三、首页 CSS 体积

| | raw | gzip |
| --- | --- | --- |
| 拆分前（单入口 index.css） | 165,253 B | 27,187 B |
| 拆分后：入口 index.css | 73,281 B | 13,088 B |
| 拆分后：首页 home chunk | 5,328 B | 1,476 B |
| **首页首屏合计** | **78,609 B（-52.4%）** | **14,564 B（-46.4%）** |

入口 73KB 高于计划里 60KB 的目标：剩余体积是 `global.css`(29KB) 与
`base.css`(35KB)/`components.css`(31KB) 这三个真正的全局层，首页用不到的
admin/ask/site-misc 都已移出入口。要再降需要动 base 的令牌层，超出本任务范围。

各路由 chunk（raw）：site-misc 20.3KB、admin 16.7KB、ask 14.6KB、MarkdownView 11.0KB、
home 5.3KB、messages 4.8KB、publish 4.1KB、write 3.5KB、docs 3.1KB、misc 2.4KB、
articles 2.2KB、me 1.8KB。

## 四、验证

- `npx vitest run`：19 文件 / 128 用例全绿。
- `npm run build`：通过（两笔提交前各跑一次，提交后复跑）。
- `npx playwright test`：**34/34 通过**（提交后复跑，41.1s）。包含 admin/me/editor/publish
  四个面板渲染、字号阶梯、首页 SSR 与动效回访等会因 CSS 丢失而失败的用例。
- 拆分前后层叠等价性校验：0 差异（见上）。

## 五、遗留

- 入口 CSS 73KB 未达 60KB 目标，原因见第三节。
- 各视图存在少量“多带”的共享文件（如 ArticleDetail 带 docs、Me 带 ask/site-misc），
  是按“宁多勿漏”刻意保留的，可后续按实际使用收紧。
- 另删除了前任遗留的 4 个测量脚本：`apply1.mjs`、`cmp.mjs`、`cmp2.mjs`、`lib-css.mjs`。
