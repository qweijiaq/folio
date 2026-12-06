# 33 条质量修复账本

分支 `fix/quality-batch`。每行状态以 git log 为准；文件所有权列防止批次互撞。

| # | 问题 | 归属 | 状态 |
|---|---|---|---|
| 1 | WS 握手失败泄漏 goroutine/fd | A1 | ✅ 799b990 |
| 2 | 仅 MySQL 复现：定时发布把 published_at 写成 NULL | 主控 | ✅ 4e55b30 |
| 3a | 7 处 Find 不判错 | A2 | 进行中 |
| 3b | 检索失败冒充「没有」→ 502 | A2 | 进行中 |
| 3c | DB 抖被登出 + 清草稿 | 主控 | ✅ c5f9f2a（前端侧） |
| 4 | purgeUser 留孤儿 / 删文档漏清 | A4 | 进行中 |
| 5 | 评论点赞无幂等 + 计数非原子 | A3 | 进行中 |
| 6 | 发布不可逆（镜像 tag/回滚/502） | C10 | 进行中 |
| 7 | 图片备份是假的（七牛未下载） | 主控 | ✅ 7f2c170 + docs/BACKUP.md |
| 8 | 软 404（未知 id 返 200） | C1 | 进行中 |
| 9 | 审核通知渲染错 | B1 | 进行中 |
| 10 | AI 证据被截到 120 字 | 主控（pending: docs.go 被 A 占用） | 待做 |
| 11 | 搜索漏五类 + site_help 过期 | C2 | 进行中 |
| 12 | 审核闭环：留痕/理由/提问通知/合集重投 | A5 | 进行中 |
| 13 | 审核队列 50 封顶/无批量/无状态筛 | B11 后主控（ModerationPanel.vue 被 B 占用） | 待做 |
| 14 | 发布助手：逐章/数值序/父状态 | B2 | 进行中 |
| 15 | 引用 [n] 锚点/FAQ 锚点/截断可见 | B3 | 进行中 |
| 16 | 段落评论只有数据无渲染端 | B4 | 进行中 |
| 17 | 分享卡出图与预览不一致 | D1 | 进行中 |
| 18 | AI 反馈只进不出 | D2 | 进行中 |
| 19 | 导出不是真备份 | D3 | 进行中 |
| 20 | 勘误显示文章标题 | B11 | 进行中 |
| 21 | 改稿无缓冲态 | 主控（pending: docs.go 被 A 占用） | 待做 |
| 22 | 预览全量重渲染 + 无撤销栈 | B5 | 进行中 |
| 23 | frontmatter 只认 title | B7 | 进行中 |
| 24 | 流式 O(n²) + 滚动无效 | B6 | 进行中 |
| 25 | 标签无补全 | B8 | 进行中 |
| 26 | 主页 12 条上限 + 角标口径 | B9 | 进行中 |
| 27 | 计数口径：回复 50 / 公告 5 / 相关 80 | 主控：相关 80 ✅ c5f9f2a；回复/公告待 comments.go 释放 | 部分完成 |
| 28 | 搜索无限流/无索引 | C3 | 进行中 |
| 29 | admin 能力边界不一致 | C4 | 进行中 |
| 30 | 设置面板单张大表单 | C5 | 进行中 |
| 31 | 安全头双发/ReadTimeout/SSH | C6 | 进行中 |
| 32 | 文档 9 处过期 | C9 | 进行中 |
| 33 | manifest MIME/邀请 usedBy/日志/存储警告 | C6+C7+C8 | 进行中 |

## 文件所有权（并行期）

- 批次 A：realtime.go done；docs.go, comments.go, interactions.go, admin.go, ai_retrieval.go, ugc.go, collections.go, sessions.go, seo.go(RSS 段)
- 批次 B：web/src/views/{Messages,publish/*,write/*,Profile,admin/ModerationPanel}、components/{MarkdownView,ShareCard?}、publish/parse.js
- 批次 C：server/{search,handlers/search.go,middleware,main.go}, deploy/, docs/, web/src/data/site_help.json, web/src/views/admin/{MediaPanel,InvitePanel,LogsPanel,SettingsPanel}
- 批次 D：components/CoverImage.vue, composables/useArticleExport.js, handlers/{ai_feedback,export}.go, views/admin/AiFeedbackPanel.vue, Admin.vue, seo.go(share 段)
- 主控（已完成）：db/db.go, scripts/backup.sh, offsite-backup.sh, docs/BACKUP.md, handlers/related.go, stores/auth.js

## 收尾清单

1. 四批全部回报后：`cd web && npx vitest run`、`cd server && go vet ./... && go test ./... -count=1`、`npx playwright test`（需 dev server）
2. 补做 10 / 13 / 21 / 27（等占用文件释放）
3. 全量回归 + 合并 main + 用户确认后推送/部署
