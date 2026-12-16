import { watchEffect } from 'vue'
import { site } from '../stores/site'


// absolute 将站点内路径转换为绝对地址。
function absolute(value) {
  if (!value) return window.location.origin + window.location.pathname
  return new URL(value, window.location.origin).href
}

// canonicalHref 是纯函数（可在 node 环境单测）：决定这一页写什么 canonical。
// 规则：显式给了 url 就写 url；noindex 且没给 url 的页面（404、登录、后台）
// 一律不写——没有 url 时会回落到当前路径，等于给死链发一张"我是规范地址"的
// 自指 canonical，正是软 404 被搜索引擎固化的原因。其余页面维持原来的
// "回落到当前路径"行为（列表页、关于页等都依赖它）。
export function canonicalHref(meta = {}, fallback = '') {
  if (meta.url) return meta.url
  if (meta.noindex) return ''
  return fallback
}

// setMeta 更新或创建页面的 meta 标签。
function setMeta(attr, key, content) {
  let element = document.head.querySelector(`meta[${attr}="${key}"]`)
  if (!content) {
    if (element) element.remove()
    return
  }
  if (!element) {
    element = document.createElement('meta')
    element.setAttribute(attr, key)
    document.head.appendChild(element)
  }
  element.setAttribute('content', content)
}

// setCanonical 设置页面规范链接。
function setCanonical(href) {
  const existing = document.head.querySelector('link[rel="canonical"]')
  // 空串表示这一页不该有 canonical（404/未登录页）：必须把上一页留下的标签
  // 摘掉，否则 SPA 内跳进死链时会沿用上一个正常页面的规范地址。
  if (!href) {
    if (existing) existing.remove()
    return
  }
  const link = existing || document.createElement('link')
  if (!existing) {
    link.setAttribute('rel', 'canonical')
    document.head.appendChild(link)
  }
  link.setAttribute('href', href)
}

// setJsonLd 注入结构化数据脚本。
function setJsonLd(data) {
  let script = document.getElementById('folio-page-jsonld')
  if (!data) {
    if (script) script.remove()
    return
  }
  if (!script) {
    script = document.createElement('script')
    script.id = 'folio-page-jsonld'
    script.type = 'application/ld+json'
    document.head.appendChild(script)
  }
  script.textContent = JSON.stringify(data)
}

// clearTags 移除页面动态注入的元数据标签。
function clearTags() {
  document.head.querySelectorAll('meta[property="article:tag"]').forEach((element) => element.remove())
}

// usePageMeta 根据页面数据设置标题与分享元数据。
export function usePageMeta(getMeta) {
  watchEffect(() => {
    const meta = getMeta() || {}
    const siteName = site.name || '知微'
    const title = meta.title ? `${meta.title} · ${siteName}` : siteName
    const description = meta.description || site.description || ''
    const url = absolute(meta.url)
    const image = absolute(meta.image || '/api/art/cover.png?seed=folio-site&kind=site')
    const type = meta.type || 'website'
    // noindex 页（404、登录、后台）不写 canonical：绝对地址里没有显式 url 时
    // canonicalHref 返回空串，把标签摘掉。
    const canonical = canonicalHref(meta, url)

    document.title = 'FOLIO'
    setMeta('name', 'description', description)
    setMeta('name', 'robots', meta.noindex ? 'noindex, nofollow' : 'index, follow')
    setMeta('property', 'og:site_name', siteName)
    setMeta('property', 'og:title', title)
    setMeta('property', 'og:description', description)
    setMeta('property', 'og:type', type)
    setMeta('property', 'og:url', url)
    setMeta('property', 'og:image', image)
    setMeta('property', 'og:image:alt', meta.title || siteName)
    setMeta('property', 'og:image:width', '1200')
    setMeta('property', 'og:image:height', '630')
    setMeta('property', 'og:locale', 'zh_CN')
    setMeta('property', 'article:published_time', meta.published || '')
    setMeta('property', 'article:modified_time', meta.modified || '')
    setMeta('property', 'article:section', meta.section || '')
    setMeta('property', 'profile:username', meta.username || '')
    setMeta('name', 'twitter:card', 'summary_large_image')
    setMeta('name', 'twitter:title', title)
    setMeta('name', 'twitter:description', description)
    setMeta('name', 'twitter:image', image)

    clearTags()
    for (const tag of meta.tags || []) {
      const element = document.createElement('meta')
      element.setAttribute('property', 'article:tag')
      element.setAttribute('content', tag)
      document.head.appendChild(element)
    }

    setCanonical(canonical)
    setJsonLd(meta.jsonLd || null)
  })
}
