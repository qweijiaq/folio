<script setup>
// 资源页面包屑：首页 / 资源 / 当前页名。
// 只负责渲染传入的层级，路径与名称由调用方从 siteMenu 反查（resourceCrumbs），
// 组件本身不认识路由，好让静态页与带参数页（/media/:type）各取所需。
defineProps({
  // [{ label, to? }]：最后一项是当前页（无链接），带 to 的项渲染成链接。
  items: { type: Array, required: true }
})
</script>

<template>
  <nav class="page-crumb" aria-label="面包屑">
    <template v-for="(item, index) in items" :key="`${index}-${item.label}`">
      <span v-if="index" class="page-crumb-sep" aria-hidden="true">/</span>
      <RouterLink
        v-if="item.to && index !== items.length - 1"
        :to="item.to"
        class="page-crumb-link"
      >
        {{ item.label }}
      </RouterLink>
      <span
        v-else-if="index === items.length - 1"
        class="page-crumb-current"
        aria-current="page"
      >
        {{ item.label }}
      </span>
      <!-- 中间层若没有地址（「资源」是下拉而不是页面）就只作文字，不假装是当前页。 -->
      <span v-else class="page-crumb-mid">{{ item.label }}</span>
    </template>
  </nav>
</template>
