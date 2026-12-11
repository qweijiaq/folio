<script setup>
import { computed } from 'vue'
import { mergeSite, takeBoot, site } from '../stores/site'
import HomePathArt from '../components/HomePathArt.vue'
import Icon from '../components/Icon.vue'
import { usePageMeta } from '../composables/usePageMeta'
import '../styles/pages/home.css'

// 首页是「门面」而不是内容聚合页：一句标语 + 一幅路径插画 + 三个出口，
// 桌面端一屏不滚动。作者介绍交给文章与项目本身说话。
const boot = takeBoot()
if (boot?.site) mergeSite(boot.site)

const github = computed(() => (site.owner?.github || '').trim())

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
  <div class="page home-page">
    <section class="hero">
      <div class="hero-inner container">
        <p class="hero-kicker">
          <span class="hero-kicker-line" aria-hidden="true"></span>
          <span>{{ site.name || '知微' }} · 思考、笔记与知识库</span>
          <span class="hero-kicker-line" aria-hidden="true"></span>
        </p>
        <h1 class="hero-title">
          把零散的思考<br />
          整理成<span class="hero-accent">可重访</span>的路径。
        </h1>
        <HomePathArt />
        <div class="hero-actions">
          <RouterLink to="/articles" class="btn btn-primary hero-btn-primary">
            开始阅读
            <Icon name="arrowRight" :size="16" />
          </RouterLink>
          <RouterLink to="/docs" class="btn btn-ghost">查看文档</RouterLink>
          <a
            v-if="github"
            class="btn btn-ghost"
            :href="github"
            target="_blank"
            rel="noopener"
          >
            <Icon name="github" :size="15" />
            GitHub
          </a>
        </div>
      </div>
    </section>
  </div>
</template>
