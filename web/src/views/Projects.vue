<script setup>
import { computed, onMounted, ref } from 'vue'
import { api } from '../api/client'
import { toastError } from '../stores/toast'
import EmptyState from '../components/EmptyState.vue'
import Icon from '../components/Icon.vue'
import { usePageMeta } from '../composables/usePageMeta'
import '../styles/pages/site-misc.css'

usePageMeta(() => ({
  title: '项目',
  description: '知微的项目墙：做过的东西、正在做的事，以及可以继续访问的入口。',
  image: '/api/art/cover.png?seed=projects&kind=site',
  url: '/projects',
  jsonLd: {
    '@context': 'https://schema.org',
    '@type': 'CollectionPage',
    name: '知微 · 项目墙',
    description: '做过的东西、正在做的事，以及可以继续访问的入口。',
    url: window.location.origin + '/projects'
  }
}))

const projects = ref([])
const loading = ref(true)

// 分组按「访客想知道什么」排序：代表作 → 在做 → 归档。
// 每组内部保持后端次序（featured DESC, sort ASC），分组只是重新切段，不重排。
const groups = computed(() => {
  const buckets = { featured: [], active: [], archived: [] }
  for (const project of projects.value) {
    if (project.status === 'archived') buckets.archived.push(project)
    else if (project.featured) buckets.featured.push(project)
    else buckets.active.push(project)
  }
  // 代表作如果同时是归档状态，仍按归档展示；上面已优先处理 archived。
  const sections = [
    {
      key: 'featured',
      eyebrow: '代表作',
      title: '最能说明问题的几个',
      items: buckets.featured
    },
    {
      key: 'active',
      eyebrow: '在做',
      title: '正在发生的事',
      items: buckets.active
    },
    {
      key: 'archived',
      eyebrow: '归档',
      title: '已经收尾的',
      items: buckets.archived
    }
  ]
  return sections.filter((section) => section.items.length)
})

function projectIndex(index) {
  return String(index + 1).padStart(2, '0')
}

// 无链项目排在每组末位：卡片最下面那句「整理中」不该夹在有入口的卡片中间。
function sortedItems(items) {
  return [...items].sort((a, b) => hasLink(a) === hasLink(b) ? 0 : hasLink(a) ? -1 : 1)
}

function hasLink(project) {
  return Boolean(project.url || project.repoURL)
}

function metaLine(project) {
  return [project.role, project.period].filter(Boolean).join(' · ')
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
    <header class="page-hero container">
      <span class="eyebrow">项目 · 作品</span>
      <h1>做过的东西，正在做的事</h1>
      <p class="page-lede">
        这些项目共同说明我会什么：一部分已经稳定运行，一部分还在慢慢长大。
        每张卡片尽量写清我负责的部分和它带来的结果，也留一个可以继续走下去的入口。
      </p>
    </header>

    <div class="container">
      <p v-if="loading" class="muted loading-line">正在整理项目…</p>
      <EmptyState
        v-else-if="!projects.length"
        icon="layers"
        title="项目还在整理中"
        description="这里会陆续放上做过的项目。想先看看别的，可以从文章或文档开始。"
      />

      <template v-else>
        <section
          v-for="section in groups"
          :key="section.key"
          class="project-section"
          :class="`project-section--${section.key}`"
        >
          <header class="project-section-head">
            <span class="eyebrow">{{ section.eyebrow }}</span>
            <h2>{{ section.title }}</h2>
          </header>

          <div class="project-grid">
            <article
              v-for="(project, index) in sortedItems(section.items)"
              :key="project.id"
              class="project-card"
              :class="{ 'project-card--shelved': !hasLink(project) }"
            >
              <div class="project-cover">
                <img
                  v-if="project.coverURL"
                  :src="project.coverURL"
                  :alt="`${project.title} 封面`"
                  loading="lazy"
                />
                <div v-else class="project-fallback">
                  <span class="project-index">{{ projectIndex(index) }}</span>
                  <span class="project-cover-line" />
                  <span class="project-cover-note">{{ project.tags?.slice(0, 3).join(' · ') || 'PROJECT' }}</span>
                </div>
              </div>

              <div class="project-body">
                <header class="project-head">
                  <h3>{{ project.title }}</h3>
                  <span class="project-number">{{ projectIndex(index) }}</span>
                </header>

                <p v-if="project.outcome" class="project-outcome">{{ project.outcome }}</p>

                <div v-if="project.tags?.length" class="project-tags">
                  <span v-for="tag in project.tags" :key="tag">#{{ tag }}</span>
                </div>

                <p v-if="metaLine(project)" class="project-meta-line">{{ metaLine(project) }}</p>

                <details v-if="project.summary" class="project-details">
                  <summary>展开说明</summary>
                  <p>{{ project.summary }}</p>
                </details>

                <footer class="project-links">
                  <a
                    v-if="project.url"
                    class="btn btn-primary btn-sm"
                    :href="project.url"
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    访问项目
                    <Icon name="arrowRight" :size="14" />
                  </a>
                  <a
                    v-if="project.repoURL"
                    class="btn btn-ghost btn-sm"
                    :href="project.repoURL"
                    target="_blank"
                    rel="noopener noreferrer"
                  >
                    <Icon name="github" :size="15" />
                    GitHub
                  </a>
                  <span v-if="!hasLink(project)" class="project-badge">整理中</span>
                </footer>
              </div>
            </article>
          </div>
        </section>
      </template>
    </div>
  </div>
</template>
