<script setup>
import { computed, nextTick, ref, useId } from 'vue'
import SelectBox from './SelectBox.vue'
import Icon from './Icon.vue'
import { dateTimeShort } from '../utils/format'

defineProps({ id: { type: String, required: true } })
const value = defineModel({ type: String, default: '' })
const panelId = useId()
const trigger = ref(null)
const panel = ref(null)
const open = ref(false)
const date = ref(new Date())
const hour = ref(0)
const minute = ref(0)
const now = ref(Date.now())
// pad 将数字补零为两位字符串。
const pad = n => String(n).padStart(2, '0')
// units 获取日期时间选择器的各输入单元。
const units = (count, suffix) => Array.from({ length: count }, (_, value) => ({ value, label: pad(value) + suffix }))
const hours = units(24, '时')
const minutes = units(60, '分')
const year = computed(() => date.value.getFullYear())
const month = computed(() => date.value.getMonth())
const first = computed(() => new Date(year.value, month.value, 1))
const days = computed(() => new Date(year.value, month.value + 1, 0).getDate())
const draft = computed(() => year.value + '-' + pad(month.value + 1) + '-' + pad(date.value.getDate()) + 'T' + pad(hour.value) + ':' + pad(minute.value))
const valid = computed(() => {
  const d = new Date(draft.value)
  return d.getTime() > now.value && d.getHours() === hour.value
})

// toggle 打开或关闭日期时间选择器。
function toggle() {
  if (open.value) return close()
  now.value = Date.now()
  date.value = new Date(value.value || now.value + 3600000)
  hour.value = date.value.getHours()
  minute.value = date.value.getMinutes()
  open.value = true
  focusDay()
}
// focusDay 聚焦日期输入。
function focusDay() {
  nextTick(() => panel.value?.querySelector('[aria-pressed=true]')?.focus())
}
// shift 调整日期时间并触发变更。
function shift(days) {
  const target = new Date(year.value, month.value, date.value.getDate() + days)
  if (target < new Date(now.value).setHours(0, 0, 0, 0)) return
  date.value = target
  focusDay()
}
// close 关闭选择器并恢复触发按钮焦点。
function close() {
  open.value = false
  trigger.value?.focus({ preventScroll: true })
}
// save 确认当前选择的日期时间。
function save() {
  now.value = Date.now()
  if (!valid.value) return
  value.value = draft.value
  close()
}
</script>

<template>
  <div class="schedule" @keydown.esc.stop.prevent="close">
    <button :id="id" ref="trigger" type="button" class="btn btn-ghost" :aria-expanded="open" :aria-controls="panelId" @click="toggle">
      {{ value ? dateTimeShort(value) : '选择日期和时间' }} <Icon name="chevronDown" :size="14" />
    </button>
    <button v-if="value" type="button" class="text-link" @click="value = ''; close()">清除</button>
    <div v-show="open" :id="panelId" ref="panel" class="calendar">
      <div class="month">
        <button type="button" class="icon-btn" aria-label="上个月" :disabled="first.getTime() <= now" @click="date = new Date(Math.max(now, new Date(year, month - 1, 1).getTime()))"><Icon name="chevronRight" :size="16" /></button>
        <strong aria-live="polite">{{ year }} 年 {{ month + 1 }} 月</strong>
        <button type="button" class="icon-btn" aria-label="下个月" @click="date = new Date(year, month + 1, 1)"><Icon name="chevronRight" :size="16" /></button>
      </div>
      <div class="days" @keydown.left.prevent="shift(-1)" @keydown.right.prevent="shift(1)" @keydown.up.prevent="shift(-7)" @keydown.down.prevent="shift(7)">
        <span v-for="day in '日一二三四五六'" :key="day">{{ day }}</span>
        <button v-for="day in days" :key="day" type="button"
          :style="day === 1 ? { gridColumnStart: first.getDay() + 1 } : undefined"
          :aria-label="month + 1 + '月' + day + '日'" :aria-pressed="day === date.getDate()"
          :tabindex="day === date.getDate() ? 0 : -1"
          :disabled="new Date(year, month, day + 1).getTime() <= now"
          @click="date = new Date(year, month, day)">{{ day }}</button>
      </div>
      <div class="time">
        <SelectBox v-model="hour" :options="hours" aria-label="小时" />
        <SelectBox v-model="minute" :options="minutes" aria-label="分钟" />
      </div>
      <p v-if="!valid" class="hint" role="status">请选择未来的有效时间</p>
      <div class="actions">
        <button class="btn btn-ghost btn-sm" type="button" @click="close">取消</button>
        <button class="btn btn-primary btn-sm" type="button" :disabled="!valid" @click="save">确定</button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.schedule, .actions, .month { display: flex; align-items: center; gap: var(--space-1); flex-wrap: wrap; }
.calendar { width: 100%; max-width: 22rem; padding: var(--space-1); background: var(--surface); border: var(--line-width) solid var(--line-strong); border-top: var(--rule); }
.month { justify-content: space-between; color: var(--accent); font-family: var(--serif); }
.month button:first-child { transform: rotate(180deg); }
.days { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); text-align: center; font-size: var(--fs-meta); color: var(--ink-soft); }
.days button { background: transparent; color: var(--ink); border: none; border-radius: var(--radius-xs); min-height: var(--space-4); font: inherit; cursor: pointer; }
.days button:disabled { opacity: .42; cursor: not-allowed; }
.days button:hover:not(:disabled) { background: var(--accent-wash); }
.days button[aria-pressed=true]:not(:disabled) { background: var(--accent); color: var(--paper); }
.time { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--space-1); margin-block: var(--space-1); }
.actions { justify-content: flex-end; }
</style>
