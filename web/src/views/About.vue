<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { api } from '../api/client'
import { loadHome, site } from '../stores/site'
import Icon from '../components/Icon.vue'
import { shortDate, formatNumber } from '../utils/format'
import { aboutDescription as aboutDescriptionOf } from '../utils/meta'
import { usePageMeta } from '../composables/usePageMeta'
import '../styles/pages/ask.css'

// 关于页是「人」的页面，不是产品说明书：首屏回答这是谁，其次才是做过什么、
// 怎么联系、代表作。功能目录只留作折叠区的开发者视角，默认收起。
const owner = computed(() => site.owner || {})
const ownerName = computed(() => (owner.value.name || '').trim() || site.name)
const ownerBio = computed(() => (owner.value.bio || '').trim())
const avatarSeed = computed(() => ownerName.value || 'owner')

const stats = ref({})
const articles = ref([])
const projects = ref([])
const catalog = ref(null)
const loading = ref(true)

// 回退文案与服务端 seo.go 的 aboutDescription 保持同口径，否则禁 JS 首屏与
// 客户端接管后会出现两种描述。压行与按 rune 截 120 都收在 utils/meta.js，
// 因为 SSR 直出的是「单行、≤120 字」版，客户端不能换成多行超长版。
const aboutDescription = computed(() => aboutDescriptionOf(owner.value, site.name))

usePageMeta(() => ({
  title: '关于',
  description: aboutDescription.value,
  url: '/about',
  jsonLd: {
    '@context': 'https://schema.org',
    '@type': 'AboutPage',
    // name 与服务端一致取站名（seo.go 的 JSON-LD 用 siteMeta 的 name），
    // 关于页讲的是「人」但实体名仍是站点，两端口径不能一个站主名一个站名。
    name: `关于${site.name}`,
    description: aboutDescription.value,
    url: window.location.origin + '/about'
  }
}))

// 时间线只由三处事实拼出：站主填写的开始年份、最早内容的年份、最近更新时间。
// 数据撑不起的节点宁可不写，也不编年份。
const sinceYear = computed(() => {
  const since = Number(owner.value.since) || 0
  if (since > 0) return since
  return Number(stats.value.startYear) || 0
})
const timeline = computed(() => {
  const nodes = []
  if (sinceYear.value) nodes.push({ at: `${sinceYear.value}`, title: '站点上线', note: '把零散的笔记收进一个自己的站点。' })
  if (stats.value.startYear && stats.value.startYear !== sinceYear.value) {
    nodes.push({ at: `${stats.value.startYear}`, title: '第一篇文章', note: '第一份被公开写下来的东西。' })
  }
  if (stats.value.lastUpdated) {
    nodes.push({ at: shortDate(stats.value.lastUpdated), title: '最近更新', note: '还在继续写，也还在继续改。' })
  }
  return nodes
})

// 擅长领域是人工文案：每条都留一个站内可点的证据，访客不需要相信形容词。
const popular = computed(() => articles.value.slice(0, 3))
const strengths = computed(() => {
  const first = popular.value[0]
  return [
    { title: 'Go 后端', note: '一个人写完并维护整个服务端：鉴权、内容、搜索与实时消息。', href: '/projects', label: '看项目' },
    {
      title: '独立产品',
      note: '从想法、原型到上线都由自己推完，习惯在小站上先验证。',
      href: first ? `/articles/${first.id}` : '/projects',
      label: first ? '读一篇' : '看项目'
    },
    { title: '自托管与部署', note: 'Docker、备份、对象存储这些「不上线就不算数」的活。', href: '/docs', label: '翻知识库' },
    { title: '写作与知识整理', note: '文章、文档与双向链接长期积累，不追热点。', href: '/timeline', label: '看时间线' }
  ]
})

const works = computed(() => popular.value)
const projectPicks = computed(() => projects.value.slice(0, 3))

const contacts = computed(() => {
  const items = []
  if (owner.value.email) {
    items.push({ key: 'email', icon: 'message', label: '写邮件', value: owner.value.email, href: `mailto:${owner.value.email}` })
  }
  if (owner.value.github) {
    items.push({ key: 'github', icon: 'github', label: 'GitHub', value: owner.value.github.replace(/^https?:\/\//, ''), href: owner.value.github, external: true })
  }
  if (owner.value.twitter) {
    items.push({ key: 'twitter', icon: 'share', label: 'Twitter', value: owner.value.twitter.replace(/^https?:\/\//, ''), href: owner.value.twitter, external: true })
  }
  // 站内私信始终可用：没有外部联系方式的人也不至于无处可去。
  // 站内落点用 RouterLink（to），外部链接用 <a>（href），走 SPA 不整页刷新。
  items.push({ key: 'message', icon: 'send', label: '站内私信', value: '先登录，再直接发消息', to: `/messages?with=${encodeURIComponent(ownerName.value)}` })
  return items
})

// 页尾 CTA：缺失的配置回退到站内落点，不留死按钮。
const cta = computed(() => {
  const items = []
  if (owner.value.email) {
    items.push({ label: '写封邮件', href: `mailto:${owner.value.email}`, primary: true })
  } else {
    items.push({ label: '站内私信', to: `/messages?with=${encodeURIComponent(ownerName.value)}`, primary: true })
  }
  items.push({ label: '看项目', to: '/projects' })
  items.push({ label: '读精选', href: '#about-works' })
  return items
})

const talkingPoints = ['Go 后端', '独立产品', '自托管']

const stackCategories = computed(() => catalog.value?.categories || [])
const stackCount = computed(() => stackCategories.value.reduce((sum, category) => sum + category.features.length, 0))
const stackEl = ref(null)

// AI 回答里的来源链接会带 /about#<feature-id>：折叠区默认收起时锚点看不到，
// 命中功能 id 就先展开再滚动，否则访客会以为链接坏了。
async function openStackForHash() {
  const id = (window.location.hash || '').replace(/^#/, '')
  if (!id) return
  await nextTick()
  if (!stackEl.value) return
  const target = stackEl.value.querySelector(`#${CSS.escape(id)}`)
  if (!target) return
  stackEl.value.open = true
  await nextTick()
  target.scrollIntoView({ block: 'center' })
}

onMounted(async () => {
  // 同页内再点一次带锚点的来源链接不会重新挂载组件，靠 hashchange 兜住。
  window.addEventListener('hashchange', openStackForHash)
  try {
    const [home, articleList, projectList, featureList] = await Promise.all([
      // 与 App.loadSite 共用同一个 in-flight：直接落地 /about 时只会有一发 /site。
      loadHome(),
      api.get('/docs', { kind: 'article', sort: 'popular', pageSize: 3 }),
      api.get('/projects'),
      api.get('/site/features')
    ])
    stats.value = home.stats || {}
    articles.value = articleList.items || []
    projects.value = projectList.items || []
    catalog.value = featureList.catalog
    // 目录到手后再解锚点：条目 DOM 此刻才存在。
    openStackForHash()
  } catch {
    // 关于页的「人」不依赖接口：任意一块数据缺失时其余部分照常展示。
  } finally {
    loading.value = false
  }
})

onUnmounted(() => window.removeEventListener('hashchange', openStackForHash))
</script>

<template>
  <div class="page about-page">
    <section class="about-hero container">
      <div class="about-person">
        <img
          class="about-avatar"
          :src="`/api/art/avatar.svg?seed=${encodeURIComponent(avatarSeed)}`"
          :alt="`${ownerName} 的头像`"
          width="96"
          height="96"
          loading="lazy"
          decoding="async"
        />
        <div class="about-person-copy">
          <p class="eyebrow">关于 · {{ site.name }}</p>
          <h1>{{ ownerName }}</h1>
          <p v-if="ownerBio" class="about-lede">{{ ownerBio }}</p>
          <p class="about-status">
            <span class="about-status-label">在做的事</span>
            一个人维护 {{ site.name }}：一个把文章、知识库和日常工具放在一起的个人站点。
          </p>
          <p class="about-facts">
            <span v-if="stats.articles">{{ formatNumber(stats.articles) }} 篇文章</span>
            <span v-if="stats.docs">{{ formatNumber(stats.docs) }} 篇文档</span>
            <span v-if="sinceYear">自 {{ sinceYear }} 年起</span>
          </p>
        </div>
      </div>

      <aside class="about-note about-talk">
        <span class="about-note-mark">✳</span>
        <p class="about-talk-title">可以找我聊</p>
        <ul class="about-talk-list">
          <li v-for="topic in talkingPoints" :key="topic">{{ topic }}</li>
        </ul>
        <p class="about-talk-foot">邮件通常在两天内回；具体问题带上链接会更快。</p>
      </aside>
    </section>

    <section class="about-orgs container">
      <article class="about-org">
        <h2>擅长领域</h2>
        <ul class="about-strength-list">
          <li v-for="item in strengths" :key="item.title">
            <strong>{{ item.title }}</strong>
            <p>{{ item.note }}</p>
            <RouterLink class="text-link" :to="item.href">{{ item.label }} <Icon name="arrowRight" :size="13" /></RouterLink>
          </li>
        </ul>
      </article>

      <article class="about-org">
        <h2>时间线</h2>
        <ol class="about-timeline">
          <li v-for="node in timeline" :key="node.title + node.at">
            <span class="about-timeline-at">{{ node.at }}</span>
            <strong>{{ node.title }}</strong>
            <p>{{ node.note }}</p>
          </li>
          <li v-if="timeline.length" class="about-timeline-now">
            <span class="about-timeline-at">至今</span>
            <strong>一直在写</strong>
          </li>
        </ol>
        <p v-if="!timeline.length" class="muted">时间线还没有可写的节点。</p>
      </article>

      <article class="about-org about-contact">
        <h2>联系方式</h2>
        <ul class="about-contact-list">
          <li v-for="item in contacts" :key="item.key">
            <component
              :is="item.to ? 'RouterLink' : 'a'"
              v-bind="item.to ? { to: item.to } : { href: item.href, target: item.external ? '_blank' : undefined, rel: item.external ? 'noopener' : undefined }"
            >
              <Icon :name="item.icon" :size="15" />
              <span class="about-contact-label">{{ item.label }}</span>
              <span class="about-contact-value">{{ item.value }}</span>
            </component>
          </li>
        </ul>
      </article>
    </section>

    <section id="about-works" class="about-works container">
      <header class="about-section-head">
        <h2>精选代表作</h2>
        <RouterLink to="/articles" class="text-link">全部文章 <Icon name="arrowRight" :size="13" /></RouterLink>
      </header>

      <p v-if="loading" class="muted loading-line">正在整理代表作…</p>
      <template v-else>
        <ul v-if="works.length" class="about-work-list">
          <li v-for="article in works" :key="article.id">
            <RouterLink :to="`/articles/${article.id}`" class="about-work">
              <span class="about-work-title">{{ article.title }}</span>
              <span v-if="article.abstract" class="about-work-abstract">{{ article.abstract }}</span>
              <span class="about-work-meta">
                {{ shortDate(article.publishedAt || article.createdAt) }}
                <template v-if="article.viewCount !== undefined"> · {{ formatNumber(article.viewCount) }} 阅读</template>
              </span>
            </RouterLink>
          </li>
        </ul>
        <p v-else class="muted">还没有可推荐的文章。</p>

        <h3 class="about-subhead">在做的东西</h3>
        <ul v-if="projectPicks.length" class="about-project-list">
          <li v-for="project in projectPicks" :key="project.id">
            <a
              class="about-project"
              :href="project.url || project.repoURL || '/projects'"
              :target="project.url || project.repoURL ? '_blank' : undefined"
              :rel="project.url || project.repoURL ? 'noopener' : undefined"
            >
              <strong>{{ project.title }}</strong>
              <span v-if="project.summary">{{ project.summary }}</span>
            </a>
          </li>
        </ul>
        <p v-else class="muted">项目墙还没有公开条目，可以去 <RouterLink to="/projects" class="text-link">项目页</RouterLink> 看看。</p>
      </template>
    </section>

    <section class="about-stack container">
      <details ref="stackEl" class="about-stack-details">
        <summary>
          这个站点怎么搭的
          <span v-if="stackCount" class="about-stack-count">{{ stackCount }} 项公开能力</span>
        </summary>
        <p class="about-stack-intro">
          给开发者视角的清单：前端 Vue 3 + Vite，后端 Go + Gin，同一份 Markdown 进，文章、文档和 AI 问答共用一套索引。
          管理与运维的细节不在这页展开。
        </p>
        <div v-for="category in stackCategories" :key="category.id" class="about-stack-group">
          <h3>{{ category.title }}</h3>
          <p class="about-stack-group-summary">{{ category.summary }}</p>
          <ul>
            <!-- id 保留旧目录锚点（/about#feature-id）：AI 回答里的来源链接仍能落到这里。 -->
            <li v-for="feature in category.features" :id="feature.id" :key="feature.id">
              <strong>{{ feature.title }}</strong>
              <span>{{ feature.summary }}</span>
            </li>
          </ul>
        </div>
      </details>
    </section>

    <section class="about-cta container">
      <p>想继续聊，或者只是想找点东西读？</p>
      <div class="about-cta-actions">
        <component
          v-for="item in cta"
          :is="item.to ? 'RouterLink' : 'a'"
          :key="item.label"
          class="btn"
          :class="item.primary ? 'btn-primary' : 'btn-ghost'"
          v-bind="item.to ? { to: item.to } : { href: item.href }"
        >{{ item.label }}</component>
      </div>
    </section>
  </div>
</template>
