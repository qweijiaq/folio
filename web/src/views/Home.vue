<script setup>
import { computed, nextTick, onMounted, ref } from 'vue'
import { auth } from '../stores/auth'
import { mergeSite, loadHome, takeBoot, site } from '../stores/site'
import CoverImage from '../components/CoverImage.vue'
import DocCard from '../components/DocCard.vue'
import DocCardSkeleton from '../components/DocCardSkeleton.vue'
import TagPill from '../components/TagPill.vue'
import UserAvatar from '../components/UserAvatar.vue'
import Icon from '../components/Icon.vue'
import RoughAccent from '../components/RoughAccent.vue'
import { shortDate, formatNumber, timeAgo } from '../utils/format'
import { dedupeRecent } from '../utils/home'
import { usePageMeta } from '../composables/usePageMeta'
import { useReveal } from '../composables/useReveal'
import '../styles/pages/home.css'

const data = ref(null)
const loading = ref(true)
const staff = computed(() => ['super_admin', 'admin'].includes(auth.user?.role))

// 身份层：首屏第一眼要回答「这是谁」。owner 来自 site.owner 对象。
// 旧版把 bio 当整行的成立条件，没写 bio 就整块消失——首访看到的只是口号，
// 不知道作者是谁。现在只要配了站主名就显示身份行，bio 作为可选补充；
// 名字与 bio 都空（极少见）才整行隐藏，不硬造身份。
const owner = computed(() => site.owner || {})
const identityText = computed(() => {
  const name = (owner.value.name || '').trim()
  const bio = (owner.value.bio || '').trim()
  if (name && bio) return `${name} · ${bio}`
  if (name) return name
  return bio
})
const identityLinks = computed(() => {
  const links = []
  if (owner.value.github) links.push({ href: owner.value.github, label: 'GitHub', icon: 'github', external: true })
  if (owner.value.email) links.push({ href: `mailto:${owner.value.email}`, label: '邮箱', icon: 'message', external: false })
  return links
})
// 首页标签墙只放计数前 12 个：全量几十个标签里大量只有 1 篇，
// 铺满侧栏既占位置又几乎没有导航价值，更多的去搜索页看。
const homeTags = computed(() =>
  [...(data.value?.tags || [])].sort((a, b) => (b.count || 0) - (a.count || 0)).slice(0, 12)
)

// 阅读时长由 homeData 在装载时算好（runeLen/400），列表页的 DocCard 没有正文可用。
const featureMinutes = computed(() => data.value?.featured?.readingMinutes || 0)

// Mock 模式启动耗时：仅演示模式且为正数才显示，正式站 site.demoBootSeconds 恒为 0。
// 文案明说「从命令到可用」，不含前端构建，不夸大成完整启动时间。
const demoBootSeconds = computed(() => {
  const value = Number(site.demoBootSeconds) || 0
  return value > 0 ? value : 0
})

// 后端允许 curated 与 recent 重叠（小站后端排除会把推荐层吞掉），
// 这里在渲染前剔除已在「推荐先读」里出现的条目，保证同一篇不在两层重复。
// featured 置顶卡也要排除：它在首屏上方已经出现过一次。
const homeProjects = computed(() => data.value?.projects || [])

const recentDocs = computed(() => dedupeRecent(data.value?.recent, data.value?.curated, data.value?.featured?.id))

// 模块入场：只作用于首页各 section（模板带 .reveal）。隐藏态由 html.js-ready 前缀
// 控制，所以 SSR 壳与禁 JS 访问不依赖这里；数据晚到的分支需要 refresh 补扫一次。
const reveal = useReveal()

// 首屏由 Go 直出并注入引导数据：命中即直接渲染，不再打 /site，也不闪骨架。
// 引导数据只取一次——离开首页再回来时站内数据可能已变，交给 fetch 兜底刷新。
const boot = takeBoot()
if (boot?.home) {
  data.value = boot.home
  loading.value = false
}
if (boot?.site) mergeSite(boot.site)

usePageMeta(() => ({
  title: '',
  description: site.description,
  url: '/',
  jsonLd: {
    '@context': 'https://schema.org',
    '@type': 'WebSite',
    name: site.name,
    description: site.description,
    url: window.location.origin + '/',
    potentialAction: {
      '@type': 'SearchAction',
      target: window.location.origin + '/search?q={search_term_string}',
      'query-input': 'required name=search_term_string'
    }
  }
}))

// SPA 回访（无 boot）在 setup 阶段就发起请求，早于首帧与 CTA 渲染，
// 保证「数据未到 → 显示 CTA」之间不会有空窗；首访命中 boot 则完全不发。
const homeRequest = boot?.home ? null : loadHome({ fresh: true })
onMounted(async () => {
  if (boot?.home) return
  try {
    data.value = await homeRequest
  } catch {
    /* 首页在接口不可用时仍展示静态文案 */
  } finally {
    loading.value = false
    // 骨架切换成真实模块后这些 section 才进入 DOM，补扫一次让它们参与入场。
    nextTick(() => reveal.refresh())
  }
})
</script>

<template>
  <div class="page home-page">
    <section class="hero container">
      <div class="hero-copy">
        <p class="eyebrow">一个人的知识花园</p>
        <div v-if="identityText" class="hero-identity">
          <span class="hero-identity-text">{{ identityText }}</span>
          <a
            v-for="link in identityLinks"
            :key="link.label"
            class="hero-identity-link"
            :href="link.href"
            :target="link.external ? '_blank' : undefined"
            :rel="link.external ? 'noopener' : undefined"
          >
            <Icon :name="link.icon" :size="13" />
            {{ link.label }}
          </a>
        </div>
        <h1>
          把零散的思考<br />
          整理成<span class="hero-accent">可重访<RoughAccent variant="underline" class="hero-underline" /></span>的路径。
        </h1>
        <p class="hero-lede">{{ site.description }}</p>
        <div class="hero-actions">
          <RouterLink to="/articles" class="btn btn-primary">
            开始阅读
            <Icon name="arrowRight" :size="16" />
          </RouterLink>
          <RouterLink to="/docs" class="btn btn-ghost">探索知识库</RouterLink>
          <RouterLink to="/projects" class="btn btn-ghost">项目</RouterLink>
        </div>
        <dl class="hero-stats">
          <div>
            <dt>文章</dt>
            <dd>{{ data?.stats?.articles ?? '—' }}</dd>
          </div>
          <div>
            <dt>文档</dt>
            <dd>{{ data?.stats?.docs ?? '—' }}</dd>
          </div>
          <div>
            <dt>阅读</dt>
            <dd>{{ data?.stats?.views ? formatNumber(data.stats.views) : '—' }}</dd>
          </div>
          <div>
            <dt>开始于</dt>
            <dd>{{ data?.stats?.startYear ?? '—' }}</dd>
          </div>
        </dl>
        <p v-if="data?.stats?.lastUpdated" class="hero-updated">最近更新 {{ timeAgo(data.stats.lastUpdated) }}</p>
        <p v-if="demoBootSeconds" class="hero-boot">
          本次从命令到可用：{{ demoBootSeconds }} 秒
          <span class="hero-boot-note">（Mock 模式，不含前端构建）</span>
        </p>
      </div>

      <!-- 手机端（≤900）用 flex order 把这张卡提到 h1 之后、stats 之前；
           DOM 顺序保持与 SSR 壳一致，避免水合分叉。 -->
      <div v-if="loading" class="hero-feature hero-feature--skeleton" aria-hidden="true">
        <div class="skeleton-cover"></div>
        <div class="hero-feature-body">
          <span class="skeleton-line skeleton-line--kicker"></span>
          <span class="skeleton-line skeleton-line--title"></span>
          <span class="skeleton-line"></span>
          <span class="skeleton-line skeleton-line--short"></span>
          <span class="skeleton-line skeleton-line--meta"></span>
        </div>
      </div>

      <RouterLink v-else-if="data?.featured" :to="`/articles/${data.featured.id}`" class="hero-feature">
        <div class="hero-feature-cover">
          <CoverImage :doc="data.featured" />
        </div>
        <div class="hero-feature-body">
          <span class="hero-feature-kicker">
            <Icon name="star" :size="13" />
            置顶文章
          </span>
          <h2>{{ data.featured.title }}</h2>
          <p>{{ data.featured.abstract }}</p>
          <div class="hero-feature-meta">
            <UserAvatar :username="data.featured.author.username" :nickname="data.featured.author.nickname" :size="24" />
            <span>{{ data.featured.author.nickname }}</span>
            <span class="meta-dot">·</span>
            <span>{{ shortDate(data.featured.publishedAt || data.featured.createdAt) }}</span>
            <span class="meta-dot">·</span>
            <span>{{ formatNumber(data.featured.viewCount) }} 阅读</span>
            <template v-if="featureMinutes">
              <span class="meta-dot">·</span>
              <span>{{ featureMinutes }} 分钟</span>
            </template>
          </div>
        </div>
      </RouterLink>

      <div v-else class="hero-feature hero-feature--empty">
        <Icon name="feather" :size="28" />
        <p v-if="staff">还没有文章。<RouterLink to="/write">写下第一篇</RouterLink>，让这里开始生长。</p>
        <p v-else>还没有文章。文章会出现在这里。</p>
      </div>
    </section>

    <section v-if="loading" class="section container">
      <div class="doc-grid">
        <DocCardSkeleton v-for="i in 3" :key="i" />
      </div>
    </section>

    <template v-else>
      <!-- 精选层：三篇推荐先读，每篇带一句推荐理由（摘要前 60 字，无摘要用标签拼接）。 -->
      <section v-if="data?.curated?.length" class="section container reveal">
        <header class="section-head">
          <div>
            <span class="eyebrow">从这里开始</span>
            <h2>推荐先读</h2>
          </div>
          <RouterLink to="/articles" class="text-link">全部文章 <Icon name="arrowRight" :size="15" /></RouterLink>
        </header>
        <div class="curated-list">
          <RouterLink v-for="doc in data.curated" :key="doc.id" :to="`/articles/${doc.id}`" class="curated-item">
            <div class="curated-main">
              <h3>{{ doc.title }}</h3>
              <p v-if="doc.reason" class="curated-reason">{{ doc.reason }}</p>
            </div>
            <div class="curated-meta">
              <span v-if="doc.pinned" class="curated-badge"><Icon name="star" :size="12" /> 置顶</span>
              <span>{{ shortDate(doc.publishedAt || doc.createdAt) }}</span>
              <span class="meta-dot">·</span>
              <span>{{ formatNumber(doc.viewCount) }} 阅读</span>
              <template v-if="doc.readingMinutes">
                <span class="meta-dot">·</span>
                <span>{{ doc.readingMinutes }} 分钟</span>
              </template>
            </div>
          </RouterLink>
        </div>
      </section>

      <!-- 项目层：后端 homeData.projects 取公开项目的前 4 条（代表作优先）。
           没有项目时整块不渲染，首页不留空标题。 -->
      <section v-if="homeProjects.length" class="section container home-projects reveal">
        <header class="section-head">
          <div>
            <span class="eyebrow">在做的事</span>
            <h2>项目</h2>
          </div>
          <RouterLink to="/projects" class="text-link">全部项目 <Icon name="arrowRight" :size="15" /></RouterLink>
        </header>
        <div class="home-project-grid">
          <RouterLink v-for="project in homeProjects" :key="project.id" to="/projects" class="home-project-card">
            <h3>{{ project.title }}</h3>
            <p v-if="project.outcome">{{ project.outcome }}</p>
            <p v-else-if="project.summary">{{ project.summary }}</p>
            <div v-if="project.tags?.length" class="home-project-tags">
              <span v-for="tag in project.tags.slice(0, 3)" :key="tag">#{{ tag }}</span>
            </div>
            <span class="home-project-meta">
              <template v-if="project.role || project.period">
                {{ [project.role, project.period].filter(Boolean).join(' · ') }}
              </template>
              <span v-if="!project.url && !project.repoURL" class="home-project-badge">整理中</span>
            </span>
          </RouterLink>
        </div>
      </section>

      <section v-if="recentDocs.length" class="section container reveal">
        <header class="section-head">
          <div>
            <span class="eyebrow">最近</span>
            <h2>最近文章</h2>
          </div>
          <RouterLink to="/articles" class="text-link">全部文章 <Icon name="arrowRight" :size="15" /></RouterLink>
        </header>
        <div class="doc-grid">
          <DocCard v-for="doc in recentDocs" :key="doc.id" :doc="doc" />
        </div>
      </section>

      <section class="section container home-split reveal">
        <div>
          <header class="section-head">
            <div>
              <span class="eyebrow">知识库</span>
              <h2>可以查阅的文档</h2>
            </div>
            <RouterLink to="/docs" class="text-link">进入知识库 <Icon name="arrowRight" :size="15" /></RouterLink>
          </header>
          <div class="compact-list">
            <RouterLink v-for="doc in data?.docs || []" :key="doc.id" :to="`/docs/${doc.id}`" class="compact-row">
              <span class="compact-icon" aria-hidden="true"><Icon name="book" :size="15" /></span>
              <div class="compact-main">
                <h3>{{ doc.title }}</h3>
                <p>{{ doc.abstract }}</p>
              </div>
              <span class="compact-meta">{{ formatNumber(doc.viewCount) }} 阅读</span>
            </RouterLink>
            <p v-if="!data?.docs?.length" class="muted">知识库还在整理中。</p>
          </div>
        </div>

        <aside class="home-aside">
          <div class="aside-card">
            <h3>标签</h3>
            <div class="tag-cloud">
              <TagPill v-for="tag in homeTags" :key="tag.name" :name="tag.name" :count="tag.count" />
            </div>
            <RouterLink v-if="(data?.tags || []).length > homeTags.length" to="/search" class="text-link home-tags-more">
              全部 {{ data.tags.length }} 个标签
            </RouterLink>
          </div>
        </aside>
      </section>

      <!-- CTA 收尾：把「想进一步了解我」的三个出口放在一屏之内。 -->
      <section v-if="!loading" class="container home-cta reveal">
        <RoughAccent variant="squiggle" class="quote-squiggle" />
        <blockquote>统一不是让所有东西长得一样，而是让所有东西看起来像来自同一个地方。</blockquote>
        <span>— 摘自《一张好的封面，为什么不需要设计》</span>
        <div class="home-cta-links">
          <RouterLink to="/about" class="btn btn-ghost">关于这个站</RouterLink>
          <a v-if="owner.email" class="btn btn-ghost" :href="`mailto:${owner.email}`">
            <Icon name="message" :size="15" />
            写封邮件
          </a>
          <a class="btn btn-ghost" href="/feed.xml">
            <Icon name="send" :size="15" />
            订阅 RSS
          </a>
        </div>
      </section>
    </template>
  </div>
</template>
