<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { api } from '../api/client'
import { loadHome, site } from '../stores/site'
import { auth } from '../stores/auth'
import Icon from '../components/Icon.vue'
import SketchLink from '../components/SketchLink.vue'
import { shortDate, formatNumber } from '../utils/format'
import { aboutDescription as aboutDescriptionOf } from '../utils/meta'
import { usePageMeta } from '../composables/usePageMeta'
import { contentItems, engineeringItems, siteMetrics } from '../data/siteMetrics'
import ContributionHeatmap from '../components/ContributionHeatmap.vue'
import SystemStatus from '../components/SystemStatus.vue'
import ImplDrawer from '../components/ImplDrawer.vue'
import '../styles/pages/ask.css'
import '../styles/pages/heatmap.css'

// 关于页是「人」的页面，不是产品说明书：首屏回答这是谁，其次才是做过什么、
// 怎么联系、代表作。功能目录只留作折叠区的开发者视角，默认收起。
const owner = computed(() => site.owner || {})
// 与 App.vue 同一口径（super_admin / admin）：折叠区里的「代码考古 / 构建地图」
// 两个入口的路由都有 staff 守卫，访客看到就是死链。
const staff = computed(() => ['super_admin', 'admin'].includes(auth.user?.role))
const ownerName = computed(() => (owner.value.name || '').trim() || site.name)
const ownerBio = computed(() => (owner.value.bio || '').trim())
const avatarSeed = computed(() => ownerName.value || 'owner')

// about 是「关于我」强化区（/api/site 的 site.about）。每块自己判空：
// 作者没写就整块不渲染，空标题和空列表比缺失更难看。切片可能来自旧库的 null，
// 统一用数组兜底，模板块里不再写 ?. 与 length 判断的混搭。
const about = computed(() => site.about || {})
const aboutStatus = computed(() => (about.value.status || '').trim())
// 首屏状态行：没有作者自述就回落到这句中性的站点说明（不是「在做的事」的编造）。
const statusText = computed(
  () => aboutStatus.value || `一个人维护 ${site.name}：一个把文章、知识库和日常工具放在一起的个人站点。`
)
// 长介绍按空行分段：作者在后台敲两下回车就是新段落，前导/尾随空行不算段。
const introParagraphs = computed(() =>
  (about.value.intro || '')
    .split(/\n\s*\n/)
    .map((item) => item.trim())
    .filter(Boolean)
)
const qaItems = computed(() =>
  (about.value.qa || []).filter((item) => (item?.question || '').trim() || (item?.answer || '').trim())
)
const manualMilestones = computed(() =>
  (about.value.milestones || []).filter((item) => (item?.at || '').trim() || (item?.title || '').trim())
)
const nowItems = computed(() => (about.value.now?.items || []).filter((item) => String(item || '').trim()))
const nowUpdated = computed(() => (about.value.now?.updated || '').trim())

const stats = ref({})
const articles = ref([])
const projects = ref([])
const catalog = ref(null)
const loading = ref(true)

// 性能卡：内容侧取本次 /site 的 stats（数字为 0 时不写），工程侧取实测常量。
// 放在 stats 声明之后，避免「先引用后声明」的阅读顺序问题。
const metricsContent = computed(() => contentItems(stats.value))
const metricsEngineering = computed(() => engineeringItems(siteMetrics))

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

// 时间线渲染口径：作者手填的里程碑一旦存在就以它为准（人工节点比自动推断的
// 「站点上线 / 第一篇文章」更准确），自动节点整组让位；里程碑清空时回退自动。
// 「至今」尾节点不在这两个数组里——模板里只要节点非空就追加，表示故事还在继续。
const timelineNodes = computed(() => (manualMilestones.value.length ? manualMilestones.value : timeline.value))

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
// 功能解剖抽屉：存当前展示的 feature 对象，null 时不渲染（不进 SSR 首屏）。
const implFeature = ref(null)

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
            {{ statusText }}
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

    <!-- 长介绍：后台按空行分段，这里逐段成 <p>；一段都没有就整块不渲染。 -->
    <section v-if="introParagraphs.length" class="about-intro container">
      <div class="about-intro-body">
        <p v-for="(paragraph, index) in introParagraphs" :key="index">{{ paragraph }}</p>
      </div>
    </section>

    <!-- 问答：问答区放在三栏之前，访客先听「作者怎么解释自己」，再看结构化事实。 -->
    <section v-if="qaItems.length" class="about-qa container">
      <header class="about-section-head">
        <h2>几个常被问到的问题</h2>
        <span class="about-section-note">{{ qaItems.length }} 问</span>
      </header>
      <dl class="about-qa-list">
        <div v-for="(item, index) in qaItems" :key="index" class="about-qa-item">
          <dt v-if="item.question">{{ item.question }}</dt>
          <dd>
            <p v-if="item.answer">{{ item.answer }}</p>
            <!-- link 已由后端清洗成 "/" 开头的站内路径，直接当 RouterLink 的 to 用。 -->
            <RouterLink v-if="item.link" class="text-link" :to="item.link">
              {{ item.link }} <Icon name="arrowRight" :size="13" />
            </RouterLink>
          </dd>
        </div>
      </dl>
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
        <!-- timelineNodes：作者填了里程碑就用里程碑，没填回退自动推断的节点。
             「至今」是尾节点而不是数据：只要前面有节点就表示故事还在继续。 -->
        <ol class="about-timeline about-milestones">
          <li v-for="node in timelineNodes" :key="node.title + node.at">
            <span class="about-timeline-at">{{ node.at }}</span>
            <strong>{{ node.title }}</strong>
            <p v-if="node.note">{{ node.note }}</p>
          </li>
          <li v-if="timelineNodes.length" class="about-timeline-now">
            <span class="about-timeline-at">至今</span>
            <strong>一直在写</strong>
          </li>
        </ol>
        <p v-if="!timelineNodes.length" class="muted">时间线还没有可写的节点。</p>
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
        <SketchLink :to="{ path: '/articles' }">全部文章 <Icon name="arrowRight" :size="13" /></SketchLink>      </header>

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

    <!-- /now 卡：作者没写就整块消失（连标题都不留），不渲染空壳 -->
    <section v-if="nowItems.length" class="about-now container">
      <header class="about-section-head">
        <h2>此刻在做</h2>
        <span v-if="nowUpdated" class="about-section-note">更新于 {{ nowUpdated }}</span>
      </header>
      <ul class="about-now-list">
        <li v-for="(item, index) in nowItems" :key="index">{{ item }}</li>
      </ul>
    </section>

    <!-- 本站性能卡：常驻。内容统计随内容变，工程指标是实测常量（见 data/siteMetrics.js） -->
    <section class="about-metrics container">
      <div class="about-metrics-card">
        <header class="about-metrics-head">
          <div>
            <p class="eyebrow">这个站本身</p>
            <h2>自己的作品，也要经得起量</h2>
          </div>
          <span class="about-metrics-stamp">实测 {{ siteMetrics.measuredAt }}</span>
        </header>

        <dl class="about-metrics-grid">
          <div v-for="item in metricsEngineering" :key="item.key" class="about-metric">
            <dt>{{ item.label }}</dt>
            <dd>{{ item.value }}</dd>
            <p class="about-metric-note">{{ item.note }}</p>
          </div>
        </dl>

        <p v-if="metricsContent.length" class="about-metrics-content">
          <span class="about-metrics-content-label">站内现有</span>
          <span v-for="item in metricsContent" :key="item.key" class="about-metrics-content-item">
            {{ item.label }} {{ item.value }}
          </span>
        </p>
        <p class="about-metrics-foot">
          数字不会自己更新：每次改完站都会重新量一遍，再改掉上面的日期。量法写在
          <RouterLink to="/articles" class="text-link">文章里</RouterLink>。
        </p>
      </div>
    </section>

    <!-- 提交节奏：构建期从 git log 生成，运行时只读 JSON；镜像无 .git 时整块降级。 -->
    <section class="about-heatmap container">
      <ContributionHeatmap />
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
              <!-- 只有带 impl 的条目才有「看实现」：空 impl 不渲染按钮，不拿空壳糊弄。 -->
              <button
                v-if="feature.impl"
                type="button"
                class="about-impl-btn"
                @click="implFeature = feature"
              >
                看实现
              </button>
            </li>
          </ul>
        </div>
        <!-- 两个入口都只有 staff 能进（守卫会把人弹回），访客点进去等于撞墙：
             这里按身份条件渲染，而不是渲染出来再写一句「仅管理员可见」。 -->
        <p v-if="staff" class="about-stack-deeper">
          看实现细节：
          <RouterLink to="/code-history" class="text-link">代码考古</RouterLink>
          ·
          <RouterLink to="/build-map" class="text-link">构建地图</RouterLink>
          <span class="muted">（仅管理员可见）</span>
        </p>

        <!-- 系统自检：服务/数据库/缓存/存储四项，只读公开聚合状态。 -->
        <div class="about-status-panel">
          <h3>系统自检</h3>
          <p class="about-stack-group-summary">这个站跑在哪、健不健康，点开自己看。</p>
          <SystemStatus />
        </div>
      </details>
    </section>

    <ImplDrawer v-if="implFeature" :feature="implFeature" @close="implFeature = null" />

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
