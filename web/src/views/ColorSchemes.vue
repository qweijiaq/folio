<script setup>
import { ref } from 'vue'
import { usePageMeta } from '../composables/usePageMeta'
import { toast } from '../stores/toast'
import { colorSchemes, tokensToCss } from '../data/colorSchemes'
import Icon from '../components/Icon.vue'
import '../styles/pages/static-pages.css'

// 配色方案展示：色块点击复制 HEX；“复制全部 Token”导出 CSS 变量文本。
// 剪贴板不可用（非 HTTPS/localhost）时降级为选中文本提示。
const failedCopy = ref('')

usePageMeta(() => ({
  title: '配色方案',
  description: '站点使用的配色与设计 Token，可直接复制。',
  url: '/color-schemes'
}))

async function copy(text, label) {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      toast(`已复制${label ? '：' + label : ''}`)
      failedCopy.value = ''
    } else {
      throw new Error('clipboard unavailable')
    }
  } catch {
    failedCopy.value = text
    toast('当前环境不支持自动复制，已选中文本请手动复制', 'error')
  }
}

function copyTokens(scheme) {
  copy(tokensToCss(scheme.tokens), `${scheme.name} 全部 Token`)
}
</script>

<template>
  <div class="page list-page static-page">
    <header class="page-hero container">
      <span class="eyebrow">设计系统</span>
      <div class="page-hero-row">
        <div>
          <h1>配色方案</h1>
          <p class="page-lede">站点使用的配色与设计 Token，点击色块即可复制。</p>
        </div>
      </div>
    </header>

    <div class="container">
      <section v-for="scheme in colorSchemes" :key="scheme.name" class="scheme">
        <div class="scheme-head">
          <h2 class="scheme-name">{{ scheme.name }}</h2>
          <button type="button" class="btn btn-sm btn-primary" @click="copyTokens(scheme)">
            <Icon name="copy" :size="13" /> 复制全部 Token
          </button>
        </div>
        <p class="scheme-desc">{{ scheme.description }}</p>
        <div class="scheme-swatches">
          <button
            v-for="color in scheme.colors"
            :key="color.value"
            type="button"
            class="scheme-swatch"
            @click="copy(color.value, color.name)"
          >
            <span class="scheme-chip" :style="{ background: color.value }" aria-hidden="true"></span>
            <span class="scheme-swatch-name">{{ color.name }}</span>
            <span class="scheme-swatch-hex">{{ color.value }}</span>
          </button>
        </div>
        <pre v-if="failedCopy" class="scheme-fallback">{{ failedCopy }}</pre>
      </section>
    </div>
  </div>
</template>
