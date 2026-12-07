<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../api/client'
import { auth } from '../stores/auth'
import { toast, toastError } from '../stores/toast'
import { usePageMeta } from '../composables/usePageMeta'
import { guardBusy } from '../composables/useRequest'
import SelectBox from '../components/SelectBox.vue'
import EmptyState from '../components/EmptyState.vue'
import Pagination from '../components/Pagination.vue'
import Icon from '../components/Icon.vue'
import { shortDate } from '../utils/format'
import { resourceCrumbs } from '../data/siteMenu'
import PageBreadcrumb from '../components/PageBreadcrumb.vue'
import '../styles/pages/collections.css'

// 策展合集：官方精选 + 读者合集列表。详情见 CollectionDetail。
// 分页以 URL 的 page 为唯一事实源。
const PAGE_SIZE = 20

const route = useRoute()
const router = useRouter()
const loading = ref(true)
const collections = ref([])
const total = ref(0)

// 新建策展：轻量表单只收标题/说明/可见性，条目留给详情页后续编辑（第一版可先建空合集）。
// 读者建公开合集后端默认 pending，过审前不进公开列表，所以这里只提示不插本地卡片。
const canCreate = computed(() => Boolean(auth.user))
const formOpen = ref(false)
const submitting = ref(false)
const justSubmitted = ref(null)
const visibilityOptions = [
  { value: 'public', label: '公开（需审核）' },
  { value: 'private', label: '私密（仅自己）' }
]
const form = ref({ title: '', description: '', visibility: 'public', tagsText: '' })

const page = computed(() => Math.max(1, Number(route.query.page) || 1))
const crumbs = resourceCrumbs('/collections')

usePageMeta(() => ({
  title: '策展',
  description: '按主题把文章、文档与媒体串起来，能一条路逛下去。',
  image: '/api/art/cover.png?seed=site-collections&kind=site',
  url: '/collections'
}))

async function load() {
  loading.value = true
  try {
    const data = await api.get('/collections', { page: page.value, pageSize: PAGE_SIZE })
    collections.value = data.items || []
    total.value = data.total || 0
    // 合集转私密/删除后当前页可能空掉：回退一页重取。
    if (!collections.value.length && page.value > 1 && total.value > 0) {
      changePage(page.value - 1)
    }
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

function changePage(p) {
  const query = { ...route.query }
  if (p > 1) query.page = String(p)
  else delete query.page
  router.replace({ query })
  window.scrollTo({ top: 0, behavior: 'smooth' })
}

// 打开/收起表单：入场时清掉上一次的输入，避免残留提交到新合集。
function toggleForm() {
  if (!canCreate.value) {
    toast('登录后可以建策展', 'info')
    return
  }
  formOpen.value = !formOpen.value
  if (formOpen.value) form.value = { title: '', description: '', visibility: 'public', tagsText: '' }
}

async function submit() {
  const title = form.value.title.trim()
  if (!title) {
    toast('给策展起个标题', 'info')
    return
  }
  await guardBusy(submitting, async () => {
    try {
      const tags = (form.value.tagsText || '').split(/[、,，;；\s]+/).map((t) => t.trim().replace(/^#+/, '')).filter(Boolean).slice(0, 6)
      const data = await api.post('/collections', {
        title,
        description: form.value.description.trim(),
        visibility: form.value.visibility,
        tags,
        items: []
      })
      const col = data.collection
      formOpen.value = false
      if (data.pending) {
        // 待审的公开合集不在公开列表里，只留文案与「我的」入口，不刷新列表空等。
        toast('已提交，审核通过后公开')
        justSubmitted.value = { id: col?.id, pending: true, title }
      } else {
        toast('已创建')
        justSubmitted.value = null
        load()
        if (col?.id) router.push(`/collections/${col.id}`)
      }
    } catch (err) {
      toastError(err)
    }
  })
}

watch(page, load)
onMounted(load)
</script>

<template>
  <div class="page list-page collections-page">
    <header class="page-hero container">
      <PageBreadcrumb :items="crumbs" />
      <span class="eyebrow">策展</span>
      <div class="page-hero-row">
        <div>
          <h1>策展</h1>
          <p class="page-lede">按主题把文章、文档与媒体串起来，能一条路逛下去。</p>
        </div>
        <div class="page-hero-actions">
          <span class="page-count">{{ total }} 个</span>
          <button v-if="canCreate" type="button" class="btn btn-primary btn-sm" @click="toggleForm">
            <Icon name="plus" :size="14" /> 新建策展
          </button>
        </div>
      </div>
    </header>

    <div class="container">
      <form v-if="formOpen" class="collection-create" @submit.prevent="submit">
        <div class="collection-create-row">
          <label class="collection-create-field">
            <span>标题</span>
            <input id="collection-title" v-model="form.title" maxlength="200" placeholder="比如「写长文的十个练习」" :disabled="submitting" />
          </label>
          <label class="collection-create-field collection-create-field--narrow">
            <span>可见性</span>
            <SelectBox
              id="collection-visibility"
              v-model="form.visibility"
              :options="visibilityOptions"
              :disabled="submitting"
            />
          </label>
        </div>
        <label class="collection-create-field">
          <span>说明（可选）</span>
          <textarea id="collection-description" v-model="form.description" rows="2" maxlength="1000" placeholder="这个策展想带人看什么？" :disabled="submitting"></textarea>
        </label>
        <label class="collection-create-field">
          <span>标签（可选，用、或逗号分隔）</span>
          <input id="collection-tags" v-model="form.tagsText" maxlength="120" placeholder="例如：阅读、设计、成长" :disabled="submitting" />
        </label>
        <div class="collection-create-actions">
          <span class="collection-create-hint">
            {{ form.visibility === 'private' ? '私密合集只自己可见，无需审核。' : '公开策展提交后由站主审核，通过后才进列表。' }}
          </span>
          <button type="button" class="btn btn-sm" :disabled="submitting" @click="formOpen = false">取消</button>
          <button type="submit" class="btn btn-primary btn-sm" :disabled="submitting" :aria-busy="submitting || undefined">
            {{ submitting ? '提交中…' : '提交' }}
          </button>
        </div>
        <p class="collection-create-hint">条目可以在建好之后到详情页添加，先建空合集也可以。</p>
      </form>

      <p v-if="justSubmitted?.pending" class="collection-pending-hint">
        已提交「{{ justSubmitted.title }}」，审核通过后公开。
        <RouterLink v-if="justSubmitted.id" :to="`/collections/${justSubmitted.id}`" class="text-link">先去看看这个合集</RouterLink>
      </p>

      <div v-if="loading" class="resources-loading">正在加载…</div>
      <EmptyState v-else-if="!collections.length" icon="layers" title="还没有策展" description="官方精选与读者合集都会出现在这里。" />
      <div v-else class="collection-grid">
        <RouterLink v-for="col in collections" :key="col.id" :to="`/collections/${col.id}`" class="collection-card">
          <div class="collection-card-head">
            <Icon name="layers" :size="20" />
            <span v-if="col.official" class="collection-official">官方</span>
          </div>
          <h2 class="collection-title">{{ col.title }}</h2>
          <p v-if="col.description" class="collection-desc">{{ col.description }}</p>
          <div class="collection-meta">
            <span>{{ col.itemCount }} 项</span>
            <span>{{ col.owner?.nickname || col.owner?.username }}</span>
            <span>{{ shortDate(col.updatedAt) }}</span>
          </div>
        </RouterLink>
      </div>
      <Pagination v-if="!loading" :page="page" :total="total" :page-size="PAGE_SIZE" @change="changePage" />
    </div>
  </div>
</template>
