// 外部分类导航静态数据。所有外链在渲染时统一加 rel="noopener noreferrer"。
// 每条标注 checkedAt（最近核验日期），方便日后定期清理失效链接。
// 只收录可验证来源的站点，不凑数。
export const CHECKED_AT = '2026-12'

export const linkGroups = [
  {
    name: '友人帐',
    icon: 'feather',
    links: [
      { title: 'Limboy', url: 'https://limboy.me/', desc: 'iOS 与产品思考，长期主义者的博客。' },
      { title: '阮一峰的网络日志', url: 'https://www.ruanyifeng.com/blog/', desc: '技术随笔与周刊，中文技术圈的常青树。' },
      { title: '酷 壳 – CoolShell', url: 'https://coolshell.cn/', desc: '陈皓的技术深度长文，值得反复读。' },
      { title: 'Overreacted', url: 'https://overreacted.io/', desc: 'Dan Abramov 关于 React 与工程思维的思考。' }
    ]
  },
  {
    name: '工具站',
    icon: 'settings',
    links: [
      { title: 'Excalidraw', url: 'https://excalidraw.com/', desc: '手绘风白板，画架构与草图的首选。' },
      { title: 'Squoosh', url: 'https://squoosh.app/', desc: '浏览器里的图片压缩，不上传服务器。' },
      { title: 'Regex101', url: 'https://regex101.com/', desc: '正则调试与解释，支持多语言方言。' },
      { title: 'JSON Crack', url: 'https://jsoncrack.com/', desc: '把 JSON 可视化成树图。' },
      { title: 'caniuse', url: 'https://caniuse.com/', desc: '浏览器兼容性查询，写 CSS 前先查。' },
      { title: 'Transform Tools', url: 'https://transform.tools/', desc: '各种数据格式互转的瑞士军刀。' }
    ]
  },
  {
    name: '学习资源',
    icon: 'book',
    links: [
      { title: 'MDN Web Docs', url: 'https://developer.mozilla.org/zh-CN/', desc: 'Web 平台最权威的参考手册。' },
      { title: 'Go by Example', url: 'https://gobyexample.com/', desc: '用可运行示例学 Go。' },
      { title: 'Refactoring Guru', url: 'https://refactoringguru.cn/', desc: '设计模式与重构，图解清晰。' },
      { title: 'SQLBolt', url: 'https://sqlbolt.com/', desc: '交互式 SQL 入门，边学边写。' },
      { title: 'The Odin Project', url: 'https://www.theodinproject.com/', desc: '完整的免费全栈开发课程。' }
    ]
  }
]
