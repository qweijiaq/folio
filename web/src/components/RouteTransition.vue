<script setup>
// 页面手绘转场：路由切换时做一次淡入淡出（进入/离开各 150ms，只动 opacity/transform），
// 像翻速写本。prefers-reduced-motion 下禁用转场（:css=false 时不加过渡类）。
const reduceMotion = typeof window !== 'undefined' && window.matchMedia
  ? window.matchMedia('(prefers-reduced-motion: reduce)').matches
  : false
</script>

<template>
  <RouterView v-slot="{ Component }">
    <Transition name="route-fade" mode="out-in" :css="!reduceMotion">
      <component :is="Component" :key="$route.path" />
    </Transition>
  </RouterView>
</template>
