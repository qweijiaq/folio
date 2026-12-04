import { describe, expect, it } from 'vitest'
import {
  firstVisitBytes,
  formatChunk,
  kbOf,
  parseIndexAssets,
  parseStaticImports,
  routeOf,
  staticClosure
} from './buildMetrics.js'

describe('routeOf', () => {
  it('按语义前缀归属路由，忽略 contenthash', () => {
    expect(routeOf('Home-BZ7B5pvd.js')).toBe('/')
    expect(routeOf('ArticleDetail-iiEKBijR.js')).toBe('/articles/:id')
    expect(routeOf('About-BAO65O--.js')).toBe('/about')
    expect(routeOf('Home-Bikk8-S7.css')).toBe('/')
  })

  it('组件共享与入口各成一档', () => {
    expect(routeOf('MarkdownView-LOJOe7OD.js')).toBe('共享组件')
    expect(routeOf('index-abc.js')).toBe('入口/运行时')
  })

  it('缺省输入不抛错', () => {
    expect(routeOf('')).toBe('入口/运行时')
    expect(routeOf(null)).toBe('入口/运行时')
  })
})

describe('parseStaticImports', () => {
  it('只取静态 import，不跟随动态 import()', () => {
    const code = 'import{x}from"./index-abc.js";import"./style-def.js";const m=()=>import("./Home-ghi.js");'
    expect(parseStaticImports(code).sort()).toEqual(['index-abc.js', 'style-def.js'])
  })

  it('处理单引号与去重', () => {
    const code = `import a from './a.js';import b from './a.js';`
    expect(parseStaticImports(code)).toEqual(['a.js'])
  })
})

describe('kbOf / formatChunk', () => {
  it('字节转 KB 四舍五入', () => {
    expect(kbOf(1024)).toBe(1)
    expect(kbOf(1536)).toBe(2)
    expect(kbOf(0)).toBe(0)
  })

  it('formatChunk 追加 rawKB/gzipKB/route', () => {
    const chunk = formatChunk({ name: 'Home-x.js', raw: 4096, gzip: 2048 })
    expect(chunk).toMatchObject({ rawKB: 4, gzipKB: 2, route: '/' })
  })
})

describe('parseIndexAssets', () => {
  it('收集 module 脚本、modulepreload 与样式表，去重且去掉 assets/ 前缀', () => {
    const html = `<!DOCTYPE html><html><head>
      <link rel="stylesheet" href="/assets/index-abc.css">
      <link rel="modulepreload" crossorigin href="/assets/vendor-def.js">
      <script type="module" crossorigin src="/assets/index-ghi.js"></script>
      <link rel="icon" href="/favicon.svg">
    </head></html>`
    expect(parseIndexAssets(html)).toEqual(['index-ghi.js', 'vendor-def.js', 'index-abc.css'])
  })

  it('空输入返回空数组', () => {
    expect(parseIndexAssets('')).toEqual([])
    expect(parseIndexAssets(null)).toEqual([])
  })
})

describe('staticClosure', () => {
  it('沿静态 import 递归求闭包，动态 import 不进入', () => {
    const chunks = [
      { name: 'index-a.js', code: 'import"./b.js";import("./Home-c.js")' },
      { name: 'b.js', code: 'import"./d.js"' },
      { name: 'd.js', code: '' },
      { name: 'Home-c.js', code: '' }
    ]
    expect([...staticClosure('index-a.js', chunks)].sort()).toEqual(['b.js', 'd.js', 'index-a.js'])
  })

  it('缺省输入不抛错', () => {
    expect([...staticClosure('', undefined)]).toEqual([])
    expect([...staticClosure('x.js', null)]).toEqual(['x.js'])
  })
})

describe('firstVisitBytes', () => {
  it('累加 HTML 与首屏资源集合的 gzip', () => {
    const chunks = [
      { name: 'index-a.js', gzip: 100 },
      { name: 'vendor-b.js', gzip: 200 },
      { name: 'Home-c.js', gzip: 900 }
    ]
    expect(firstVisitBytes(50, ['index-a.js', 'vendor-b.js'], chunks)).toBe(350)
  })

  it('入口缺失时只算 HTML', () => {
    expect(firstVisitBytes(60, [], [])).toBe(60)
    expect(firstVisitBytes(undefined, undefined, undefined)).toBe(0)
  })
})
