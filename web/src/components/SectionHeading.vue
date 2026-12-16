<script setup>
defineProps({
  title: { type: String, required: true },
  seal: { type: String, default: '' },
  motif: { type: String, default: 'grid' }
})
</script>

<template>
  <header class="page-hero">
    <div class="container">
      <div v-if="seal" class="section-index">{{ seal }}</div>
      <div class="page-hero-row">
        <div class="section-title">
          <h1>{{ title }}</h1>
        </div>
        <div v-if="$slots.default" class="page-hero-actions"><slot /></div>
      </div>
      <slot name="description" />
    </div>
  </header>
</template>

<style scoped>
.page-hero {
  position: relative;
  margin-bottom: var(--space-4);
  padding-block: var(--space-5) var(--space-4);
  background: var(--paper);
  border-bottom: 2px solid var(--ink);
  box-shadow: 0 2px 0 var(--paper), 0 3px 0 var(--line-strong);
}

.section-index {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1);
  margin-bottom: var(--space-2);
  padding-top: var(--space-1);
  border-top: 2px solid var(--line-strong);
  color: var(--ink-faint);
  font: 600 var(--fs-meta)/1.4 var(--mono);
  letter-spacing: .16em;
  text-transform: uppercase;
}

.page-hero-row, .section-title {
  display: flex;
  align-items: center;
}

.page-hero-row {
  justify-content: space-between;
  flex-wrap: wrap;
  gap: var(--space-2) var(--space-4);
}

.section-title {
  gap: var(--space-2);
}

h1 {
  padding-left: 18px;
  border-left: 8px solid var(--accent);
  font: 700 clamp(1.75rem, 2.5vw, 2rem)/1.22 var(--display);
  letter-spacing: -0.025em;
}

.page-hero-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.page-hero :deep(.page-lede) {
  max-width: 42rem;
  margin-top: var(--space-2);
  font-size: var(--fs-small);
}

@media (max-width: 640px) {
  .page-hero {
    margin-bottom: var(--space-3);
    padding-block: var(--space-4) var(--space-3);
  }
  h1 {
    padding-left: 14px;
    border-left-width: 6px;
  }
  .page-hero-row { align-items: start; flex-direction: column; }
  .page-hero-actions { gap: var(--space-compact); }
}
</style>
