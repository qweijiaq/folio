<p align="center">
  <img src="docs/assets/banner.svg" alt="folio — Go + Vue 3 自托管个人知识站" width="100%">
</p>

<h1 align="center">知微 · Folio</h1>

<p align="center">
  <a href="https://github.com/qweijiaq/folio/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/qweijiaq/folio/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://go.dev/"><img alt="Go" src="https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&amp;logoColor=white"></a>
  <a href="https://vuejs.org/"><img alt="Vue" src="https://img.shields.io/badge/Vue-3-42b883?logo=vuedotjs&amp;logoColor=white"></a>
  <a href="https://www.docker.com/"><img alt="Docker" src="https://img.shields.io/badge/Docker-ready-2496ED?logo=docker&amp;logoColor=white"></a>
  <a href="LICENSE"><img alt="license" src="https://img.shields.io/badge/License-MIT-yellow.svg"></a>
</p>

<p align="center">
  <a href="README.md">English</a> · <strong>简体中文</strong> · <a href="DEPLOY.md">部署指南</a>
</p>

**Folio（知微）是一个 Go + Vue 3 全栈个人知识站。** 把博客文章、文档库、评论社区和自带 Key 的 AI 问答整合到一套系统里，支持 SQLite/MySQL、Docker、RSS/SEO，可作为个人博客或知识库的全栈样板。

**English:** Folio is a self-hosted personal knowledge site built with Go, Gin, GORM, Vue 3 and Vite. It combines a blog, a documentation tree, comments, RSS/SEO and bring-your-own-key AI Q&A in one deployable stack.

**适合谁看**：想找一个可运行的个人知识站全栈样板，或者想了解 Go + Vue 如何把内容、互动、AI 检索、对象存储和后台管理放进一套系统里。

**关键词**：Go、Vue 3、个人博客、知识库、自托管、AI 问答、SQLite、MySQL、Docker、个人知识管理。

[30 秒体验](#30-秒体验) · [功能一览](#功能一览) · [界面预览](#界面预览) · [部署指南](DEPLOY.md) · [技术栈](#技术栈) · [测试](#文档与质量) · [GitHub Actions](https://github.com/qweijiaq/folio/actions/workflows/ci.yml)

## 下载 Linux 发行包

从 [GitHub Releases](https://github.com/qweijiaq/folio/releases/latest) 下载 Linux amd64 压缩包和配套的 `.sha256` 文件，放到同一目录。将下方版本号改成下载的标签。包内已有 Go 可执行文件和前端静态资源。

```bash
version=v0.1.0
name=folio-$version-linux-amd64
sha256sum -c "$name.tar.gz.sha256"
tar -xzf "$name.tar.gz"
cd "$name"
FOLIO_NO_ENV=1 FOLIO_DEMO=1 FOLIO_DB_DRIVER=memory FOLIO_ADDR=127.0.0.1:8080 FOLIO_WEB=./web/dist ./folio
```

打开 <http://127.0.0.1:8080> 即可体验。演示数据存放在内存中，退出后清空。正式部署请保留 `FOLIO_WEB=./web/dist`，关闭演示模式，按 [部署指南](DEPLOY.md) 配置数据库、密钥和初始管理员。

维护者可在安装前端依赖后运行 `./scripts/package-linux.sh v0.1.0`，产物位于根目录的 `dist/`。推送形如 `v1.2.3` 的版本标签后，GitHub Actions 会构建发行包、校验文件并启动演示服务，检查通过后发布 Release。

## 30 秒体验

无需数据库，也无需 Docker：

```bash
git clone https://github.com/qweijiaq/folio.git
cd folio
./scripts/dev-mock.sh
```

打开 <http://localhost:5173>，使用演示账号 `weijia / folio1234` 登录。Mock 模式每次启动都会写入演示数据，停止后清空。

## 功能一览

- **博客 + 文档一套后台**：文章和文档共用用户、评论、收藏、搜索、通知和管理后台；
- **阅读体验**支持调整字号与行宽。标签随屏幕宽度自动折叠。
- **完整互动**：两级评论、评论点赞、内容点赞、收藏、私信、通知；
- **知识库能力**：文档目录树、私密继承与历史授权、双向链接/反向链接、版本差异、定时发布；
- **写作与发布**支持 Markdown 实时预览、中文标签补全、版本对比和日历定时发布。
- **自带 Key 的 AI 问答**：站内内容分块检索，支持站内资料引用、多轮追问、流式回答和引用来源；
- **默认就快**：Go 直出首页首屏、gzip 与长缓存、CSS 按路由拆包、返回列表恢复滚动位置；
- **SEO 与分发**：RSS 2.0、sitemap.xml、robots.txt、服务端注入的 OG 与 JSON-LD，覆盖每个栏目。

### Markdown 语法帮助

写作页选择「语法帮助」，按正文、结构、注释、代码与图表查看示例。插入位置是光标处或选区末尾，原有内容保留，可撤销。

| 写法 | 效果 |
|---|---|
| `==重点==`、`m^2^`、`H~2~O` | 高亮、上标、下标 |
| `- [ ] 待办`、`- [x] 完成` | 只读任务列表，编辑源码更改状态 |
| `> [!NOTE]`，下一行写 `> 说明文字` | 提示块，另支持 TIP、IMPORTANT、WARNING、CAUTION |
| `术语`，下一行写 `: 解释` | 定义列表 |
| `正文[^1]`，空行后写 `[^1]: 来源` | 脚注，可多次引用，悬停或点按预览，文末可跳回正文 |
| `^^[作者批注]` | 紧跟目标段落，作为独立一段，宽屏文章在页边显示，窄屏点按批注编号读全文 |

**章节链接与双链**　标题旁的 `#` 可复制本节链接。新链接以标题生成，增加其他标题不会改变链接。同名章节按出现次序区分，旧的 `#h-2` 等链接仍按原编号定位。重命名章节后需更新引用。

- `[[排版手册|参考手册]]` 显示别名，反链仍指向《排版手册》。
- `[[排版手册#纸张规格]]` 直达该章节，也可以写成 `[[排版手册#纸张规格|查阅规格]]`。
- 正文中的 `[1]` 保留为文字。问答中只有存在对应来源的编号可跳转。Markdown 引用式链接不受影响。

**代码示例**　文件名和高亮行可独立使用，按源码从 1 开始计数。复制时只复制代码。

~~~~markdown
```js title="print.js" {2,4-5}
const pages = 12
const sheets = pages / 2

console.log(pages)
console.log(sheets)
```
~~~~

折叠内容的标题为纯文本，正文可以使用 Markdown。改成 `<details open>` 可默认展开。

```markdown
<details>
<summary>查看推导过程</summary>

先代入条件，再**合并同类项**。

</details>
```

### 图表、公式与 HTML

文章与知识库共用编辑器预览。工具栏的「图表」「公式」可以插入示例，也可以直接输入以下 Markdown。

~~~~markdown
行内公式 $E=mc^2$，也可以写成 \(E=mc^2\)。

$$
\int_0^1 x^2\,dx=\frac{1}{3}
$$

```mermaid
flowchart LR
  accTitle: 从采集到出版
  A[采集] --> B[编辑] --> C[出版]
```

<figure>
  <figcaption>图一　出版流程</figcaption>
</figure>

用 <mark>标记</mark> 强调重点，也可以写 H<sub>2</sub>O。
~~~~

- 公式由 KaTeX 排版，也接受 `\[...\]` 以及 `math`、`latex`、`tex` 围栏。超出支持范围时显示源码。
- Mermaid 在浏览器本地按需绘制。点击图表或聚焦后按 Enter 放大。图表使用站点主题，不接收初始化指令和 YAML 配置。
- HTML 仅允许排版、链接、图片、表格等正文语义。脚本、事件、样式、表单、iframe 和自定义类名不会生效。旧 `html-book` 围栏同样过滤，普通 `html` 围栏仍显示代码。


## 界面预览

| 首页 | 文章列表 |
| --- | --- |
| ![首页](web/public/about/home.jpg) | ![文章列表](web/public/about/articles.jpg) |

| 文档库 | 阅读页 |
| --- | --- |
| ![文档库](web/public/about/docs.jpg) | ![阅读页](web/public/about/article.jpg) |

## 和其他方案有什么不同

| 方案 | 更适合 | Folio 的不同 |
| --- | --- | --- |
| Hugo / Hexo | 纯静态博客，追求构建速度和成熟主题 | Folio 是带数据库和登录的全栈应用，内置评论、私信、收藏、通知和后台管理 |
| WordPress | 需要成熟插件生态和传统 CMS 工作流 | Folio 用 Go + Vue 重写，文章与文档共享一张内容表，部署更轻，互动和 AI 检索内置 |
| Docusaurus | 文档站点，重视文档版本和静态发布 | Folio 同时承载博客与文档，文档有目录树和私密继承，也支持评论和 AI 问答 |
| 其他个人知识库 | 笔记/双链优先 | Folio 更偏“可公开的个人内容站”：博客、文档、互动和阅读体验放在同一个站点 |

它不是静态站点生成器，也不是笔记软件的替代品。它适合想要一个**自己维护、可部署、带互动和 AI 检索的公开知识站**的人。如果你只需要纯静态博客，Hugo/Hexo 可能更省事；如果你依赖 WordPress 插件生态，继续用 WordPress 也更合适。

## 核心设计

- **一张用户表、一张内容表**：所有内容都在 `documents` 表，用 `kind` 区分 `article`（文章）与 `doc`（文档）。文档用 `parent_id` 组成目录树，文章始终是平的。
- **列表与分享**以标题、摘要和作者信息组织文章列表，分享预览图由服务端生成。
- **主题与布局**通过 CSS 变量统一颜色和排版，提供浅色、深色、纸张三种主题。
- **三种数据模式**：SQLite（默认）、MySQL、进程内内存 Mock。Redis 可选，用于登出黑名单与浏览量去重。图片默认落本地磁盘，也可以切换到七牛云。
- **保留内容能力**：正文图片上传与图库、粘贴/拖拽插图、文章分类、知识库文档推荐、浏览历史、评论、点赞、收藏、私信、通知、双向链接都已恢复。
- **邮箱能力**：配置 SMTP 后支持邮箱验证码注册、验证码登录、绑定/更换邮箱和自助找回密码。
- **AI 问答**：登录用户可以使用自己的 API Key 向站内文章、文档和站点帮助提问，可选 Anthropic、DeepSeek、智谱 GLM、Kimi、通义千问；支持分块检索、站内资料引用、多轮追问和流式回答，回答会带回引用；可以从文章/文档页带着当前内容提问，可展开高级模型设置。本站不提供 Key；用户可选择将自己的 Key 加密保存，方便下次使用。
- **站点帮助**供 AI 检索站点功能、操作步骤和适用角色。
- **管理后台**默认打开内容管理。超级管理员在用户管理中配置注册、QQ 登录和验证码，在数据与日志中查询操作记录。
- **隐私与消息偏好**：可选择是否接收私信、评论通知和点赞通知。阅读授权变更仍会通知本人。收藏仅本人可见。
- **删繁就简**：去掉复杂的角色表、文档权限、文档密码与试看、审核流、Banner、Elasticsearch；只保留一个极简的三级角色字段。
- **保留基本互动**：评论（两级）、评论点赞、内容点赞、收藏、私信、站内通知、管理后台；每篇文章或文档都可以单独关闭评论。文字私信支持 WebSocket 实时推送。
- **个人站点权限**：只有超级管理员和管理员可以发布文章与文档；普通读者可以评论、点赞、收藏和私信。超级管理员可以在管理后台把读者设为管理员。

## 三种运行模式

| 模式 | 数据库 | Redis | 适用场景 | 启动 |
| --- | --- | --- | --- | --- |
| SQLite | 文件 | 可选 | 日常开发、单机部署 | `./dev.sh` |
| MySQL + Redis | Docker 容器 | Docker 容器 | 接近生产的完整环境 | `docker compose up -d --build` 或 `./scripts/dev-mysql.sh` |
| Mock | 进程内内存 | 不需要 | 无数据库、快速体验、演示 | `./scripts/dev-mock.sh` |

Mock 模式每次启动都会重新写入演示数据，退出即清空，适合在没有 Docker、没有数据库的机器上直接看效果。

## 技术栈

| 层 | 选型 |
| --- | --- |
| 后端 | Go 1.26 · Gin · GORM |
| 数据库 | SQLite（默认）/ MySQL 8.4 |
| 缓存 | Redis 7（可选） |
| 图片存储 | 本地磁盘（默认）/ 七牛云对象存储（可选） |
| 登录 | 用户名密码 / 邮箱验证码 / 可选 QQ 登录；可选图形验证码；JWT（30 天）+ 可选 Redis 黑名单 |
| 前端 | Vue 3 · Vite · Vue Router |
| 手绘视觉 | SVG 插画、水墨山景和 CSS 设计变量 |
| 内容渲染 | markdown-it + highlight.js、KaTeX、Mermaid、DOMPurify |
| 实时消息 | WebSocket（gorilla/websocket）+ 10 秒轮询兜底 |
| SEO / 订阅 | RSS 2.0、sitemap.xml、robots.txt、服务端注入的 OG/JSON-LD 分享信息 |
| 样式 | 原生 CSS，明暗主题，响应式 |

## 目录结构

```
folio/
├── server/
│   ├── main.go             # 启动、静态资源托管、SPA 回退
│   ├── config/             # 环境变量配置
│   ├── db/                 # SQLite / MySQL / 内存数据库
│   ├── cache/              # Redis：JWT 黑名单、浏览量去重
│   ├── mail/               # SMTP 发信与本地调试邮件
│   ├── models/             # 29 张表的模型
│   ├── art/                # 生成式封面与头像
│   ├── storage/            # 本地磁盘 / 七牛云存储抽象
│   ├── handlers/           # 路由、接口与集成测试
│   └── seed/               # 演示数据
├── web/
│   ├── src/views/          # 19 个页面
│   ├── src/components/     # 卡片、评论、目录树等组件
│   ├── src/styles/         # base / components / pages / markdown
│   └── src/utils/          # API 客户端、Markdown、树结构、格式化
├── scripts/
│   ├── dev-mock.sh         # 内存 Mock 模式
│   ├── dev-mysql.sh        # 本地开发 + Docker MySQL/Redis
│   ├── e2e-server.sh       # E2E 独立 SQLite 演示服务
│   ├── backup.sh           # MySQL + 上传目录备份
│   ├── deploy.sh           # 生产服务器一键拉取、重建和更新
│   ├── monitor.py          # 生产健康检查与邮件告警
│   ├── offsite-backup.sh   # 加密上传每日备份到阿里云 OSS
│   └── smoke.py            # 运行中实例的端到端冒烟测试
├── deploy/
│   ├── Caddyfile           # 可选 Caddy 自动 HTTPS
│   ├── folio-backup.service
│   ├── folio-backup.timer
│   ├── folio-monitor.service
│   ├── folio-monitor.timer
│   ├── folio-offsite-backup.service
│   └── folio-offsite-backup.timer
├── docker-compose.yml      # MySQL + Redis + 应用
├── docker-compose.edge.yml # 可选 Caddy HTTPS 组合
├── Dockerfile              # 前端构建 + Go 编译 + 运行镜像
├── dev.sh                  # 一键启动前后端
├── DEPLOY.md               # 从空服务器到 HTTPS 的完整部署与功能开启指南
├── TESTING.md              # 自测清单与故障排查
└── README.md
```

## 快速开始

### 1. 完全无依赖：Mock 模式

```bash
git clone https://github.com/qweijiaq/folio.git
cd folio
./scripts/dev-mock.sh
```

- 前端：<http://localhost:5173>
- 后端：<http://localhost:8080>
- 数据只存在进程内存里，重启即恢复初始演示数据。

### 2. Docker 全栈（MySQL + Redis + 应用）

```bash
cp .env.example .env
# 修改 .env：FOLIO_SECRET 至少 32 个字符；首次部署建议同时设置 FOLIO_ADMIN_USERNAME/PASSWORD
docker compose up -d --build
```

- 站点：<http://localhost:8080>（Go 直接托管构建好的前端）
- MySQL：`127.0.0.1:3306`，Redis：`127.0.0.1:6379`（默认只绑定本机，不暴露公网）
- 应用容器内的环境变量已经配置好 MySQL 与 Redis。
- 没有设置 `FOLIO_SECRET` 时 compose 会直接报错；不再使用弱默认密钥。

> 从零开始部署（DNS、安全组、Caddy、SMTP、七牛、OSS、监控、备份）请看 [DEPLOY.md](DEPLOY.md)。

只启动数据库，应用在本地跑：

```bash
docker compose up -d db redis
./scripts/dev-mysql.sh
```

### 3. SQLite 本地开发

```bash
./dev.sh
```

数据文件在 `server/data/folio.db`。脚本会自动读取项目根目录的 `.env`（如果存在）。

也可以分开启动：

```bash
cd server && FOLIO_SECRET="本地开发用的至少32位随机字符串请不要用于生产" FOLIO_DEMO=0 go run .
```

```bash
cd web && npm install && npm run dev
```

### 文档与质量

- [部署与功能开启指南](DEPLOY.md)
- [测试清单与故障排查](TESTING.md)
- `go test ./...`：后端集成测试（临时 SQLite，不依赖外部服务）
- `cd web && npm test`：Vitest 单元测试
- `cd web && npm run test:e2e`：Playwright 端到端测试（自动启动独立演示库）
- GitHub Actions：后端测试 + 前端单测/构建 + Playwright 三组任务

### 端口与地址

- 开发模式前端：<http://localhost:5173>
- 后端 / Docker 全栈：<http://localhost:8080>

> 三种本地启动方式默认都占用 `8080`，与 Docker 全栈冲突。切换模式前先执行 `docker compose stop app`，或者修改 `FOLIO_ADDR` 并同步调整 `web/vite.config.js` 中的代理地址。

### 演示账号

| 用户名 | 密码 | 角色 |
| --- | --- | --- |
| `weijia` | `folio1234` | 超级管理员 |
| `lin` | `folio1234` | 管理员 |
| `chen` | `folio1234` | 读者 |
| `yue` | `folio1234` | 读者 |
| `zhou` | `folio1234` | 读者 |

演示数据包含 5 位用户、10 篇已发布文章、知识库文档（含问答）、2 篇草稿、5 个文章分类，以及分布在文章与文档上的点赞、收藏、评论、私信、通知和浏览历史。只有当用户表为空时才会写入演示数据。第一位注册的用户会自动成为超级管理员。

> 上面的账号只用于 `FOLIO_DEMO=1` 的本地演示。正式站点请设置 `FOLIO_DEMO=0`，并通过 `FOLIO_ADMIN_USERNAME` / `FOLIO_ADMIN_PASSWORD` 或首次注册创建自己的管理员。

## 角色与权限

| 能力 | 超级管理员 | 管理员 | 读者 |
| --- | --- | --- | --- |
| 阅读、评论、点赞、收藏、私信 | ✓ | ✓ | ✓ |
| 使用自己的 API Key 进行 AI 问答 | ✓ | ✓ | ✓ |
| 生成外部工具 API 令牌 | ✓ | ✓ | — |
| 上传正文图片 | ✓ | ✓ | — |
| 发布、编辑、删除自己的内容 | ✓ | ✓ | — |
| 编辑、删除任何人的内容 | ✓ | — | — |
| 进入管理后台 | ✓ | ✓（只看自己的内容） | — |
| 删除用户、设置或取消管理员、创建用户、生成邀请码、修改站点设置、查看操作日志 | ✓ | — | — |

规则很简单：站点只有一个超级管理员，通常是第一位注册用户；超级管理员在 `/admin` 的「用户列表」里把读者设为管理员，或把管理员降回读者。管理员降级后不能继续发布，但已经发布的内容和互动会保留。

关闭注册后，超级管理员仍可在「用户管理」中执行以下操作。

- 在「注册设置」中打开「允许公开注册」恢复公开注册，或保持关闭；
- 点「邀请用户」生成一次性邀请链接，朋友通过 `/register?invite=...` 创建普通读者账号；
- 邀请码可设置 1 / 7 / 30 / 90 天有效期，使用后立即失效，未使用的可以撤销；
- 「用户列表」里仍然可以直接创建用户，并指定是读者还是管理员。

QQ 登录也由这里控制：没有配置 QQ 互联凭据时开关不可开启；配置后默认开启，可以随时关闭，关闭后登录页会隐藏 QQ 按钮。

管理后台入口在登录后的顶栏齿轮图标、用户下拉菜单「管理后台」，以及「个人空间」侧栏。

### 文档私密

文档可以在编辑器里勾选「私密文档」：

- 私密文档允许作者、超级管理员及原有授权范围内的读者访问；其他读者在文章/文档列表、目录树、搜索、收藏、sitemap 和 AI 检索中都看不到；
- 父级文档设为私密后，整棵子树都会按私密处理，即使子文档自己没有勾选私密；
- 子文档设为私密不会影响父文档，父文档可以继续保持公开；
- 私密文档不写入公开阅读统计，也不出现在公开标签和首页统计中；
- 私密状态会随历史版本保存和恢复。
- 不再接收新的阅读申请。作者仍可处理已提交的待办，拒绝、撤回或撤销后的记录不能重新批准；
- 申请人可以在「个人空间 → 我的阅读 → 阅读授权」查看进度并撤回待处理申请；
- 作者可以在「内容管理 → 阅读授权」撤销已通过的访问，权限会立即失效。

## 自测

完整的自测步骤、检查清单和故障排查见 [TESTING.md](TESTING.md)。最短路径：

```bash
cd server && go test ./...
```

```bash
python3 scripts/smoke.py
```

- `go test ./...` 使用临时 SQLite，无需任何外部服务，覆盖注册登录、内容 CRUD、点赞收藏、两级评论、私信、通知、搜索、权限、会话管理、限流、级联删除和健康检查。
- 前端单元测试使用 Vitest：`cd web && npm test`，覆盖日期/数字格式化、文档树、Markdown 渲染、代码块、版本差异、导入 frontmatter 与段落锚点；`npm run build` 仍会做完整生产构建。
- 端到端测试使用 Playwright：首次先执行 `cd web && npx playwright install chromium`，之后 `npm run test:e2e`。自动构建前端、在 `127.0.0.1:8091` 用全新的 SQLite 演示库启动服务，覆盖登录退出、写作发布、私密访问限制、AI 必填自带 Key、登录设备、主导航、旧链接跳转与问答按需渲染等。
- GitHub Actions 工作流 `.github/workflows/ci.yml` 会并行运行后端测试、Vitest + 构建和 Playwright；E2E 失败时上传报告。
- `scripts/smoke.py` 对运行中的实例做端到端检查，会临时创建一个用户和一篇内容，测试结束后自动删除。Redis 在线时还会额外验证**登出黑名单**和**浏览量去重**。

## 域名与 HTTPS

站点域名已配置为 `https://folio.weijia.asia`，`FOLIO_SITE_URL` 会用于 RSS、sitemap、分享卡片和邮件里的绝对链接。

仓库提供了一套可选的 Caddy 自动 HTTPS 配置：

1. 在 DNS 服务商（当前域名的 NS 是阿里云 `dns15/dns16.hichina.com`）添加 `folio` 的 A 记录，指向部署服务器的公网 IPv4；如果服务器有稳定 IPv6，也可以再加 AAAA。
2. 路由器或云安全组放行 80 和 443 端口。
3. 启动带 Caddy 的组合：

```bash
docker compose -f docker-compose.yml -f docker-compose.edge.yml up -d
```

Caddy 会自动申请和续期证书，并把请求反代到 `app:8080`；配置在 [deploy/Caddyfile](deploy/Caddyfile)，域名和证书邮箱分别由 `FOLIO_DOMAIN`、`ACME_EMAIL` 控制。DNS 尚未生效时不要启动 Caddy，否则证书申请会失败并触发重试。

如果 80/443 无法从公网访问，可以使用 Cloudflare Tunnel 或其他隧道在外部终止 TLS，此时不需要启动 Caddy 服务。

## 生产构建

```bash
cd web && npm install && npm run build
cd ../server && go build -o folio .
FOLIO_SECRET="$(openssl rand -hex 32)" FOLIO_DEMO=0 \
FOLIO_ADMIN_USERNAME=admin FOLIO_ADMIN_PASSWORD='换成一个强密码' ./folio
```

Go 服务会自动托管 `../web/dist`，访问 <http://localhost:8080> 即可。前端路由已做 SPA 回退。

> 如果空库启动时没有设置 `FOLIO_ADMIN_USERNAME` / `FOLIO_ADMIN_PASSWORD`，**第一位注册用户会成为超级管理员**。请先通过本机地址完成注册并关闭公开注册，再把站点暴露到公网。

### Git 部署（服务器）

```bash
git clone https://github.com/qweijiaq/folio.git /opt/folio
cd /opt/folio
cp .env.example .env
# 修改 .env：FOLIO_SECRET、域名、SMTP、MySQL 密码等
./scripts/deploy.sh
```

后续更新只需要：

```bash
cd /opt/folio
./scripts/deploy.sh
```

脚本会执行 `git pull --ff-only`、重建应用镜像，并用 `docker-compose.edge.yml` 更新全部容器。`.env`、`backups/` 等运行时文件已被 `.gitignore` 排除，不会被覆盖。

## 环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `FOLIO_ADDR` | `:8080` | 监听地址 |
| `FOLIO_SECRET` | 开发用默认值 | JWT 签名密钥，同时用于加密后台七牛密钥和用户选择保存的 AI Key；**非演示模式必须设置 32 个字符以上的随机串，否则服务拒绝启动**；修改后需重新填写这些密钥 |
| `FOLIO_DB_DRIVER` | `sqlite` | `sqlite` / `mysql` / `memory` |
| `FOLIO_DB` | `./data/folio.db` | SQLite 文件路径 |
| `FOLIO_MYSQL_DSN` | 空 | MySQL DSN，例如 `folio:folio_pass@tcp(127.0.0.1:3306)/folio?charset=utf8mb4&parseTime=True&loc=Local` |
| `FOLIO_MEMORY` | `0` | 设为 `1` 等价于 `FOLIO_DB_DRIVER=memory` |
| `FOLIO_REDIS_ADDR` | 空 | Redis 地址，留空则关闭 Redis 功能 |
| `FOLIO_REDIS_PASSWORD` | 空 | Redis 密码 |
| `FOLIO_REDIS_DB` | `0` | Redis 库编号 |
| `FOLIO_STORAGE` | `local` | 图片存储默认值：`local` 或 `qiniu`；后台保存过存储设置后以网页配置为准 |
| `FOLIO_UPLOAD_DIR` | `./data/uploads` | 本地模式的正文图片保存目录 |
| `FOLIO_QINIU_ACCESS_KEY` | 空 | 七牛 AccessKey 的初始值；后台保存后以网页配置为准 |
| `FOLIO_QINIU_SECRET_KEY` | 空 | 七牛 SecretKey 的初始值；后台保存后以网页配置为准 |
| `FOLIO_QINIU_BUCKET` | 空 | 七牛空间名 |
| `FOLIO_QINIU_DOMAIN` | 空 | 七牛绑定域名，例如 `https://image.example.com` |
| `FOLIO_QINIU_REGION` | 空 | 空间区域；留空自动查询 |
| `FOLIO_QINIU_PREFIX` | `folio` | 对象键前缀 |
| `FOLIO_UPLOAD_MAX_MB` | `10` | 单张图片大小上限（MB） |
| `FOLIO_ATTACHMENT_MAX_MB` | `50` | 单个附件上限（MB），未设置时兼容更高的图片上传上限 |
| `FOLIO_AI_API_KEY` | 空 | 旧版 AI 摘要 Key；现在优先在后台「AI 摘要」配置，只有数据库没有配置时才作为兼容回退 |
| `FOLIO_AI_MODEL` | `claude-opus-5-5` | 旧版 AI 摘要模型回退值 |
| `FOLIO_AI_BASE_URL` | 空 | 可选，Anthropic 兼容网关地址（旧版 AI 摘要与 Anthropic 问答共用） |
| `FOLIO_DEEPSEEK_BASE_URL` | 空 | 可选，DeepSeek 兼容网关地址；留空使用官方地址 |
| `FOLIO_GLM_BASE_URL` | 空 | 可选，智谱 GLM 兼容网关地址；留空使用官方地址 |
| `FOLIO_KIMI_BASE_URL` | 空 | 可选，Kimi 兼容网关地址；留空使用官方地址 |
| `FOLIO_QWEN_BASE_URL` | 空 | 可选，通义千问兼容网关地址；留空使用官方地址 |
| `FOLIO_OPENAI_BASE_URL` | 空 | 可选，OpenAI 兼容网关地址；留空使用官方地址 |
| `FOLIO_OPENROUTER_BASE_URL` | 空 | 可选，OpenRouter 网关地址；留空使用官方地址 |
| `FOLIO_OPENCODE_BASE_URL` | 空 | 可选，OpenCode Zen 网关地址；留空使用官方地址 |
| `FOLIO_OPENCODE_GO_BASE_URL` | 空 | 可选，OpenCode Go 网关地址；留空使用官方地址 |
| `FOLIO_OPENDESIGN_BASE_URL` | 空 | 可选，OpenDesign 网关地址；留空使用官方地址 |
| `FOLIO_OLLAMA_BASE_URL` | 空 | 可选，本地 Ollama 地址；留空使用 `http://localhost:11434/v1` |
| `FOLIO_LMSTUDIO_BASE_URL` | 空 | 可选，本地 LM Studio 地址；留空使用 `http://localhost:1234/v1` |
| `FOLIO_SMTP_HOST` | 空 | SMTP 服务器；留空则关闭邮箱验证码 |
| `FOLIO_SMTP_PORT` | `587` | SMTP 端口，`465` 时自动使用隐式 TLS |
| `FOLIO_SMTP_USER` | 空 | SMTP 用户名，通常就是邮箱地址 |
| `FOLIO_SMTP_PASSWORD` | 空 | SMTP 密码或授权码 |
| `FOLIO_SMTP_FROM` | 空 | 发件邮箱；默认与用户名相同 |
| `FOLIO_SMTP_FROM_NAME` | 站点名 | 发件人显示名 |
| `FOLIO_SMTP_TLS` | `465` 端口为 `1` | 是否使用隐式 TLS（465）；587 端口走 STARTTLS |
| `FOLIO_MAIL_DEBUG` | `0` | 设为 `1` 时不发邮件，把验证码写进日志并在界面显示，仅用于自测 |
| `FOLIO_ALERT_EMAIL` | 空 | 监控告警收件邮箱；留空时使用 `FOLIO_SMTP_FROM` |
| `OSS_BUCKET` | 空 | 异地备份 OSS Bucket；留空则关闭异地备份 |
| `OSS_REGION` | 空 | OSS 区域，例如 `cn-shanghai` |
| `OSS_PREFIX` | `folio-backups` | 异地备份对象前缀 |
| `OSS_BACKUP_PASSPHRASE_FILE` | `/root/.folio-backup-pass` | 加密口令文件；存在时上传 `.enc` 加密包 |
| `FOLIO_LOGIN_CAPTCHA` | `0` | 设为 `1` 时，密码登录和发送邮箱验证码需要图形验证码 |
| `FOLIO_CAPTCHA_DEBUG` | `0` | 设为 `1` 时接口返回图形验证码答案并在页面自动填入，**仅本地自测** |
| `FOLIO_QQ_APP_ID` | 空 | QQ 互联应用 ID；三项都填后可在「用户管理 → 注册设置」开启 QQ 登录 |
| `FOLIO_QQ_APP_KEY` | 空 | QQ 互联应用密钥 |
| `FOLIO_QQ_REDIRECT` | 空 | QQ 回调地址，例如 `http://localhost:8080/api/auth/qq/callback` |
| `FOLIO_QQ_API_BASE` | `https://graph.qq.com` | QQ 接口地址，一般无需修改 |
| `FOLIO_WEB_URL` | 空 | QQ 登录成功后的前端地址；Vite 开发填 `http://localhost:5173`，同源部署留空 |
| `FOLIO_WEB` | `../web/dist` | 前端构建产物目录 |
| `FOLIO_DEMO` | `0` | 是否在空库时写入演示数据；**正式部署保持 `0`** |
| `FOLIO_ADMIN_USERNAME` | 空 | 可选：空库启动时创建超级管理员的用户名；避免第一个公网注册者抢到超管 |
| `FOLIO_ADMIN_PASSWORD` | 空 | 可选：配合 `FOLIO_ADMIN_USERNAME` 使用，8-64 位；创建后建议从 `.env` 删除 |
| `FOLIO_TRUSTED_PROXIES` | 本机 + Docker 私网 | 允许携带 `X-Forwarded-For` 的反向代理地址，逗号分隔；公网直连时应留空或只填代理地址 |
| `TZ` | `Asia/Shanghai` | 容器和服务时区，影响每日阅读统计与阅读统计日期 |
| `NPM_REGISTRY` | npm 官方源 | 构建前端时的 npm 源；国内服务器可设为 `https://registry.npmmirror.com` |
| `GOPROXY` | Go 官方代理 | 构建后端时的 Go 模块代理；国内服务器可设为 `https://goproxy.cn,direct` |
| `FOLIO_SITE_NAME` | `知微` | 站点名 |
| `FOLIO_SITE_DESC` | 一句话简介 | 站点描述 |
| `FOLIO_SITE_OWNER` | `weijia` | 页脚署名 |
| `FOLIO_SITE_URL` | 空 | 站点公开地址，例如 `https://example.com`；留空时按请求 Host 推导，生产环境建议显式配置 |

复制 `.env.example` 为 `.env` 即可让 `./dev.sh` 读取。DSN 中含 `&`，在 `.env` 里请用引号包住。

> 非演示模式下，弱 `FOLIO_SECRET` 会让服务拒绝启动；`.env` 含 JWT 密钥和 SMTP 授权码，请执行 `chmod 600 .env` 并纳入安全备份。首次部署建议用 `FOLIO_ADMIN_*` 创建超管，再关闭公开注册。

## 数据模型

只有 29 张表：

| 表 | 用途 |
| --- | --- |
| `users` | 用户名、昵称、邮箱、密码哈希、简介、角色、最后登录 |
| `user_settings` | 私信开关、站内通知偏好，保留旧版隐私与主页样式字段 |
| `user_sessions` | 登录会话：token 标识、IP、User-Agent、设备、最近活跃、过期与撤销时间 |
| `categories` | 文章分类 |
| `series` | 文章合集：标题、介绍、作者 |
| `documents` | 文章与文档共用：`kind`、`title`、`abstract`、`content`、`parent_id`、`category_id`、`series_id`、`series_order`、`tags`、`status`、`private`、`open_comment`、计数字段 |
| `likes` | 用户与内容点赞（唯一索引） |
| `favorite_folders` | 历史收藏夹，仅保留数据 |
| `favorites` | 用户与内容收藏（唯一索引，带 `folder_id`） |
| `comments` | 两级评论：`parent_id` 为空是根评论，否则指向根评论 |
| `comment_likes` | 评论点赞 |
| `follows` | 历史关注关系，仅保留数据 |
| `messages` | 文字私信、已读时间及历史图片地址 |
| `notifications` | 点赞 / 评论 /  私密阅读申请与结果通知 |
| `images` | 上传图片：文件名、存储提供方、对象键、URL、MIME、大小、内容哈希、上传者 |
| `ai_provider_keys` | 用户选择记住的 AI Key：按用户和服务商唯一，密钥加密保存 |
| `errata` | 历史勘误记录 |
| `ai_feedback` | 历史 AI 回答反馈：用户、服务商、模型、问题、回答摘要和是否有帮助 |
| `ai_summary_settings` | 超级管理员配置的 AI 摘要：服务商、模型、加密 Key、启用状态 |
| `view_histories` | 登录用户的浏览历史（用户 + 内容唯一） |
| `doc_daily_stats` | 内容每日阅读量（内容 + 日期唯一），用于阅读统计 |
| `invite_codes` | 一次性邀请码：备注、有效期、创建者、使用者和使用时间 |
| `document_revisions` | 内容历史版本：标题、摘要、正文、标签、状态、私密标记、编辑者与时间 |
| `doc_access_requests` | 私密文档阅读申请：私密范围、申请人、所有者、说明、状态与处理时间 |
| `email_codes` | 邮箱验证码：用途、HMAC 摘要、过期时间、尝试次数、消费时间 |
| `site_settings` | 单行站点设置：名称、描述、维护者、注册开关、QQ 登录开关、图形验证码、ICP/公安备案号 |
| `storage_settings` | 单行图片存储设置：提供方、加密后的七牛密钥、空间、域名、区域与对象前缀 |
| `operation_logs` | 操作日志：操作者、动作、对象、详情、IP、User-Agent |
| `global_notices` | 历史全站公告：标题、内容、链接、发布者 |
| `notice_reads` | 每个用户对全站公告的已读记录（公告 + 用户唯一） |

`documents.status` 包含 `draft`、`scheduled` 与 `published`。草稿和定时内容只有作者本人和超级管理员可见；定时内容到点后由后台任务自动转为已发布。分类只作用于文章，文档仍然使用 `parent_id` 目录树。

MySQL 与 SQLite 共用同一套模型和迁移代码；Redis 不保存业务数据，只保存 JWT 黑名单与浏览量去重键，因此可以随时清空。

## Redis 用来做什么

- **登出黑名单**：JWT 是无状态的，登出时把 token 的 `jti` 写入 Redis，直到它自然过期。没有 Redis 时，登出只清理前端状态。
- **浏览量去重**：同一用户（未登录时按 IP）在 30 分钟内重复打开同一篇内容只计一次浏览。
- **自动降级**：`FOLIO_REDIS_ADDR` 为空，或启动时连接失败，站点仍可完整运行，只是上述两项失效。
- **健康检查**：`GET /api/health` 会返回 `db`、`dbStatus`、`redis`（`up` / `off` / `down`）。

## 阅读与交互

首页以水墨山景引导阅读。内页使用宋体标题、暖色纸面和松绿色选中态。正文支持调整字号和行宽。切换筛选条件时保留当前列表，直到新数据返回。

- 文章标签在窄屏折叠成 `+N`，可展开查看全部标签。
- 编辑器中用上下键选择候选标签，回车确认。输入法组词时不会提交半个词或删除已有标签。
- 弹窗关闭后焦点回到触发控件。系统开启减少动态效果时，界面会缩减过渡动画。

## 图片与对象存储

默认使用本地磁盘，也可以把新图片切换到七牛云。两种模式共用同一个上传接口、去重逻辑和管理后台图库。

### 在网页里配置（推荐）

超级管理员进入「管理后台 → 存储设置」，可以直接：

- 在本地磁盘和七牛云之间切换，保存后立即生效，不需要重启；
- 填写 AccessKey、SecretKey、空间名、绑定域名、区域和对象前缀；
- 点「测试连接」会上传一个临时文件并立即删除，用来验证密钥、空间和写入权限；
- 密钥不会回显：读取接口只返回「是否已配置」，留空表示保持原密钥；
- 七牛密钥用 `FOLIO_SECRET` 派生出的 AES-GCM 密钥加密后写入数据库；如果更换了 `FOLIO_SECRET`，需要在后台重新填写七牛密钥；
- 后台保存过配置后，数据库配置优先于环境变量；环境变量只作为首次启动或未保存过配置时的默认值。

两种模式的行为：

- 本地模式：文件写到 `FOLIO_UPLOAD_DIR`，通过 `/uploads/*` 访问；
- 七牛模式：文件由服务端上传到七牛，返回绑定域名下的 URL；
- 已存在的图片继续按各自记录的存储方式访问和删除，切换模式不会丢历史图片；
- 删除图片时会先检查是否还有其他记录引用同一个对象，没有引用才删除七牛或本地文件；
- 目前面向公开读取的 Bucket；私有 Bucket 需要额外的签名代理，暂未启用。

### 用环境变量提供初始配置

不经过网页时，也可以在 `.env` 里提供初始值；后台保存后会以网页配置为准。

```bash
FOLIO_STORAGE=qiniu
FOLIO_QINIU_ACCESS_KEY=你的AccessKey
FOLIO_QINIU_SECRET_KEY=你的SecretKey
FOLIO_QINIU_BUCKET=your-bucket
FOLIO_QINIU_DOMAIN=https://image.example.com
FOLIO_QINIU_REGION=z0
```

正文图片使用本站上传，不再要求外链：

- 编辑器支持**选择文件、粘贴剪贴板图片、拖拽图片**三种方式；
- 上传后自动插入 Markdown：本地模式是 `/uploads/2026/10/xxxx.png`，七牛模式是完整的云存储 URL；
- 支持 JPG、PNG、GIF、WebP，默认单张上限 10MB；
- 文件按内容哈希命名，同一张图重复上传只会存一份；
- 「文件管理 → 附件」按所属内容列出附件，点击「管理附件」回原文编辑。移除附件仅解除关联，不删除底层文件。
- 「文件管理 → 图片列表」可以预览、复制链接、下载和删除图片；超级管理员看全站，管理员只看自己上传的；
- 分享预览图和默认头像由站点生成。

Docker 全栈使用独立的 `uploads-data` 卷保存本地图片，重建容器不会丢失；切换到七牛后新图不再落这个卷。

## AI 摘要（可选）

编辑器里的「AI 摘要」按钮会用正文生成标题、摘要和标签。超级管理员可以在「管理后台 → AI 摘要」里配置：

- 服务商：Anthropic、DeepSeek、智谱 GLM、Kimi、通义千问；
- 模型：使用服务商预设模型，或填写服务商支持的模型名；
- API Key：使用 `FOLIO_SECRET` 加密保存，接口不会回显；
- 启用开关：关闭或没有配置 Key 时，编辑器不会显示 AI 摘要按钮，接口返回不可用。

这里的站点 Key 只服务编辑器摘要，`/search/ask` 问答始终要求用户自带 Key。只会补空字段，不会覆盖已经写好的内容；正文太少、太长或服务商请求失败时会拒绝。旧版的 `FOLIO_AI_API_KEY` / `FOLIO_AI_MODEL` 仍作为数据库没有配置时的兼容回退。

## QQ 登录（可选）

在 [QQ 互联](https://connect.qq.com/) 创建网站应用后，配置：

```bash
FOLIO_QQ_APP_ID=你的 AppID
FOLIO_QQ_APP_KEY=你的 AppKey
FOLIO_QQ_REDIRECT=http://localhost:8080/api/auth/qq/callback
```

回调地址必须与 QQ 互联后台的「回调地址」完全一致。第一次用 QQ 登录会自动创建账号（用户名形如 `qq_ab12cd34`，昵称取 QQ 昵称，密码随机），之后用同一个 QQ 号会回到同一账号。QQ 用户可以在「账号设置 → 登录与安全」里绑定邮箱，再用邮箱验证码设置密码。

配置好凭据并重启后，QQ 登录默认开启；超级管理员可以在「管理后台 → 用户管理 → 注册设置」随时关闭或重新开启。还没有申请 QQ 互联应用时保持关闭即可。

流程是服务端回调：QQ 授权后跳回 `/api/auth/qq/callback`，服务端校验签名与 state，再用 5 分钟有效的一次性票据把浏览器送回 `/login` 并换取登录 token，token 不出现在 URL 里。本地 Vite 开发时把 `FOLIO_WEB_URL` 设为 `http://localhost:5173`；Docker 或同源部署留空即可。

## AI 问答（用户自备 Key）

`/search/ask` 页面允许任何登录用户向站内知识库提问：

- 用户必须自己填写所选服务商的 API Key，**本站不提供 Key，也不会用站点的 `FOLIO_AI_API_KEY` 代替**；
- 可选服务商：Anthropic、DeepSeek、智谱 GLM、Kimi、通义千问；每个服务商自带常用模型，也可以手动填写新模型名称；
- 默认只在当前浏览器标签页的 sessionStorage 中记住 Key（按服务商分别记忆）；
- 勾选「记住 Key」后，Key 会使用 `FOLIO_SECRET` 加密保存到 `ai_provider_keys` 表，下次留空即可直接使用；接口只返回是否已保存，不回显明文，不写操作日志，可以随时清除；
- 从文章或文档页点「问这篇」会把当前内容作为优先上下文提交；
- 知识库由已发布的文章、文档和「站点帮助」目录共同组成。文章会切成分块，标题、摘要、标签、分类和正文一起参与检索，取最相关的片段而不是整篇塞给模型；
- 「站点帮助」是一份可扩展的功能目录，供站内 AI 检索；每条功能带标题、摘要、步骤、路由、关键词和适用角色，管理员专属功能只对管理员检索；
- 网页只依据站内资料回答，默认使用推荐模型，可在「高级模型设置」切换；
- 支持多轮追问、SSE 流式输出、来源片段展开和知识库覆盖统计；对话只保存在当前标签页；
- 回答要求优先引用站内资料，并返回来源列表；资料不足时会明确说明；
- 如果通过反向代理部署，请使用 HTTPS，避免 Key 在传输过程中暴露。

站点帮助目录位于 `server/handlers/site_help.json`。新增功能时同步更新目录，方便 AI 检索。

如果某个服务商需要通过代理或私有网关访问，可以在部署环境里覆盖它的地址（留空则使用官方地址）：

| 环境变量 | 默认地址 |
| --- | --- |
| `FOLIO_AI_BASE_URL` | `https://api.anthropic.com` |
| `FOLIO_DEEPSEEK_BASE_URL` | `https://api.deepseek.com/v1` |
| `FOLIO_GLM_BASE_URL` | `https://open.bigmodel.cn/api/paas/v4` |
| `FOLIO_KIMI_BASE_URL` | `https://api.moonshot.cn/v1` |
| `FOLIO_QWEN_BASE_URL` | `https://dashscope.aliyuncs.com/compatible-mode/v1` |

## 隐私与消息偏好

「个人空间 → 账号设置 → 消息偏好」里可以设置：

- 是否允许别人发送私信（关闭后新私信会被拒绝，已有对话仍可查看）；
- 是否生成评论/回复、点赞、阅读授权变更通知。

收藏仅本人可见。公开主页统一使用默认封面。升级时保留历史关注关系、旧版偏好和私信图片。

文章可在写作页的更多设置中手动置顶到文章列表。公开主页按内容类型展示作品。

「账号设置 → 登录与安全」里还会显示最近 12 条登录与安全动作（登录、注册、改密、找回密码、绑定邮箱），数据来自操作日志，只对本人可见。

同一页面的「登录设备」会列出当前有效会话、设备、IP 与最近活跃时间，可以退出单个设备、退出其他设备或退出所有设备。修改密码会退出其他设备；通过邮箱重置密码会让所有旧会话失效，需要重新登录。所有撤销都会立即生效，不依赖 Redis。

登录、注册和评论还带有基础限流：登录同一账号 5 分钟最多 10 次、同一 IP 最多 20 次；注册同一 IP 10 分钟最多 5 个账号；评论每人每分钟最多 10 条。超限返回 `429` 和 `Retry-After`。限流计数保存在进程内，重启后清空。

这些设置保存在 `user_settings`，没有记录时按全部公开、全部通知处理；新增的通知开关带数据库默认值，老用户不需要迁移。

## 邮箱验证码（可选）

配置 SMTP 后，站点会启用邮箱相关能力：

- 注册时先给邮箱发 6 位验证码，验证通过才能创建账号；
- 登录页多一个「邮箱验证码」标签，可以不用密码登录；
- 「个人空间 → 账号设置 → 登录与安全」里可以绑定或更换邮箱，绑定同样要验证；
- 忘记密码时用邮箱验证码设置新密码；
- 验证码 10 分钟有效，只存 HMAC 摘要，验证成功或用错 5 次后立即作废；
- 同一邮箱 60 秒内只能发一次，24 小时最多 10 封；

如果站点对外开放，建议同时开启登录图形验证码：

```bash
FOLIO_LOGIN_CAPTCHA=1
```

开启后密码登录和发送邮箱验证码都需要先输入图片上的 4 位字符；验证码一次性使用，5 分钟内有效。图形验证码由服务端生成 PNG，不依赖前端组件库。本地没有 OCR 时可以临时设置 `FOLIO_CAPTCHA_DEBUG=1`，接口和页面会直接显示答案；**部署时不要开启**。

本地没有 SMTP 也可以自测，把 `FOLIO_MAIL_DEBUG` 设为 `1`：

```bash
FOLIO_MAIL_DEBUG=1 ./dev.sh
```

此时不会真的发信，验证码会打印在服务端日志里，并自动填入页面上的「开发模式验证码」提示。**部署时不要开启这个开关。**

常见的 QQ 邮箱配置：

```bash
FOLIO_SMTP_HOST=smtp.qq.com
FOLIO_SMTP_PORT=587
FOLIO_SMTP_USER=you@qq.com
FOLIO_SMTP_PASSWORD=你的 SMTP 授权码
FOLIO_SMTP_FROM=you@qq.com
```

## 版本历史与导出

新建内容仅支持文章和文档。启动时历史问答原地转为文档，保留编号、版本、可见性与授权。升级前建议先备份数据库。已停用邮件订阅和群发，旧邮件中的退订链接仍有效。读者可以通过 RSS 订阅文章。旧站主简介、联系方式和关于页资料留在数据库，不再通过站点信息公开。

升级保留旧文章正文、版本、沙箱和活文档配置，以及历史勘误、AI 反馈、公告和已读记录。旧版 `run:js` 代码块按静态代码展示，已知印章标记仅在阅读时隐藏。分享弹窗保留复制链接、系统分享和打印，外链预览仍使用站点元信息。

编辑已有内容后，编辑器顶部会出现「历史版本」：

- 每次实际修改并保存时，保存前的版本会写入 `document_revisions`；
- 历史面板可以查看旧标题、状态、正文和编辑者，并一键恢复；
- 历史面板支持「与当前差异」，按行标出新增和删除内容；
- 恢复前会先把当前内容再存一条历史，不会覆盖掉唯一副本；
- 删除内容时会一并清理它的历史版本。

管理后台「内容管理」提供「导出 Markdown」：

- 下载 zip，按 `articles/` 与 `docs/` 分目录；
- 每篇带 YAML frontmatter（标题、类型、状态、作者、分类、标签、时间、上级文档）和正文；
- 图片不会被复制进 zip，仍引用站内 `/uploads` 或对象存储地址，备份时需要连同图片一起保存。

## 双向链接与反向链接

在正文里写 `[[另一篇内容的标题]]`，渲染时会自动解析成站内链接；找不到同名内容时显示为虚线占位。

- 标题索引只包含当前读者可见的已发布内容，草稿、定时和私密文档不会泄漏；
- 知识库文档底部显示「反向链接」，列出所有正文里引用了当前标题的其他内容；
- 链接按标题解析，修改标题后旧链接会失效，需要同步修改引用它的正文。

## 阅读统计

进入管理后台的「数据与日志」可以查看 7 / 30 / 90 天的阅读统计。

- 每日阅读、内容新增、读者新增趋势；
- 区间阅读、累计阅读、新增内容和新增读者；
- 热门内容排行；
- 系统状态按需加载，包含数据库、Redis、图片存储和运行信息。

每日阅读写入 `doc_daily_stats`，同一篇内容同一天只保留一行；演示模式会在统计表为空时补一份近 30 天的展示数据，真实部署设置 `FOLIO_DEMO=0` 后只记录实际访问。

## 站点设置与操作日志

超级管理员还可以管理站点设置与查看操作日志。

- **站点设置**管理名称、描述、页脚维护者、备案号、首页 GitHub 链接与 AI 摘要。
- **操作日志**：记录登录、注册、创建/更新/删除内容、分类、图片、角色调整、站点设置等动作，包含操作者、时间、IP 与对象编号，可按关键词搜索并分页。

`FOLIO_SITE_NAME`、`FOLIO_SITE_DESC`、`FOLIO_SITE_OWNER` 和 `FOLIO_LOGIN_CAPTCHA` 只在数据库还没有站点设置时作为初始值。第一次启动后，以管理后台里的值为准。ICP/公安备案号留空时页脚不显示，填写后自动展示并链接到对应备案查询页。

## SEO、RSS 与分享卡片

站点不依赖前端 JS 也能提供基础 SEO 信息：

- `/feed.xml`：最近 30 篇已发布文章的 RSS 2.0 订阅；
- `/sitemap.xml`：首页、文章/文档列表、全部已发布内容与公开读者主页；
- `/robots.txt`：屏蔽后台、登录、私信、编辑与搜索页，并指向 sitemap；
- `/api/art/cover.png`：1200×630 的分享卡片底图，沿用站内封面的纸面与线稿语言；
- Go 服务在返回 `index.html` 时会根据当前路径注入标题、description、canonical、Open Graph、Twitter Card 和 JSON-LD；爬虫不执行 JS 也能读到；
- 文章和文档详情页提供「复制链接」按钮。

生产环境请设置：

```bash
FOLIO_SITE_URL=https://your-domain.com
```

不设置时会按请求的 `Host` 推导，效果在本地可用，但反向代理后可能出现错误域名。

## 页面与功能

- `/` 首页提供文章、知识库和项目仓库入口。
- `/articles` 文章列表：标签、分类筛选，手动置顶优先、按时间倒序，分页
- `/series`、`/series/:id` 合集：按作者整理的系列文章，合集页按合集内排序展示
- `/articles/:id` 文章详情：Markdown 正文、标题锚点、字号/行宽/浏览器打印、固定目录、移动端目录抽屉、图片灯箱、右侧点赞/收藏/复制链接、阅读进度、回到顶部、作者卡、合集入口、上一篇/下一篇、评论
- `/docs` 知识库总览：左侧目录树 + 文档卡片
- `/docs/:id` 文档详情：目录树、面包屑、标题锚点、字号/行宽/浏览器打印、固定右侧目录、移动端目录抽屉、图片灯箱、上一篇/下一篇、右侧点赞收藏/复制链接、反向链接、评论；私密文档仅限作者、超级管理员和已获授权的读者访问
- `/search` 全站搜索：相关度排序、关键词高亮、摘要片段、文章、文档、项目和合集筛选、分页；点击标签进入全站聚合
- 首页在知识库下方直接展示公开作品，旧路径 `/projects` 跳转至 `/#projects`。
- `/u/:username` 公开主页展示文章和文档
- `/write`、`/write/:id` 编辑器：Markdown 分栏预览、图片上传/粘贴/拖拽、分类/合集内联新建、可折叠设置栏、标签、评论开关、历史版本与差异对比、草稿/定时/立即发布、文档树父级与排序（仅超级管理员和管理员）
- `/messages` 私信与通知：会话列表、WebSocket 实时消息、轮询兜底、通知类型筛选、单条/全部已读
- `/search/ask` AI 回答（兼容 `/ask`）：用户自带 API Key（Anthropic、DeepSeek、智谱 GLM、Kimi、通义千问），检索已发布内容与站点帮助，支持站内资料引用、多轮追问、流式回答、针对当前内容提问
- `/me` 个人空间包含个人资料、我的阅读和账号设置。收藏、浏览历史和已有阅读授权集中在我的阅读中。取消收藏可撤销，收藏数不公开。
- 仅管理员可生成 API 令牌，普通读者可以管理已有令牌。退出其他设备保留外部工具授权，退出所有设备会同时吊销令牌。
- `/admin` 默认进入内容管理，分类、合集和已有阅读授权在内容管理中。其余入口为项目管理、文件管理、数据与日志、用户管理和站点设置。普通管理员看不到用户管理，站点设置仅显示系统状态。
- `/login`、`/register` 登录注册：密码登录、邮箱验证码登录、QQ 登录、注册；关闭注册后可通过一次性邀请链接注册
- `/forgot` 通过邮箱验证码重置密码

交互细节：

- 按 `/` 或 `⌘K` 唤起快速搜索，支持键盘上下选择、回车打开；
- 文章与文档页顶部有阅读进度条，右侧目录会跟随滚动高亮当前章节；
- 阅读页支持字号、行宽和浏览器打印，打印稿会隐藏浮动控件并叠加浅色原创水印；
- 删除、退出设备等操作使用站点自己的确认弹窗，下拉选择也使用统一的手写组件；
- 列表和详情页使用骨架屏，页面切换有轻量过渡，遵循系统的减少动态效果设置；
- 编辑器会提示「未保存」并在离开页面前确认；每 3 秒自动保存本地草稿，刷新或重新打开时可以恢复；密码输入框可以切换显示；
- 主导航包含文章和知识库。专题合集在文章页，AI 回答在搜索页。管理员从头像菜单进入写作或管理后台。
- 在新建写作页选择「导入」，可导入 Markdown 或 ZIP。单篇进入编辑器，多章可批量存为草稿或发布，失败时可在当前页面从中断章节重试。旧地址 `/publish` 跳转到导入面板。
互动说明：

- 私信通过 WebSocket 实时推送；连接不可用或断开时，页面每 10 秒轮询兜底。打开会话时会标记已读；会话超过 50 条时可以继续加载更早消息；
- 私信仅支持发送文字，按 Enter 发送，Shift + Enter 换行，输入法选词时不会误发。历史图片仍可查看；
- 通知覆盖点赞、评论/回复、私密阅读申请与处理结果，可按类型或未读筛选，点击单条即可标记已读。
- 收藏是私密的，只有自己能在「我的收藏」里看到，原有分组下的收藏统一展示；
- 评论只有两级，回复会显示「回复 @某某」；编辑器里关掉「允许读者评论」后，接口会拒绝新评论，已有评论仍可阅读和点赞。

## API 概要

所有接口以 `/api` 开头，成功时返回资源本身（列表为 `{items, total, page, pageSize}`），失败时使用 HTTP 状态码并返回 `{"error": "中文说明"}`。

| 分组 | 主要接口 |
| --- | --- |
| 认证 | `POST /auth/register`、`POST /auth/login`、`POST /auth/email/login`、`POST /auth/password/reset`、`POST /auth/email/code`、`GET /auth/email/status`、`GET /auth/captcha`、`GET /auth/qq/status`、`GET /auth/qq/url`、`GET /auth/qq/callback`、`POST /auth/qq/exchange`、`POST /auth/logout`、`GET /me`、`PUT /me/email` |
| 用户 | `GET /users/:username` |
| 合集 | `GET /series`、`GET /series/:id`、`GET /me/series`、`POST /series`、`PUT|DELETE /series/:id` |
| 内容 | `GET /docs`、`GET /docs/:id`、`GET /docs/:id/access`、`GET /doc-links`、`GET /docs/:id/backlinks`、`GET /docs/:id/related`、`GET /docs/:id/revisions`、`GET /docs/:id/revisions/:revisionID`、`POST /docs/:id/revisions/:revisionID/restore`、`POST /docs`、`PUT /docs/:id`、`DELETE /docs/:id`、`GET /doc-tree` |
| 分类 | `GET /categories`、`POST /categories`、`PUT /categories/:id`、`DELETE /categories/:id` |
| 图片 | `POST /images`、`GET /images`、`DELETE /images/:id`；本地模式通过 `/uploads/*` 访问，七牛模式返回云存储 URL |
| AI | `GET /ai/status`、`POST /ai/analyze`（仅管理员）、`GET /ai/providers`、`GET /ai/meta`、`GET|PUT /ai/keys`、`DELETE /ai/keys/:provider`、`POST /ai/ask`、`POST /ai/ask/stream`（SSE，登录用户需自带 Key） |
| 互动 | `POST /docs/:id/like`、`POST /docs/:id/favorite`、`GET|POST /docs/:id/comments`、`POST /comments/:id/like` |
| 消息 | `GET /messages/conversations`、`GET|POST /messages/with/:username`、`GET /notifications?type=&unread=`、`POST /notifications/read`、`POST /notifications/:id/read`、`GET /ws`（WebSocket，token 查询参数） |
| 我的 | `GET /me/docs`、`GET /me/favorites`、`GET|DELETE /me/history`、`GET /me/access-requests`、`GET /me/access-requests/outgoing`、`PUT /me`、`PUT /me/password`、`GET|PUT /me/settings`、`GET /me/login-records`、`GET /me/sessions`、`DELETE /me/sessions/:id`、`POST /me/sessions/revoke-others`、`POST /me/sessions/revoke-all`、`GET /inbox` |
| 视觉 | `GET /art/cover.svg`、`GET /art/cover.png`、`GET /art/avatar.svg` |
| 站点 | `GET /site`、`GET /site/features`（公开的功能目录） |
| 搜索 | `GET /search`（相关度排序、摘要片段、标签建议、分页） |
| SEO | `GET /feed.xml`、`GET /sitemap.xml`、`GET /robots.txt` |
| 系统 | `GET /health` |
| 管理 | `PUT|DELETE /access-requests/:id`、`GET /admin/dashboard`、`GET /admin/system`、`GET /admin/docs`、`GET /admin/users`、`POST /admin/users`、`DELETE /admin/users/:id`、`PUT /admin/users/:id/role`、`GET|POST /admin/invites`、`DELETE /admin/invites/:id`、`GET|PUT /admin/access`、`GET|PUT /admin/settings`、`GET|PUT /admin/storage`、`POST /admin/storage/test`、`GET /admin/logs`、`GET /admin/export` |

## 备份与恢复

Docker 部署使用内置脚本：

```bash
./scripts/backup.sh
```

脚本会调用 `mysqldump --single-transaction` 导出数据库，复制 `app:/app/data/uploads`，同时把 `.env` 备份为 `env.backup`（含 `FOLIO_SECRET`），生成 `backups/folio-YYYYMMDD-HHMMSS.tar.gz`，并更新 `backups/latest.tar.gz`。可以用 `BACKUP_DIR` 改目录，用 `BACKUP_KEEP_DAYS` 改保留天数（默认 14 天）。

> 备份包包含数据库、上传文件和站点密钥，请设置 `chmod 600` 并妥善保管；丢失 `env.backup` 会导致已加密的 AI Key 和七牛密钥无法解密。

恢复时先解压，再导入数据库并复制上传目录：

```bash
tar -xzf backups/folio-YYYYMMDD-HHMMSS.tar.gz -C /tmp
docker compose exec -T db sh -c 'exec mysql -u"$MYSQL_USER" -p"$MYSQL_PASSWORD" "$MYSQL_DATABASE"' < /tmp/folio.sql
docker compose cp /tmp/uploads/. app:/app/data/uploads/
# 如需恢复站点密钥，把 env.backup 放回项目根目录的 .env
```

如果使用七牛云存储，图片不在本地上传目录里，需要在七牛侧另做备份与生命周期管理。

### 异地备份（可选）

`scripts/offsite-backup.sh` 会先生成本地备份，再用 `openssl` 加密并上传到阿里云 OSS。

1. 创建一个**私有** Bucket，建议开启服务端加密，并在 Bucket 设置生命周期（例如保留 30 / 90 天）。
2. 推荐给 ECS 绑定一个只授权该 Bucket 的 RAM 角色，然后配置 `aliyun` CLI：
   ```bash
   aliyun configure set --profile default --mode EcsRamRole \
     --ram-role-name <角色名> --region cn-shanghai
   ```
   也可以使用 RAM 子账号 AccessKey：`aliyun configure`。
3. 在 `.env` 设置 `OSS_BUCKET`、`OSS_REGION`、`OSS_PREFIX`。
4. 生成加密口令，**同时保存到你的密码管理器**：
   ```bash
   openssl rand -base64 32 > /root/.folio-backup-pass
   chmod 600 /root/.folio-backup-pass
   ```
5. 手动测试：
   ```bash
   ./scripts/offsite-backup.sh
   ```
6. 安装每日 04:00 的定时器：
   ```bash
   sudo install -m 644 deploy/folio-offsite-backup.service /etc/systemd/system/
   sudo install -m 644 deploy/folio-offsite-backup.timer /etc/systemd/system/
   sudo systemctl daemon-reload
   sudo systemctl enable --now folio-offsite-backup.timer
   ```

> 加密口令文件丢失后，OSS 上的备份将无法解密；请务必在服务器之外保留一份。

## 监控与告警

`scripts/monitor.py` 每 5 分钟检查一次：

- 应用本地 `/api/health` 和公网 HTTPS `/api/health`；
- app / db / redis / caddy 容器状态；
- 根分区磁盘使用率、可用内存；
- 最近一次备份是否超过 36 小时；
- HTTPS 证书是否在 14 天内过期。

异常时通过 `.env` 里的 SMTP 配置发邮件到 `FOLIO_ALERT_EMAIL`；同一异常 6 小时内不会重复发送，恢复后会再发一封恢复邮件。

安装 systemd 定时器：

```bash
sudo install -m 644 deploy/folio-monitor.service /etc/systemd/system/
sudo install -m 644 deploy/folio-monitor.timer /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now folio-monitor.timer
sudo systemctl list-timers folio-monitor.timer
```

手动测试邮件：

```bash
python3 scripts/monitor.py --test-email
```

## 一些实现约定

- **摘要**：不填时自动从 Markdown 正文提取前 120 字。
- **计数**：点赞、收藏、评论写入后重新 `COUNT(*)` 回写，避免增量漂移。
- **删除**：删除文档会递归删除子文档及其评论、点赞、收藏、通知；删除根评论会连同回复一起删除；删除用户会清理其全部内容、互动、图片和浏览历史。
- **图片**：支持上传、粘贴与拖拽；默认保存在 `FOLIO_UPLOAD_DIR`，可以在管理后台「存储设置」切换到七牛，也可以用环境变量提供初始配置；默认头像与分享预览图由站点生成。
- **备份**：Docker 部署可直接运行 `./scripts/backup.sh`，会把 MySQL 和 `uploads-data` 打成一个带时间戳的压缩包放到 `backups/`，默认保留 14 天；SQLite 可用 `sqlite3 folio.db ".backup 'backup.db'"`。七牛图片由对象存储侧负责备份与生命周期。
- **主题**：默认跟随系统明暗偏好，切换后记住选择。

## License

本项目使用 MIT License，详见 [LICENSE](LICENSE)。第三方依赖保留各自许可证。

## 已知边界

- 通知仍然靠 10 秒轮询；私信有 WebSocket 实时推送与轮询兜底。
- 邮件是可选的：未配置 SMTP 时邮箱验证码、邮箱登录和找回密码会自动关闭，用户名密码登录不受影响。
- 搜索使用 `LIKE`，适合个人规模的数据量；MySQL 下同样可用。
- 演示数据默认关闭；本地演示脚本会显式设置 `FOLIO_DEMO=1`。正式部署请保持 `0` 并设置强 `FOLIO_SECRET`。
- 目前不包含从其他博客或文档系统导入历史数据的脚本；如有需要，可以按现有表结构单独编写导入工具。
- 操作日志没有自动归档；个人站点数据量下通常无需处理，数据量大时可以按时间手动清理 `operation_logs`。
- 限流是进程内固定窗口实现，适合单实例部署；多实例时应改为 Redis 共享计数。
- 按需求移除了 Banner、文章审核流、文档权限/密码；收藏保持私密，没有公开收藏页。
