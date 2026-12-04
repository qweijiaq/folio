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
  it('分组与项都非空', () => {
    expect(siteMenu.length).toBeGreaterThan(0)
    const groups = siteMenu.map((group) => group.group)
    expect(new Set(groups).size).toBe(groups.length)
    for (const group of siteMenu) {
      expect(typeof group.group).toBe('string')
      expect(group.group.length).toBeGreaterThan(0)
      expect(Array.isArray(group.items)).toBe(true)
      expect(group.items.length).toBeGreaterThan(0)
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

  it('至少有一组是 staffOnly（参与类入口整组隐藏）', () => {
    expect(siteMenu.some((group) => group.staffOnly)).toBe(true)
    for (const group of siteMenu.filter((g) => g.staffOnly)) {
      expect(group.items.length).toBeGreaterThan(0)
    }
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
