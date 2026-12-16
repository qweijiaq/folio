<script setup>
import { useRoute } from 'vue-router'
import { computed, defineAsyncComponent } from 'vue'
import { mergeSite, takeBoot, site } from '../stores/site'
import HomePathArt from '../components/HomePathArt.vue'
import Icon from '../components/Icon.vue'
import { usePageMeta } from '../composables/usePageMeta'

const route = useRoute()
const HomeProjects = defineAsyncComponent(() => import('../components/HomeProjects.vue'))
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
  <div class="page home-page" :class="{ 'from-shell': boot }">
    <section class="hero">
      <div class="hero-inner">
        <p class="hero-kicker">
          <span class="hero-kicker-line" aria-hidden="true"></span>
          <span>{{ site.name || '知微' }} · 文章与手册</span>
        </p>
        <h1 class="hero-title">
          读到的、写下的，<br />
          都留在这里。
        </h1>
        <HomePathArt />
        <div class="hero-actions">
          <RouterLink to="/articles" class="btn btn-primary hero-btn-primary">
            读文章
            <Icon name="arrowRight" :size="16" />
          </RouterLink>
          <RouterLink to="/docs" class="btn btn-ghost">翻手册</RouterLink>
          <RouterLink to="/#projects" class="btn btn-ghost">看项目</RouterLink>
          <a
            v-if="github"
            class="btn btn-ghost hero-github"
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
    <section v-if="route.hash === '#projects'" id="projects" aria-label="项目">
      <HomeProjects />
    </section>
  </div>
</template>
