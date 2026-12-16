<script setup>
import { computed, nextTick, onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'
import Icon from './Icon.vue'

const props = defineProps({
  modelValue: { default: null },
  options: { type: Array, default: () => [] },
  id: { type: String, default: '' },
  placeholder: { type: String, default: '请选择' },
  disabled: { type: Boolean, default: false },
  ariaLabel: { type: String, default: '' }
})
const emit = defineEmits(['update:modelValue', 'change'])

const listId = useId()
const open = ref(false)
const active = ref(-1)
const trigger = ref(null)
const menu = ref(null)
const menuStyle = ref({})

const normalized = computed(() =>
  (props.options || []).map((option) => {
    if (option && typeof option === 'object' && 'value' in option) {
      return {
        value: option.value,
        label: String(option.label ?? option.name ?? option.value ?? ''),
        description: option.description || '',
        disabled: Boolean(option.disabled)
      }
    }
    return { value: option, label: String(option ?? ''), description: '', disabled: false }
  })
)

// sameValue 判断两个选项值是否相等。
function sameValue(a, b) {
  if (a === b) return true
  if (a === null || a === undefined || b === null || b === undefined) return false
  return String(a) === String(b)
}

const selectedIndex = computed(() => normalized.value.findIndex((option) => sameValue(option.value, props.modelValue)))
const selected = computed(() => (selectedIndex.value >= 0 ? normalized.value[selectedIndex.value] : null))
const displayLabel = computed(() => selected.value?.label || props.placeholder)

// positionMenu 根据触发元素位置计算下拉菜单坐标。
function positionMenu() {
  if (!trigger.value) return
  const rect = trigger.value.getBoundingClientRect()
  const width = Math.min(window.innerWidth - 16, Math.max(rect.width, 168))
  const left = Math.max(8, Math.min(rect.left, window.innerWidth - width - 8))
  const below = window.innerHeight - rect.bottom
  const above = rect.top
  const top = rect.bottom + 6
  const upwards = below < 132 && above > below
  const maxHeight = Math.min(280, (upwards ? above : below) - 12)
  // 向上展开时锚定按钮上缘，短列表也不留空隙。
  menuStyle.value = {
    position: 'fixed',
    left: `${left}px`,
    ...(upwards ? { bottom: `${window.innerHeight - rect.top + 6}px` } : { top: `${top}px` }),
    width: `${width}px`,
    maxHeight: `${Math.max(80, maxHeight)}px`
  }
}

// openMenu 打开下拉并定位到当前选项。
function openMenu() {
  if (props.disabled || open.value) return
  positionMenu()
  open.value = true
  active.value = selected.value && !selected.value.disabled ? selectedIndex.value : normalized.value.findIndex(option => !option.disabled)
  nextTick(scrollActive)
  document.addEventListener('mousedown', onDocumentMouseDown)
  window.addEventListener('resize', closeMenu)
  window.addEventListener('scroll', onWindowScroll, true)
}

// closeMenu 关闭下拉菜单。
function closeMenu() {
  open.value = false
  document.removeEventListener('mousedown', onDocumentMouseDown)
  window.removeEventListener('resize', closeMenu)
  window.removeEventListener('scroll', onWindowScroll, true)
}

// toggle 切换下拉菜单开关。
function toggle() {
  if (open.value) closeMenu()
  else openMenu()
}

// choose 选中选项并派发更新。
function choose(option) {
  if (!option || option.disabled) return
  emit('update:modelValue', option.value)
  emit('change', option.value)
  closeMenu()
  nextTick(() => trigger.value?.focus({ preventScroll: true }))
}

// moveActive 按方向键移动高亮项。
function moveActive(delta) {
  if (!open.value) {
    openMenu()
    return
  }
  const total = normalized.value.length
  if (!total) return
  let next = active.value
  for (let i = 0; i < total; i += 1) {
    next = (next + delta + total) % total
    if (!normalized.value[next].disabled) break
  }
  active.value = next
  nextTick(scrollActive)
}

// scrollActive 将高亮选项滚动到可视区域。
function scrollActive() {
  const menuEl = menu.value
  const option = menuEl?.querySelectorAll('.select-box-option')?.[active.value]
  if (!menuEl || !option) return
  // 只滚动下拉菜单自身，不使用 scrollIntoView，避免页面跟着跳到底部
  const menuRect = menuEl.getBoundingClientRect()
  const optionRect = option.getBoundingClientRect()
  const optionTop = optionRect.top - menuRect.top + menuEl.scrollTop
  const optionBottom = optionTop + option.offsetHeight
  if (optionTop < menuEl.scrollTop) {
    menuEl.scrollTop = optionTop
  } else if (optionBottom > menuEl.scrollTop + menuEl.clientHeight) {
    menuEl.scrollTop = optionBottom - menuEl.clientHeight
  }
}

// onKeydown 处理下拉组件的键盘导航与选择。
function onKeydown(event) {
  if (event.isComposing) return
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    moveActive(1)
  } else if (event.key === 'ArrowUp') {
    event.preventDefault()
    moveActive(-1)
  } else if (event.key === 'Home') {
    event.preventDefault()
    openMenu()
    active.value = normalized.value.findIndex(option => !option.disabled)
    scrollActive()
  } else if (event.key === 'End') {
    event.preventDefault()
    openMenu()
    active.value = normalized.value.findLastIndex(option => !option.disabled)
    scrollActive()
  } else if (event.key === 'Enter' || event.key === ' ') {
    event.preventDefault()
    if (!open.value) openMenu()
    else choose(normalized.value[active.value])
  } else if (event.key === 'Escape') {
    if (open.value) {
      event.preventDefault()
      event.stopPropagation()
      closeMenu()
    }
  } else if (event.key === 'Tab') {
    closeMenu()
  }
}

// onDocumentMouseDown 点击组件外部时关闭下拉。
function onDocumentMouseDown(event) {
  if (trigger.value?.contains(event.target) || menu.value?.contains(event.target)) return
  closeMenu()
}

// onWindowScroll 滚动时重新定位或关闭下拉。
function onWindowScroll(event) {
  if (menu.value && (event.target === menu.value || menu.value.contains(event.target))) return
  // 菜单是 fixed 定位：滚动时跟随重定位，不关闭。
  // 旧行为「任何滚动即关」会让侧栏里的一次轻滚就把刚打开的下拉吞掉
  // （编辑器自动保存引起的布局滚动同样中招），键盘导航与自动化也更稳。
  positionMenu()
}

watch(
  () => props.disabled,
  (value) => {
    if (value) closeMenu()
  }
)

onMounted(() => {
  if (props.disabled) closeMenu()
})

onBeforeUnmount(closeMenu)
</script>

<template>
  <div class="select-box" :class="{ open, disabled }">
    <button
      :id="id || undefined"
      ref="trigger"
      class="select-box-trigger"
      type="button"
      :disabled="disabled"
      :aria-label="ariaLabel || undefined"
      role="combobox"
      :aria-controls="open ? listId : undefined"
      :aria-activedescendant="open && active >= 0 ? listId + '-' + active : undefined"
      aria-haspopup="listbox"
      :aria-expanded="open"
      @click="toggle"
      @keydown="onKeydown"
    >
      <span class="select-box-label" :class="{ placeholder: !selected }">{{ displayLabel }}</span>
      <Icon name="chevronDown" :size="15" class="select-box-arrow" />
    </button>

    <Teleport to="body">
      <Transition name="dropdown">
        <div
          v-if="open"
          :id="listId"
          ref="menu"
          class="select-box-menu"
          :style="menuStyle"
          role="listbox"
          :aria-label="ariaLabel || undefined"
        >
          <button
            v-for="(option, index) in normalized"
            :key="`${index}-${option.label}`"
            class="select-box-option"
            :class="{ active: index === active, selected: index === selectedIndex, disabled: option.disabled }"
            type="button"
            :id="listId + '-' + index"
            tabindex="-1"
            role="option"
            :aria-selected="index === selectedIndex"
            :disabled="option.disabled"
            @mousemove="!option.disabled && (active = index)"
            @click="choose(option)"
          >
            <span class="select-box-option-main">
              <span class="select-box-option-label">{{ option.label }}</span>
              <small v-if="option.description">{{ option.description }}</small>
            </span>
            <Icon v-if="index === selectedIndex" name="check" :size="14" />
          </button>
        </div>
      </Transition>
    </Teleport>
  </div>
</template>
