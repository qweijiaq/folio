<script setup>
import SectionHeading from '../components/SectionHeading.vue'
import { computed, onMounted, ref } from 'vue'
import { api } from '../api/client'
import { toastError } from '../stores/toast'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import { usePageMeta } from '../composables/usePageMeta'
import '../styles/pages/site-misc.css'

usePageMeta(() => ({
  title: '项目',
  description: '知微的项目：做过的东西与正在做的事，每个都带着可访问的入口。',
  image: '/api/art/cover.png?seed=projects&kind=site',
  url: '/projects',
  jsonLd: {
    '@context': 'https://schema.org',
    '@type': 'CollectionPage',
    name: '知微 · 项目',
    description: '做过的东西与正在做的事，每个都带着可访问的入口。',
    url: window.location.origin + '/projects'
  }
}))

const projects = ref([])
const loading = ref(true)

// 项目页只做一件事：把人导向作品本身。不分组、不铺封面——
// 代表作在前、归档垫底，其余保持后端次序（featured DESC, sort ASC）。
const ordered = computed(() => {
  const rank = (p) => (p.status === 'archived' ? 2 : p.featured ? 0 : 1)
  return [...projects.value].sort((a, b) => rank(a) - rank(b))
})

function hasLink(project) {
  return Boolean(project.url || project.repoURL)
}

onMounted(async () => {
  try {
    const data = await api.get('/projects')
    projects.value = data.items || []
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
})
</script>

<template>
  <div class="page projects-page">
    <SectionHeading title="项目" seal="造物" motif="geese" />

    <div class="container">
      <p v-if="loading" class="muted loading-line">正在整理项目…</p>
      <EmptyState
        v-else-if="!projects.length"
        icon="layers"
        title="还没有公开的项目"
        description="想先看看别的，可以从文章或文档开始。"
      />

      <div v-else class="compact-list">
        <div v-for="project in ordered" :key="project.id" class="compact-row project-row">
          <span class="project-seal" aria-hidden="true"></span>
          <div class="compact-main">
            <h3>{{ project.title }}</h3>
            <p v-if="project.outcome">{{ project.outcome }}</p>
            <p v-else-if="project.summary">{{ project.summary }}</p>
          </div>
          <span class="compact-meta project-row-links">
            <a
              v-if="project.url"
              class="text-link"
              :href="project.url"
              target="_blank"
              rel="noopener noreferrer"
            >访问 <Icon name="arrowRight" :size="13" /></a>
            <a
              v-if="project.repoURL"
              class="text-link"
              :href="project.repoURL"
              target="_blank"
              rel="noopener noreferrer"
            ><Icon name="github" :size="14" /> 代码</a>
            <span v-if="!hasLink(project)" class="muted">整理中</span>
          </span>
        </div>
      </div>
    </div>
  </div>
</template>
