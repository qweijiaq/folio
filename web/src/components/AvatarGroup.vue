<script setup>
// 叠加头像组：多人头像略微叠排，中间加表面色描边环，省空间又不糊成一团。
import { computed } from 'vue'
import UserAvatar from './UserAvatar.vue'

const props = defineProps({
  users: { type: Array, default: () => [] },
  max: { type: Number, default: 4 },
  size: { type: Number, default: 26 },
  label: { type: String, default: '' }
})

const visibleUsers = computed(() => (props.users || []).slice(0, props.max))
const overflow = computed(() => Math.max(0, (props.users || []).length - props.max))
const allNames = computed(() =>
  (props.users || [])
    .map((u) => u?.nickname || u?.username)
    .filter(Boolean)
    .join('、')
)
</script>

<template>
  <div v-if="visibleUsers.length" class="avatar-group" :title="allNames || undefined" :aria-label="label || allNames || undefined">
    <span
      v-for="(user, idx) in visibleUsers"
      :key="user.username || user.id || idx"
      class="avatar-group-item"
      :title="user.nickname || user.username"
    >
      <UserAvatar :username="user.username" :nickname="user.nickname" :size="size" />
    </span>
    <span
      v-if="overflow > 0"
      class="avatar-group-more"
      :style="{ width: `${size}px`, height: `${size}px` }"
      :title="`还有 ${overflow} 位`"
    >
      +{{ overflow }}
    </span>
  </div>
</template>
