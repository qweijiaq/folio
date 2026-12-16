<script setup>
import { computed, defineAsyncComponent, onMounted, ref } from 'vue'
import { mergeSite, takeBoot, site } from '../stores/site'
import { api } from '../api/client'
import { dateTimeShort, formatNumber, timeAgo } from '../utils/format'
import { usePageMeta } from '../composables/usePageMeta'

const HomeProjects = defineAsyncComponent(() => import('../components/HomeProjects.vue'))
const boot = takeBoot()
if (boot?.site) mergeSite(boot.site)

const articles = ref([])
const docs = ref([])
const loading = ref(true)

const leadArticle = computed(() => articles.value[0] || null)
const recentArticles = computed(() => articles.value.slice(1, 5))

onMounted(async () => {
  loading.value = true
  try {
    const [articleRes, docRes] = await Promise.allSettled([
      api.get('/docs', { kind: 'article', page: 1, pageSize: 5 }),
      api.get('/docs', { kind: 'doc', page: 1, pageSize: 6 })
    ])
    if (articleRes.status === 'fulfilled') articles.value = articleRes.value?.items || []
    if (docRes.status === 'fulfilled') docs.value = docRes.value?.items || []
  } finally {
    loading.value = false
  }
})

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
</script>

<template>
  <div class="page home-page" :class="{ 'from-shell': boot }">
    <div class="container frontpage">
      <div v-if="loading" class="frontpage-loading" aria-busy="true">
        <span class="muted">正在加载内容…</span>
      </div>

      <template v-else>
        <!-- 头版主区：左 8 列头条文章 + 右 4 列近期文章目录 -->
        <section v-if="leadArticle" class="frontpage-top" aria-label="头条与近期文章">
          <RouterLink :to="`/articles/${leadArticle.id}`" class="frontpage-lead">
            <div class="frontpage-lead-meta">
              <span v-if="leadArticle.category">{{ leadArticle.category.name }}</span>
              <span v-else>文章</span>
              <span class="meta-dot">·</span>
              <time
                :datetime="leadArticle.publishedAt || leadArticle.createdAt || undefined"
                :title="dateTimeShort(leadArticle.publishedAt || leadArticle.createdAt) || undefined"
              >
                {{ timeAgo(leadArticle.publishedAt || leadArticle.createdAt) }}
              </time>
              <template v-if="leadArticle.viewCount">
                <span class="meta-dot">·</span>
                <span>{{ formatNumber(leadArticle.viewCount) }} 阅读</span>
              </template>
            </div>
            <h1 class="frontpage-lead-title">{{ leadArticle.title }}</h1>
            <p v-if="leadArticle.abstract" class="frontpage-lead-abstract">{{ leadArticle.abstract }}</p>
            <span class="frontpage-lead-more">阅读全文 →</span>
          </RouterLink>

          <aside class="frontpage-rail" aria-label="近期文章">
            <div class="frontpage-rail-head">
              <h2>近期文章</h2>
              <RouterLink to="/articles" class="text-link">全部 →</RouterLink>
            </div>
            <div v-if="recentArticles.length" class="frontpage-rail-list">
              <RouterLink
                v-for="item in recentArticles"
                :key="item.id"
                :to="`/articles/${item.id}`"
                class="frontpage-rail-item"
              >
                <div class="rail-item-meta">
                  <span>{{ item.category?.name || '文章' }}</span>
                  <time
                    :datetime="item.publishedAt || item.createdAt || undefined"
                    :title="dateTimeShort(item.publishedAt || item.createdAt) || undefined"
                  >
                    {{ timeAgo(item.publishedAt || item.createdAt) }}
                  </time>
                </div>
                <h3 class="rail-item-title">{{ item.title }}</h3>
                <p v-if="item.abstract" class="rail-item-abstract">{{ item.abstract }}</p>
              </RouterLink>
            </div>
            <div v-else class="frontpage-rail-empty muted">
              更多文章整理中
            </div>
          </aside>
        </section>

        <!-- 知识库区：2px 实黑章节线 + 50px 留白 + 3 列 1px 栏线网格 -->
        <section v-if="docs.length" class="frontpage-section" aria-label="知识库">
          <div class="frontpage-section-head">
            <h2>知识库</h2>
            <RouterLink to="/docs" class="text-link">全部 →</RouterLink>
          </div>
          <div class="frontpage-docs-grid">
            <RouterLink
              v-for="doc in docs"
              :key="doc.id"
              :to="`/docs/${doc.id}`"
              class="frontpage-doc-cell"
            >
              <div class="doc-cell-meta">
                <span>{{ doc.category?.name || '手册' }}</span>
                <time
                  :datetime="doc.publishedAt || doc.createdAt || undefined"
                  :title="dateTimeShort(doc.publishedAt || doc.createdAt) || undefined"
                >
                  {{ timeAgo(doc.publishedAt || doc.createdAt) }}
                </time>
              </div>
              <h3 class="doc-cell-title">{{ doc.title }}</h3>
              <p v-if="doc.abstract" class="doc-cell-abstract">{{ doc.abstract }}</p>
            </RouterLink>
          </div>
        </section>

        <section v-if="!leadArticle && !docs.length" class="frontpage-empty">
          <p class="muted">暂无已发布内容。</p>
          <div class="frontpage-empty-actions">
            <RouterLink to="/articles" class="btn btn-primary">文章</RouterLink>
            <RouterLink to="/docs" class="btn btn-ghost">知识库</RouterLink>
          </div>
        </section>
      </template>
    </div>

    <section id="projects" class="frontpage-projects" aria-label="项目">
      <HomeProjects />
    </section>
  </div>
</template>
