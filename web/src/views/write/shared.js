import { toast } from '../../stores/toast'

// Write 视图拆分件共享工具。行为与原 Write.vue 内联实现逐字一致。

// datetime-local 输入值格式化（壳层回显与侧栏定时发布共用）。
export function toLocalInput(value) {
  if (!value) return ''
  const date = value instanceof Date ? value : new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  // pad 将数字补零为两位字符串。
  const pad = (n) => String(n).padStart(2, '0')
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`
}

// 把标签输入框里未提交的文字刷入 form.tags（侧栏各事件与壳层 save 前共用）。
// form/tagsUI 均为 reactive 引用，就地修改，壳层立即可见。
export function flushTagInput(form, tagsUI) {
  const raw = String(tagsUI.input || '').trim()
  if (!raw) return
  // 支持用逗号、顿号、分号、空格一次输入多个标签
  const parts = raw
    .split(/[、,，;；\s]+/)
    .map((item) => item.trim().replace(/^#+/, ''))
    .filter(Boolean)
  if (!parts.length) {
    tagsUI.input = ''
    return
  }
  let added = 0
  for (const part of parts) {
    if (form.tags.length >= 6) {
      toast('最多添加 6 个标签')
      break
    }
    const value = part.slice(0, 16)
    if (!form.tags.some((tag) => tag.toLowerCase() === value.toLowerCase())) {
      form.tags.push(value)
      added += 1
    }
  }
  tagsUI.input = ''
  if (!added && parts.length) {
    // 全是重复标签时也给出反馈，避免用户以为没生效
    toast('这些标签已经添加过了')
  }
}

// submitInline 提交新建分类或系列。
export function submitInline(event, submit) {
  if (event.isComposing || event.keyCode === 229) return
  event.preventDefault()
  submit()
}

// 单篇与分章导入共用类型、摘要、标签、归属和发布状态映射。
export function contentFields(form, status, parentID = form.parentID) {
  const doc = form.kind === 'doc'
  return {
    kind: form.kind,
    abstract: form.abstract.trim(),
    tags: [...form.tags],
    status,
    parentID: doc && parentID ? Number(parentID) : null,
    categoryID: !doc && form.categoryID ? Number(form.categoryID) : null,
    searchHidden: doc && Boolean(form.searchHidden)
  }
}

export function contentError({ title, content }, status) {
  const trimmed = title.trim()
  if (!trimmed) return '请先填写标题'
  if (Array.from(trimmed).length > 120) return '标题不能超过 120 个字符'
  if (status !== 'draft' && !content.trim()) return '发布前请先写正文'
  return ''
}
