import { describe, expect, it } from 'vitest'
import { coreFooter, isResourceRoute, menuLabelOf, resourceCrumbs, resourcePaths, siteMenu } from './siteMenu.js'

// router/index.js 在导入时就会 createRouter + createWebHistory，
// 需要一个最小 DOM 桩才能在本测试环境（node）里静态导入。
function el() {
  return {
    style: {},
    dataset: {},
    children: [],
    appendChild(child) {
      this.children.push(child)
      return child
    },
    removeChild() {},
    setAttribute() {},
    getAttribute() {
      return null
    },
    addEventListener() {},
    removeEventListener() {},
    cloneNode() {
      return el()
    },
    innerHTML: '',
    textContent: ''
  }
}

function installDomStub() {
  const location = {
    href: 'http://localhost/',
    origin: 'http://localhost',
    protocol: 'http:',
    host: 'localhost',
    hostname: 'localhost',
    pathname: '/',
    search: '',
    hash: '',
    assign() {},
    replace() {}
  }
  const history = { state: null, length: 1, pushState() {}, replaceState() {}, go() {} }
  const document = {
    title: '',
    baseURI: 'http://localhost/',
    documentElement: el(),
    head: el(),
    body: el(),
    createElement: () => el(),
    createElementNS: () => el(),
    createTextNode: () => el(),
    createComment: () => el(),
    querySelector: () => null,
    querySelectorAll: () => [],
    getElementById: () => null,
    addEventListener() {},
    removeEventListener() {},
    visibilityState: 'visible'
  }
  globalThis.document = document
  globalThis.window = {
    document,
    location,
    history,
    addEventListener() {},
    removeEventListener() {},
    scrollTo() {},
    matchMedia: () => ({
      matches: false,
      addEventListener() {},
      removeEventListener() {},
      addListener() {},
      removeListener() {}
    })
  }
  globalThis.history = history
  globalThis.location = location
}

installDomStub()
const { default: router } = await import('../router/index.js')

/** 路由表的扁平路径（含子路由），排除 catch-all —— 它会让任何路径都「可达」。 */
const routePaths = router
  .getRoutes()
  .map((record) => record.path)
  .filter((path) => !path.includes('pathMatch'))

/** 把路由 path 编译成正则：支持静态段、:param 与可选 :param?。 */
function pathToRegExp(path) {
  const segments = path.split('/').filter(Boolean)
  let re = ''
  for (const segment of segments) {
    if (segment.startsWith(':')) {
      const optional = segment.endsWith('?')
      re += optional ? '(?:/[^/]+)?' : '/[^/]+'
    } else {
      re += `/${segment.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}`
    }
  }
  return new RegExp(`^${re || '/'}$`)
}

const routeRegExps = routePaths.map((path) => ({ path, re: pathToRegExp(path) }))

function matchRoute(to) {
  const clean = to.split(/[?#]/)[0] || '/'
  return routeRegExps.find((entry) => entry.re.test(clean))
}

describe('siteMenu 结构', () => {
  it('分组名恰好为 读/看/玩/工具/参与，且每组都有项', () => {
    expect(siteMenu.map((group) => group.group)).toEqual(['读', '看', '玩', '工具', '参与'])
    for (const group of siteMenu) {
      expect(typeof group.group).toBe('string')
      expect(Array.isArray(group.items)).toBe(true)
      expect(group.items.length, `${group.group} 组没有项`).toBeGreaterThan(0)
    }
  })

  it('每项都有 label，to 以 / 开头（或标了 external）', () => {
    for (const group of siteMenu) {
      for (const item of group.items) {
        expect(item.label, `${group.group} 里有项缺少 label`).toBeTruthy()
        expect(typeof item.to).toBe('string')
        if (item.external) {
          expect(item.to).not.toMatch(/^https?:/)
          continue
        }
        expect(item.to.startsWith('/'), `${item.label} 的 to 不是站内路径：${item.to}`).toBe(true)
      }
    }
  })

  it('to 不重复', () => {
    const all = siteMenu.flatMap((group) => group.items.map((item) => item.to))
    const dupes = all.filter((to, index) => all.indexOf(to) !== index)
    expect(dupes).toEqual([])
  })

  it('参与组里有 staffOnly 项，也有 needsAuth 项', () => {
    const staffItems = siteMenu.flatMap((group) => group.items).filter((item) => item.staffOnly)
    expect(staffItems.length).toBeGreaterThan(0)
    const authItems = siteMenu.flatMap((group) => group.items).filter((item) => item.needsAuth)
    expect(authItems.length).toBeGreaterThan(0)
    // staffOnly 与 needsAuth 是两种不同的可见性，不应混标在同一个项上。
    expect(staffItems.filter((item) => item.needsAuth)).toEqual([])
  })

  it('资源库 /media 是公开入口，不在 staffOnly 项里', () => {
    const media = siteMenu.flatMap((group) => group.items).find((item) => item.to === '/media')
    expect(media, '/media 不在清单里').toBeTruthy()
    expect(media.staffOnly).toBeFalsy()
    expect(media.needsAuth).toBeFalsy()
  })

  it('原有 footer 的 17 条公开链一条都不少', () => {
    // 迁移自 footer 第一列（17 条 RouterLink + RSS），写死以便整组被删时报警。
    // /search 已从清单移除：它由搜索图标、浮层与 /search 页自身承载，
    // 资源下拉里不再重复一条；因此这里只剩 17 条（18 − /search）。
    const footerPublicLinks = [
      '/articles',
      '/docs',
      '/media',
      '/faq',
      '/reading',
      '/reports',
      '/shouts',
      '/questions',
      '/collections',
      '/timeline',
      '/knowledge-map',
      '/projects',
      '/series',
      '/links',
      '/changelog',
      '/about',
      '/feed.xml'
    ]
    expect(footerPublicLinks.length).toBe(17)
    const allTo = new Set(siteMenu.flatMap((group) => group.items.map((item) => item.to)))
    const missing = footerPublicLinks.filter((to) => !allTo.has(to))
    expect(missing, `siteMenu 丢失了 footer 公开链：\n${missing.join('\n')}`).toEqual([])
  })

  it('/search 不在清单里：搜索图标与浮层是唯一常驻入口', () => {
    const allTo = siteMenu.flatMap((group) => group.items.map((item) => item.to))
    expect(allTo).not.toContain('/search')
  })
})

describe('siteMenu 路由可达性', () => {
  it('每个站内 to 都能匹配到真实路由', () => {
    const dead = []
    for (const group of siteMenu) {
      for (const item of group.items) {
        if (item.external) continue
        if (!matchRoute(item.to)) {
          dead.push(`${item.label} -> ${item.to}`)
        }
      }
    }
    expect(dead, `死链：\n${dead.join('\n')}`).toEqual([])
  })

  it('coreFooter 每项都是站内可达路径且不重复', () => {
    expect(coreFooter.length).toBeGreaterThan(0)
    expect(new Set(coreFooter).size).toBe(coreFooter.length)
    const dead = coreFooter.filter((to) => !to.startsWith('/') || !matchRoute(to))
    expect(dead, `footer 死链：${dead.join(', ')}`).toEqual([])
  })
})

describe('menuLabelOf', () => {
  it('能从清单里取到名称', () => {
    for (const group of siteMenu) {
      for (const item of group.items) {
        expect(menuLabelOf(item.to)).toBe(item.label)
      }
    }
  })

  it('coreFooter 的每一项都取得到名称', () => {
    for (const to of coreFooter) {
      expect(menuLabelOf(to), `${to} 缺少名称`).toBeTruthy()
    }
  })

  it('未知路径返回空串', () => {
    expect(menuLabelOf('/no-such-page')).toBe('')
    expect(menuLabelOf()).toBe('')
  })
})

// 「资源」按钮高亮：头部资源下拉不是 RouterLink，挂不上 vue-router 的 active-class，
// 判定只能由 isResourceRoute 出。这四类路径覆盖了实际的坑：
// ① 资源入口本身与它的子路径要亮；② 主导航五项 / /series 有各自的归属，不能同时亮；
// ③ 账号与创作入口（staffOnly / needsAuth）不是内容浏览，不亮；④ 前缀相同的邻居路径不亮。
describe('isResourceRoute', () => {
  it('资源入口都算资源', () => {
    const resourcePages = [
      '/media',
      '/reading',
      '/faq',
      '/shouts',
      '/questions',
      '/collections',
      '/knowledge-map',
      '/graph',
      '/links',
      '/changelog',
      '/reports'
    ]
    for (const to of resourcePages) {
      expect(isResourceRoute(to), `${to} 没有点亮「资源」`).toBe(true)
    }
    // 清单里筛出来的资源路径应当恰好覆盖这十个（/series 归知识库，
    // /search、/weekly、/color-schemes 归工具）。
    expect(resourcePaths.slice().sort()).toEqual(resourcePages.slice().sort())
  })

  it('子路径归到所属入口（/media/video、/collections/7）', () => {
    expect(isResourceRoute('/media/video')).toBe(true)
    expect(isResourceRoute('/media/image')).toBe(true)
    expect(isResourceRoute('/collections/7')).toBe(true)
    expect(isResourceRoute('/faq/anything')).toBe(true)
  })

  it('主导航五项与 /series 不算资源', () => {
    for (const to of ['/articles', '/docs', '/projects', '/timeline', '/about', '/series', '/docs/12', '/series/3']) {
      expect(isResourceRoute(to), `${to} 不该点亮「资源」`).toBe(false)
    }
  })

  it('账号与创作入口不算资源', () => {
    for (const to of ['/admin', '/me', '/write', '/publish', '/messages', '/ask', '/login', '/u/weijia']) {
      expect(isResourceRoute(to), `${to} 不该点亮「资源」`).toBe(false)
    }
  })

  it('搜索与周报虽在清单里，但有各自入口，不算资源', () => {
    expect(isResourceRoute('/search')).toBe(false)
    expect(isResourceRoute('/weekly')).toBe(false)
    // 配色方案是设计 Token 工具页，同样归「工具」而不是「资源」区。
    expect(isResourceRoute('/color-schemes')).toBe(false)
  })

  it('同前缀的邻居路径与空值不误判', () => {
    expect(isResourceRoute('/mediafoo')).toBe(false)
    expect(isResourceRoute('/faq-x')).toBe(false)
    expect(isResourceRoute('/linksomething')).toBe(false)
    expect(isResourceRoute('')).toBe(false)
    expect(isResourceRoute(null)).toBe(false)
    expect(isResourceRoute(undefined)).toBe(false)
  })

  it('带 query / hash / 尾斜杠也能认出来', () => {
    expect(isResourceRoute('/faq?tag=deploy')).toBe(true)
    expect(isResourceRoute('/media/#top')).toBe(true)
    expect(isResourceRoute('/media/')).toBe(true)
  })
})

describe('resourceCrumbs', () => {
  it('首页 / 资源 / 当前页名，最后一级不带 to', () => {
    expect(resourceCrumbs('/faq')).toEqual([
      { label: '首页', to: '/' },
      { label: '资源' },
      { label: '问答' }
    ])
    expect(resourceCrumbs('/knowledge-map').at(-1)).toEqual({ label: '知识地图' })
  })

  it('子路径回落到入口名', () => {
    expect(resourceCrumbs('/media/video').at(-1)).toEqual({ label: '资源库' })
    expect(resourceCrumbs('/collections/7').at(-1)).toEqual({ label: '策展' })
  })

  it('非资源路径只有前两级，不渲染空末级', () => {
    expect(resourceCrumbs('/articles').map((c) => c.label)).toEqual(['首页', '资源'])
    expect(resourceCrumbs('').map((c) => c.label)).toEqual(['首页', '资源'])
  })
})
