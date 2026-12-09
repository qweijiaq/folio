import { describe, expect, it } from 'vitest'
import { isResourceRoute, menuLabelOf, resourcePaths, siteMenu } from './siteMenu.js'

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

  it('清单里的公开入口一条不少', () => {
    // 精简后只保留高频入口：知识图谱 / 报告 / 变更日志 / 提问箱 已从菜单移除
    // （路由页面仍在，只是不再占用导航位）。写死以便整组被删时报警。
    const footerPublicLinks = [
      '/articles',
      '/docs',
      '/media',
      '/reading',
      '/shouts',
      '/collections',
      '/timeline',
      '/projects',
      '/series',
      '/links',
      '/feed.xml'
    ]
    expect(footerPublicLinks.length).toBe(11)
    const allTo = new Set(siteMenu.flatMap((group) => group.items.map((item) => item.to)))
    const missing = footerPublicLinks.filter((to) => !allTo.has(to))
    expect(missing, `siteMenu 丢失了公开入口：\n${missing.join('\n')}`).toEqual([])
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

})

describe('menuLabelOf', () => {
  it('能从清单里取到名称', () => {
    for (const group of siteMenu) {
      for (const item of group.items) {
        expect(menuLabelOf(item.to)).toBe(item.label)
      }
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
    // 精简后菜单里保留的公开资源页；知识图谱/报告/变更日志/提问箱已隐藏，不再算资源入口。
    const resourcePages = [
      '/media',
      '/reading',
      '/shouts',
      '/collections',
      '/links'
    ]
    for (const to of resourcePages) {
      expect(isResourceRoute(to), `${to} 没有点亮「资源」`).toBe(true)
    }
    // 隐藏的旧入口不再点亮「资源」归属（页面仍在，只是脱离导航语义）。
    for (const to of ['/graph', '/reports', '/changelog', '/questions']) {
      expect(isResourceRoute(to), `${to} 不应再算资源入口`).toBe(false)
    }
    expect(resourcePaths.slice().sort()).toEqual(resourcePages.slice().sort())
  })

  it('子路径归到所属入口（/media/video、/collections/7）', () => {
    expect(isResourceRoute('/media/video')).toBe(true)
    expect(isResourceRoute('/media/image')).toBe(true)
    expect(isResourceRoute('/collections/7')).toBe(true)
    expect(isResourceRoute('/links/anything')).toBe(true)
  })

  it('主导航五项与 /series 不算资源', () => {
    for (const to of ['/articles', '/docs', '/projects', '/timeline', '/series', '/docs/12', '/series/3']) {
      expect(isResourceRoute(to), `${to} 不该点亮「资源」`).toBe(false)
    }
  })

  it('账号与创作入口不算资源', () => {
    for (const to of ['/admin', '/me', '/write', '/publish', '/messages', '/ask', '/login', '/u/weijia']) {
      expect(isResourceRoute(to), `${to} 不该点亮「资源」`).toBe(false)
    }
  })

  it('搜索虽不在清单里，也不算资源', () => {
    expect(isResourceRoute('/search')).toBe(false)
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
    expect(isResourceRoute('/links?tag=deploy')).toBe(true)
    expect(isResourceRoute('/media/#top')).toBe(true)
    expect(isResourceRoute('/media/')).toBe(true)
  })
})

