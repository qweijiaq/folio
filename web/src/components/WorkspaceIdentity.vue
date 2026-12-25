<script setup>
import { auth } from '../stores/auth'
import { roleLabel } from '../utils/format'
import UserAvatar from './UserAvatar.vue'

defineProps({ admin: Boolean, staff: Boolean })
</script>

<template>
  <header v-if="auth.user" class="workspace-id">
    <h1>{{ admin ? '管理后台' : '个人中心' }}</h1>
    <RouterLink :to="'/u/' + auth.user.username" class="workspace-profile" aria-label="查看公开主页">
      <UserAvatar :username="auth.user.username" :nickname="auth.user.nickname" :size="32" />
      <span>
        <strong>{{ auth.user.nickname }}</strong>
        <small>{{ admin || staff ? roleLabel(auth.user.role) : '@' + auth.user.username }}</small>
      </span>
    </RouterLink>
    <RouterLink v-if="admin || staff" class="workspace-switch" :to="admin ? '/me' : '/admin'">
      {{ admin ? '个人中心' : '进入管理后台' }}
    </RouterLink>
  </header>
</template>

<style scoped>
.workspace-id { display: grid; gap: var(--space-2); padding-inline: var(--space-compact); }
.workspace-id h1 { font: 520 var(--fs-intro)/1.5 var(--display); }
.workspace-profile { display: flex; gap: var(--space-compact); align-items: center; min-width: 0; }
.workspace-profile span { display: grid; min-width: 0; }
.workspace-profile strong { font: 500 var(--fs-small)/1.6 var(--sans); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.workspace-profile small, .workspace-switch { color: var(--ink-faint); font-size: var(--fs-meta); }
.workspace-switch { justify-self: start; }
.workspace-id a:hover { color: var(--accent-strong); }
@media (max-width: 900px) {
  .workspace-id { display: flex; align-items: center; padding: 0; gap: var(--space-compact); }
  .workspace-id h1 { white-space: nowrap; font-size: var(--fs-heading); }
  .workspace-profile { margin-left: auto; gap: var(--space-1); }
  .workspace-profile small { display: none; }
  .workspace-switch { flex: none; padding-block: var(--space-1); }
}
</style>
