<script setup>
import { computed, onMounted, ref } from 'vue'
import { usePageMeta } from '../composables/usePageMeta'
import { site } from '../stores/site'
import EmptyState from '../components/EmptyState.vue'
import '../styles/pages/showcase-tools.css'

// 代码考古：选三个有代表性的文件，把它们从初版到现在的提交画成时间线。
// 数据来自构建期脚本（运行时绝不跑 git）；无 .git 的镜像构建会得到空数组，显示降级文案。
usePageMeta(() => ({ title: '代码考古', description: '三个代表文件的提交演进，构建时从 git 历史生成。', noindex: true }))

const data = ref(null)
const error = ref('')

onMounted(async () => {
  try {
    const res = await fetch('/code-history.json', { cache: 'no-store' })
    if (!res.ok) throw new Error('missing')
    data.value = await res.json()
  } catch {
    error.value = '没有找到代码历史数据。先在本机跑一次 npm run build，再打开这个页面。'
  }
})

const FILE_LABELS = {
  'server/handlers/wiki.go': { title: '双链与反链', note: '[[标题]] 怎么从正文变成可查的引用索引。' },
  'web/src/utils/sketch.js': { title: '手绘引擎', note: '封面、头像、装饰线的 rough.js 绘制。' },
  'server/handlers/home_shell.go': { title: 'SSR 首屏', note: '首页骨架直出、首屏数据注入。' }
}

const groups = computed(() =>
  (data.value?.items || []).map((item) => ({
    file: item.file,
    label: FILE_LABELS[item.file] || { title: item.file, note: '' },
    commits: item.commits || []
  }))
)

const hasAny = computed(() => groups.value.some((group) => group.commits.length))

const repoBase = computed(() => (site.owner?.github || '').replace(/\/$/, ''))

function commitURL(hash) {
  return repoBase.value ? `${repoBase.value}/commit/${hash}` : ''
}
</script>

<template>
  <div class="page code-history-page">
    <header class="page-hero container">
      <p class="eyebrow">工程能力 · 演进</p>
      <h1>代码考古</h1>
      <p class="page-lede">挑三个有代表性的文件，把它们的提交历史摊开——功能不是一次写成的，是一路改出来的。</p>
    </header>

    <div class="container">
    <EmptyState
      v-if="error"
      icon="terminal"
      title="没有读到代码历史"
      :description="error"
    />
    <EmptyState
      v-else-if="data && !hasAny"
      icon="terminal"
      title="这一页暂时没有提交"
      description="构建环境未提供 Git 历史，这一页暂时没有可展示的提交。"
    />

    <template v-else-if="data">
      <section v-for="group in groups.filter((item) => item.commits.length)" :key="group.file" class="code-history-group">
        <header class="code-history-head">
          <h2>{{ group.label.title }}</h2>
          <code>{{ group.file }}</code>
          <p v-if="group.label.note" class="muted">{{ group.label.note }}</p>
        </header>
        <ol class="about-timeline code-history-timeline">
          <li v-for="commit in group.commits" :key="commit.hash">
            <span class="about-timeline-at">{{ commit.date }}</span>
            <a
              v-if="commitURL(commit.hash)"
              :href="commitURL(commit.hash)"
              target="_blank"
              rel="noopener noreferrer"
              class="text-link"
            >{{ commit.subject }}</a>
            <strong v-else>{{ commit.subject }}</strong>
            <span class="code-history-hash">{{ commit.hash.slice(0, 7) }}</span>
          </li>
        </ol>
      </section>
    </template>

    <p v-else class="muted loading-line">正在读取提交历史…</p>
    </div>
  </div>
</template>
