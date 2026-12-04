// 站点变更日志：真实提交的演进记录。版本号按里程碑归档，不编造。
// tag 取 feature/fix/perf/design，用于前端筛选。数据来自 git log 的真实提交。
export const changelog = [
  {
    version: '0.7.0',
    date: '2026-12-04',
    title: '资源库上线：29 项资源类型',
    items: [
      { text: '统一媒体资源基座（13 类 asset_type，一张表复用上传/列表/灯箱）', tag: 'feature' },
      { text: '问答 / 书单影音 / 报告三类内容型资源', tag: 'feature' },
      { text: '留言墙 / 勘误 / 提问箱与统一审核队列', tag: 'feature' },
      { text: '策展合集：官方精选 + 读者策展', tag: 'feature' },
      { text: 'kind 白名单收敛，资源类型不污染文章/搜索/RSS/首页', tag: 'fix' }
    ]
  },
  {
    version: '0.6.0',
    date: '2026-12-04',
    title: '展示力升级与四态主题',
    items: [
      { text: '终端主题与纸张主题，四态循环切换', tag: 'design' },
      { text: '构建期指标、性能 HUD、Git 热力图、构建地图与代码考古', tag: 'feature' }
    ]
  },
  {
    version: '0.5.0',
    date: '2026-12-04',
    title: '门面升级：关于我强化',
    items: [
      { text: '关于页问答 / 里程碑 / 此刻在做 / 性能卡', tag: 'feature' },
      { text: '关于我后台编辑区与一次性草稿种子', tag: 'feature' }
    ]
  },
  {
    version: '0.4.0',
    date: '2026-12-03',
    title: '首屏性能与样式治理',
    items: [
      { text: '首屏 CLS 归零：主内容预留整屏与骨架同高', tag: 'perf' },
      { text: '首屏 /api/site 收敛为单入口去重', tag: 'perf' },
      { text: 'CSS 按路由拆包', tag: 'perf' },
      { text: '铅笔线三档语法与手写体白名单化', tag: 'design' },
      { text: '字体栈跨平台回退修正与单一来源', tag: 'fix' },
      { text: '动效三档时长与统一缓动令牌', tag: 'design' }
    ]
  },
  {
    version: '0.3.0',
    date: '2026-12-01',
    title: '门面升级（15 任务）',
    items: [
      { text: '首页模块进入视口淡入', tag: 'design' },
      { text: '可见性变化即时失效首页缓存', tag: 'fix' }
    ]
  }
]
