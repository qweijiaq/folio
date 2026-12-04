import { describe, expect, it } from 'vitest'
import { coreFooter, menuLabelOf, siteMenu } from './siteMenu.js'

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

  it('原有 footer 的 18 条公开链一条都不少', () => {
    // 迁移自 footer 第一列（17 条 RouterLink + RSS），写死以便整组被删时报警。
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
      '/search',
      '/links',
      '/changelog',
      '/about',
      '/feed.xml'
    ]
    expect(footerPublicLinks.length).toBe(18)
    const allTo = new Set(siteMenu.flatMap((group) => group.items.map((item) => item.to)))
    const missing = footerPublicLinks.filter((to) => !allTo.has(to))
    expect(missing, `siteMenu 丢失了 footer 公开链：\n${missing.join('\n')}`).toEqual([])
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
