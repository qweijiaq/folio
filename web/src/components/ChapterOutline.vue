<script setup>
import { computed, nextTick, onMounted, ref, useId, watch } from 'vue'
import { outlineGroups } from '../utils/readingGuide'
import Icon from './Icon.vue'
import TextField from './TextField.vue'
import HighlightText from './HighlightText.vue'

const props = defineProps({
  items: { type: Array, required: true },
  activeId: String,
  drawer: Boolean
})
const emit = defineEmits(['jump'])
const uid = useId()
const groups = computed(() => outlineGroups(props.items))
const current = computed(() => groups.value.find(group =>
  group.heading.id === props.activeId || group.children.some(item => item.id === props.activeId)))
const list = ref(null)
const manual = ref(null)
const field = ref(null)
const toggle = ref(null)
const finding = ref(false)
const query = ref('')
const term = computed(() => query.value.trim().toLowerCase())
const matches = computed(() => props.items.filter(item => item.text.toLowerCase().includes(term.value)))

const expanded = computed(() => manual.value ??
  (props.activeId !== current.value?.heading.id ? current.value?.heading.id : ''))
function toggleGroup(id) {
  manual.value = expanded.value === id ? '' : id
}

function toggleFind() {
  finding.value = !finding.value
  query.value = ''
  nextTick(() => finding.value ? field.value?.focus() : toggle.value?.focus())
}
function onKey(event) {
  if (event.isComposing) {
    event.stopPropagation()
    return
  }
  if (!finding.value) return
  if (event.key === 'Escape') {
    event.stopPropagation()
    event.preventDefault()
    toggleFind()
  } else if (event.target.tagName === 'INPUT' && ['ArrowDown', 'Enter'].includes(event.key)) {
    const first = list.value.querySelector('a')
    if (!first) return
    event.preventDefault()
    if (event.key === 'Enter') first.click()
    else first.focus()
  }
}

function jump(event, item) {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
  if (props.drawer) {
    event.preventDefault()
    emit('jump', item)
  } else if (finding.value) {
    toggleFind()
  }
  manual.value = null
}

// 只滚动目录；用户在查找或浏览其他章节时不抢回滚动位置。
function reveal() {
  const panel = list.value
  if (!panel?.clientHeight || finding.value || manual.value !== null) return
  const row = panel.querySelector('[aria-current="location"]')
  if (!row) return
  const box = panel.getBoundingClientRect()
  const rect = row.getBoundingClientRect()
  if (rect.top < box.top || rect.bottom > box.bottom) panel.scrollTop += rect.top - box.top - box.height / 3
}
watch(() => props.activeId, () => { manual.value = null })
watch([() => props.activeId, finding], reveal, { flush: 'post' })
onMounted(reveal)
</script>

<template>
  <div class="chapter-outline" :class="{ 'aside-toc': !drawer }" @keydown="onKey">
    <div class="outline-head">
      <span>{{ drawer ? '章节' : '本页目录' }}</span>
      <button ref="toggle" type="button" class="icon-btn" :aria-expanded="finding" :aria-controls="uid"
        :aria-label="finding ? '关闭章节查找' : '查找章节'" @click="toggleFind">
        <Icon :name="finding ? 'close' : 'search'" :size="15" />
      </button>
    </div>
    <div v-show="finding" :id="uid" class="outline-query">
      <TextField ref="field" v-model="query" clearable aria-label="查找章节标题" placeholder="查找章节标题" />
    </div>
    <nav ref="list" class="outline-list" aria-label="本篇目录">
      <template v-if="term">
        <a v-for="item in matches" :key="item.id" :href="'#' + item.id" @click="jump($event, item)">
          <HighlightText :text="item.text" :query="query.trim()" />
        </a>
        <p v-if="!matches.length" role="status">没有匹配的章节</p>
      </template>
      <template v-else>
        <div v-for="{heading,children} in groups" :key="heading.id" class="outline-group">
          <div class="outline-row" :class="{ 'is-current': current?.heading === heading }">
            <button v-if="children.length" type="button" :aria-expanded="expanded === heading.id"
              :aria-label="(expanded === heading.id ? '收起' : '展开') + heading.text" @click="toggleGroup(heading.id)">
              <Icon name="chevronRight" :size="14" />
            </button>
            <a :href="'#' + heading.id" :aria-current="activeId === heading.id ? 'location' : undefined"
              @click="jump($event, heading)">{{ heading.text }}</a>
          </div>
          <div v-if="children.length && expanded === heading.id" class="outline-sections">
            <a v-for="item in children" :key="item.id" :href="'#' + item.id"
              :aria-current="activeId === item.id ? 'location' : undefined" @click="jump($event, item)">{{ item.text }}</a>
          </div>
        </div>
      </template>
    </nav>
  </div>
</template>
