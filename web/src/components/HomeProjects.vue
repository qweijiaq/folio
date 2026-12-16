<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api/client'
import { toastError } from '../stores/toast'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import '../styles/pages/site-misc.css'

const projects = ref([])
const loading = ref(true)
const failed = ref(false)

// 首页按需加载项目。
// 代表作在前、归档垫底，其余保持后端次序（featured DESC, sort ASC）。
const ordered = computed(() => {
  // rank 返回项目的重要性排序值。
  const rank = (p) => (p.status === 'archived' ? 2 : p.featured ? 0 : 1)
  return [...projects.value].sort((a, b) => rank(a) - rank(b))
})

// hasLink 判断项目是否配置了外部链接。
function hasLink(project) {
  return Boolean(project.url || project.repoURL)
}

onMounted(loadProjects)

async function loadProjects() {
  loading.value = true
  failed.value = false
  try {
    const data = await api.get('/projects')
    projects.value = data.items || []
  } catch (err) {
    failed.value = true
    toastError(err)
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="projects-page">

    <div class="container">
      <h2 class="projects-title">项目</h2>
      <p v-if="loading" class="muted loading-line">正在整理项目…</p>
      <button v-else-if="failed" type="button" class="btn btn-ghost" @click="loadProjects">重新加载项目</button>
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
