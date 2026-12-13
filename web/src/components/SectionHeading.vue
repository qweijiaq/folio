<script setup>
defineProps({
  title: { type: String, required: true },
  seal: { type: String, required: true },
  motif: { type: String, default: 'bamboo' }
})
</script>

<template>
  <header class="page-hero" :class="`page-hero--${motif}`">
    <div class="section-painting" aria-hidden="true">
      <span class="section-sun"></span>
      <span class="section-hills"></span>
      <span class="section-branch"></span>
    </div>
    <div class="container">
      <div class="page-hero-row">
        <div class="section-title">
          <h1>{{ title }}</h1>
          <span class="section-seal" aria-hidden="true">{{ seal }}</span>
        </div>
        <div v-if="$slots.default" class="page-hero-actions"><slot /></div>
      </div>
      <slot name="description" />
    </div>
  </header>
</template>

<style scoped>
.page-hero {
  --wash: color-mix(in srgb, var(--landscape) 7%, var(--paper));
  position: relative;
  isolation: isolate;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  align-items: center;
  min-height: calc(var(--space-10) * 2);
  margin-bottom: var(--space-4);
  padding-block: var(--space-4);
  background: linear-gradient(98deg, var(--paper), var(--wash));
  border-bottom: var(--line-width) solid var(--line);
}

.section-painting {
  position: absolute;
  inset: 0 0 0 auto;
  z-index: -1;
  width: min(64%, 70rem);
  pointer-events: none;
  overflow: hidden;
}

.section-hills, .section-branch {
  position: absolute;
  inset: 0;
  background: var(--landscape);
}

.section-hills {
  mask: url('../assets/mountains.webp') right 67% / 100% auto no-repeat;
  opacity: .26;
}

.section-branch {
  left: auto;
  width: min(94%, 31rem);
  mask: url('../assets/bamboo.svg') right top / contain no-repeat;
  opacity: .85;
}

.page-hero--plum .section-branch {
  background: var(--ink);
  mask-image: url('../assets/plum-branch.svg');
}

.page-hero--plum .section-painting::after {
  position: absolute;
  inset: 0 0 0 auto;
  width: min(94%, 31rem);
  background: var(--seal);
  mask: url('../assets/plum-blooms.svg') right top / contain no-repeat;
  content: "";
}

.page-hero--geese .section-branch {
  right: 22%;
  mask-image: url('../assets/geese.svg');
}

.page-hero--geese .section-hills {
  mask-position: right 61%;
  opacity: .6;
}

.section-sun {
  position: absolute;
  top: 27%;
  right: 51%;
  width: clamp(var(--space-4), 4vw, var(--space-7));
  aspect-ratio: 1;
  background: linear-gradient(var(--seal), color-mix(in srgb, var(--seal) 38%, transparent));
  opacity: .8;
  border-radius: 50%;
}

.page-hero--plum .section-sun { display: none; }
.page-hero--geese .section-sun { right: 35%; }

.page-hero-row, .section-title {
  display: flex;
  align-items: center;
}

.page-hero-row {
  flex-wrap: wrap;
  gap: var(--space-2) var(--space-4);
}

.section-title {
  gap: var(--space-2);
}

h1 {
  font: 600 var(--fs-title)/1.4 var(--display);
  letter-spacing: .12em;
}

.section-seal {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  writing-mode: vertical-rl;
  color: var(--surface);
  background: var(--seal);
  font: 600 var(--fs-meta)/1 var(--serif);
  letter-spacing: .12em;
  padding: var(--space-half);
  border-radius: var(--radius-xs);
  transform: rotate(-3deg);
  user-select: none;
}

.page-hero-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.page-hero-actions :deep(.btn-ghost) {
  background: var(--surface-glass);
  border-color: var(--line-strong);
  color: var(--accent);
}

.page-hero :deep(.page-lede) {
  max-width: min(56%, 36rem);
  margin-top: var(--space-2);
  font-size: var(--fs-small);
}

@media (max-width: 900px) {
  .section-painting { width: 54%; }
  .section-sun { display: none; }
  .page-hero--geese .section-sun { display: block; }
}

@media (max-width: 640px) {
  .page-hero {
    margin-bottom: var(--space-3);
    padding-block: var(--space-3);
    min-height: calc(var(--space-8) * 2);
  }
  .page-hero-row { align-items: start; flex-direction: column; }
  .page-hero-actions { gap: var(--space-compact); }
  .section-painting {
    width: min(56%, calc(100% - 9rem));
    mask-image: linear-gradient(to right, transparent, var(--ink) 36%);
  }
  .section-branch, .page-hero--plum .section-painting::after {
    width: 115%;
    mask-position: right top;
  }
  .section-hills { mask-size: auto 110%; mask-position: right bottom; opacity: .16; }
  .page-hero--geese .section-branch { right: 0; width: 100%; }
  .section-sun { right: 24%; top: 33%; }
  .page-hero :deep(.page-lede) { max-width: 100%; }
}
</style>
