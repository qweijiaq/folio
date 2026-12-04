<script setup>
import { computed, ref } from 'vue'
import { site } from '../stores/site'
import { useModal } from '../composables/useModal'
import Icon from './Icon.vue'

// 开发者名片：Konami 码触发后出现，内容是 owner 信息 + 一段固定文案，无敏感字段。
const open = defineModel('open', { type: Boolean, default: false })
const panel = ref(null)
useModal(open, { containerRef: panel, onClose: () => (open.value = false) })

const owner = computed(() => site.owner || {})
const name = computed(() => (owner.value.name || '').trim() || site.name)
const githubURL = computed(() => (owner.value.github || '').trim())
const email = computed(() => (owner.value.email || '').trim())
</script>

<template>
  <Teleport to="body">
    <Transition name="share-card" appear>
      <div v-if="open" class="revision-overlay" @mousedown.self="open = false">
        <section ref="panel" class="developer-card" role="dialog" aria-modal="true" aria-label="开发者名片" tabindex="-1">
          <p class="developer-card-eyebrow">↑↑↓↓←→←→BA</p>
          <h2>{{ name }}</h2>
          <p class="developer-card-line">你找到了。这个站由一个人用 Go 和 Vue 写成——后端、前端、部署都是同一双手。</p>
          <p class="developer-card-line">既然都到这儿了，主题已经换成了终端风格；再输一次会关掉这张名片。</p>
          <div class="developer-card-actions">
            <a v-if="githubURL" class="btn btn-ghost btn-sm" :href="githubURL" target="_blank" rel="noopener noreferrer">
              <Icon name="github" :size="14" /> GitHub
            </a>
            <a v-if="email" class="btn btn-ghost btn-sm" :href="`mailto:${email}`">
              <Icon name="message" :size="14" /> 写邮件
            </a>
            <button type="button" class="btn btn-primary btn-sm" @click="open = false">知道了</button>
          </div>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>
