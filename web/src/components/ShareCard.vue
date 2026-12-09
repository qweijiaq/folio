<script setup>
import { computed, ref } from 'vue'
import { site } from '../stores/site'
import { toast } from '../stores/toast'
import { useModal } from '../composables/useModal'
import Icon from './Icon.vue'
import { exportZip } from '../composables/useArticleExport'

const props = defineProps({
  doc: { type: Object, required: true },
  url: { type: String, default: '' }
})
const emit = defineEmits(['close'])
const canNativeShare = ref(typeof navigator !== 'undefined' && typeof navigator.share === 'function')
const panel = ref(null)

// 父级 v-if 挂载即开：滚动锁/Esc/焦点陷阱/回焦统一交给 useModal
useModal(ref(true), { containerRef: panel, onClose: () => emit('close') })

const shareURL = computed(() => props.url || window.location.href)
const shareTitle = computed(() => `${props.doc.title} · ${site.name}`)

async function copyLink() {
  try {
    await navigator.clipboard.writeText(shareURL.value)
    toast('链接已复制')
  } catch {
    toast('复制失败，请手动选择链接', 'error')
  }
}

async function nativeShare() {
  if (!navigator.share) return
  try {
    await navigator.share({ title: shareTitle.value, url: shareURL.value })
  } catch {
    /* 用户取消 */
  }
}

const exporting = ref(false)

async function exportArticle() {
  if (exporting.value) return
  exporting.value = true
  try {
    // 站内封面已下线：导出配图直接走服务端 cover.png（外链预览同款）。
    await exportZip(props.doc, { coverSource: null })
    toast('已打包下载（Markdown + 分享图）')
  } catch {
    toast('导出失败，请稍后再试', 'error')
  } finally {
    exporting.value = false
  }
}

// 浏览器打印为 PDF：用 @media print 隐藏导航/评论，正文铺满纸张。
function printArticle() {
  window.print()
}
</script>

<template>
  <Teleport to="body">
    <Transition name="share-card" appear>
      <div class="share-overlay" @mousedown.self="emit('close')">
        <section ref="panel" class="share-card" role="dialog" aria-modal="true" aria-label="分享卡片" tabindex="-1">
          <header class="share-card-head">
            <span class="eyebrow">分享</span>
            <button class="icon-btn" type="button" aria-label="关闭分享卡片" @click="emit('close')">
              <Icon name="close" :size="18" />
            </button>
          </header>

          <div class="share-card-poster">
            <span class="share-card-kicker">{{ site.name }}</span>
            <strong>{{ doc.title }}</strong>
            <p v-if="doc.abstract">{{ doc.abstract }}</p>
          </div>

          <div class="share-card-actions">
            <button class="btn btn-primary btn-sm" type="button" @click="copyLink">
              <Icon name="link" :size="15" /> 复制链接
            </button>
            <button v-if="canNativeShare" class="btn btn-ghost btn-sm" type="button" @click="nativeShare">
              <Icon name="share" :size="15" /> 系统分享
            </button>
            <button
              class="btn btn-ghost btn-sm"
              type="button"
              title="下载 Markdown 正文 + 分享图 PNG（zip）"
              @click="exportArticle"
            >
              <Icon name="cloud" :size="15" /> Markdown + 分享图
            </button>
            <button class="btn btn-ghost btn-sm" type="button" title="打印或另存为 PDF" @click="printArticle">
              <Icon name="book" :size="15" /> 打印
            </button>
          </div>

          <div class="share-card-url">{{ shareURL }}</div>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
