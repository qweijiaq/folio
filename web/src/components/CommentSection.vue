<script setup>
import { computed, onBeforeUnmount, onMounted, ref, nextTick } from 'vue'
import { api } from '../api/client'
import { confirmDialog } from '../stores/confirm'
import { auth } from '../stores/auth'
import { toast, toastError } from '../stores/toast'
import { dateTimeShort, timeAgo } from '../utils/format'
import UserAvatar from './UserAvatar.vue'
import AvatarGroup from './AvatarGroup.vue'
import Icon from './Icon.vue'
import Pagination from './Pagination.vue'
import MentionText from './MentionText.vue'
import { anchorCommentCount } from '../utils/commentAnchors'

const props = defineProps({
  docId: { type: [Number, String], required: true },
  open: { type: Boolean, default: true }
})
const emit = defineEmits(['count', 'anchors'])

const items = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = 10
const loading = ref(true)
const submitting = ref(false)
const content = ref('')
const replyTo = ref(null)
const textarea = ref(null)
// 待评段落：由正文选区通过 folio:quote-comment 派发进来（anchor + quote）。
const pendingAnchor = ref('')
const pendingQuote = ref('')
const anchors = ref([])
// 段落评论筛选：''=全部，否则只看该 anchor 段落的讨论。
const anchorFilter = ref('')
const articleLevel = ref([])
const paragraphTotal = computed(() => anchorCommentCount({ anchors: anchors.value }))
const participants = computed(() => {
  const seen = new Map()
  const add = (user) => {
    const key = user?.username || user?.id
    if (key && !seen.has(key)) seen.set(key, user)
  }
  for (const item of items.value) {
    add(item.user)
    for (const reply of item.replies || []) add(reply.user)
  }
  return [...seen.values()]
})
// 段落分组标签：用引文首句做名字，没有引文就退回 anchor 前缀。
const anchorOptions = computed(() =>
  anchors.value.map((group) => ({
    anchor: group.anchor,
    label: String(group.quote || '').slice(0, 24) || `段落 ${String(group.anchor || '').slice(0, 8)}`,
    count: Array.isArray(group.comments) ? group.comments.length : 0
  }))
)
// 评论点赞按 id 维度禁点：一条在途不阻塞其他评论。ref(new Set()) 深层响应，has/add/delete 均触发更新。
const pendingLikeIds = ref(new Set())

async function load() {
  loading.value = true
  try {
    const data = await api.get(`/docs/${props.docId}/comments`, {
      page: page.value,
      pageSize,
      anchor: anchorFilter.value || undefined
    })
    items.value = data.items
    anchors.value = data.anchors || []
    articleLevel.value = data.articleLevel || []
    total.value = data.total
    emit('count', data.total)
    // 段落 anchor 列表上抛：正文据此给对应段落加高亮。
    emit('anchors', anchors.value.map((group) => group.anchor).filter(Boolean))
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

// 切到某段讨论：回第一页重新拉（服务端按 anchor 过滤根评论）。
function setAnchorFilter(anchor) {
  if (anchorFilter.value === anchor) return
  anchorFilter.value = anchor
  page.value = 1
  load()
}

function focusComposer() {
  nextTick(() => {
    textarea.value?.focus()
    textarea.value?.scrollIntoView({ block: 'center', behavior: 'smooth' })
  })
}

// 正文选中一段后浮按钮触发：设置待评段落并聚焦评论框。
function onQuoteComment(event) {
  const detail = event.detail || {}
  pendingAnchor.value = detail.anchor || ''
  pendingQuote.value = detail.quote || ''
  replyTo.value = null
  focusComposer()
  if (!auth.user) toast('登录后即可针对这段评论')
}

function cancelQuote() {
  pendingAnchor.value = ''
  pendingQuote.value = ''
}

onMounted(() => {
  window.addEventListener('folio:quote-comment', onQuoteComment)
})
onBeforeUnmount(() => window.removeEventListener('folio:quote-comment', onQuoteComment))

function startReply(comment) {
  if (!auth.user) {
    toast('登录后才能回复')
    return
  }
  replyTo.value = comment
  focusComposer()
}

function cancelReply() {
  replyTo.value = null
}

async function submit() {
  if (!auth.user) {
    toast('请先登录')
    return
  }
  if (submitting.value) return
  const text = content.value.trim()
  if (!text) {
    toast('写点什么再发布吧')
    return
  }
  submitting.value = true
  const wasReply = Boolean(replyTo.value)
  try {
    await api.post(`/docs/${props.docId}/comments`, {
      content: text,
      parentID: replyTo.value?.id ?? null,
      anchor: replyTo.value ? undefined : pendingAnchor.value || undefined,
      quote: replyTo.value ? undefined : pendingQuote.value || undefined
    })
    content.value = ''
    replyTo.value = null
    pendingAnchor.value = ''
    pendingQuote.value = '' 
    page.value = 1
    await load()
    toast(wasReply ? '回复已发布' : '评论已发布')
  } catch (err) {
    toastError(err)
  } finally {
    submitting.value = false
  }
}

async function toggleLike(comment) {
  if (!auth.user) {
    toast('登录后才能点赞')
    return
  }
  if (pendingLikeIds.value.has(comment.id)) return
  pendingLikeIds.value.add(comment.id)
  try {
    const data = await api.post(`/comments/${comment.id}/like`)
    comment.liked = data.liked
    comment.likeCount = data.likeCount
  } catch (err) {
    toastError(err)
  } finally {
    pendingLikeIds.value.delete(comment.id)
  }
}

async function remove(comment) {
  if (!(await confirmDialog({ title: '删除评论', message: '确定删除这条评论吗？', confirmText: '删除', danger: true }))) return
  try {
    await api.del(`/comments/${comment.id}`)
    if (items.value.length === 1 && page.value > 1) page.value -= 1
    await load()
    toast('评论已删除')
  } catch (err) {
    toastError(err)
  }
}

function canDelete(comment) {
  return auth.user && (auth.user.id === comment.user.id || auth.user.role === 'admin')
}

function changePage(p) {
  page.value = p
  load()
}

onMounted(load)
</script>

<template>
  <section id="comments" class="comment-section">
    <header class="section-head">
      <div class="comment-section-title">
        <h2>评论 <span v-if="total" class="count">{{ total }}</span></h2>
      </div>
      <div v-if="participants.length > 1" class="comment-participants">
        <AvatarGroup :users="participants" :max="5" :size="26" label="参与讨论的读者" />
        <span class="hint">{{ participants.length }} 人参与</span>
      </div>
    </header>

    <!-- 段落讨论：正文里选一段评论后，评论按段落归组在这条筛选条里切换。 -->
    <div v-if="anchorOptions.length" class="anchor-filter">
      <div class="anchor-filter-head">
        <span class="anchor-filter-label">段落讨论</span>
        <span class="hint">{{ anchorOptions.length }} 段 · {{ paragraphTotal }} 条</span>
      </div>
      <div class="anchor-filter-chips">
        <button
          type="button"
          class="tag"
          :class="{ 'tag--active': !anchorFilter }"
          @click="setAnchorFilter('')"
        >
          全部
        </button>
        <button
          v-for="option in anchorOptions"
          :key="option.anchor"
          type="button"
          class="tag tag--quote"
          :class="{ 'tag--active': anchorFilter === option.anchor }"
          @click="setAnchorFilter(option.anchor)"
        >
          {{ option.label }}
          <span class="tag-count">{{ option.count }}</span>
        </button>
      </div>
    </div>
    <p v-else-if="!loading && articleLevel.length && !items.length" class="hint anchor-empty-hint">
      还没有段落评论。在正文里选中一段文字，点浮出的「评这段」就能针对它讨论。
    </p>

    <div v-if="!open" class="comment-closed">
      作者关闭了这篇内容的评论。已有的讨论仍然可以阅读和点赞。
    </div>

    <form v-if="open && auth.user" class="comment-form" @submit.prevent="submit">
      <UserAvatar :username="auth.user.username" :nickname="auth.user.nickname" :size="38" />
      <div class="comment-form-main">
        <div v-if="replyTo" class="reply-banner">
          回复 <strong>@{{ replyTo.user.nickname }}</strong>
          <button type="button" @click="cancelReply">取消</button>
        </div>
        <div v-else-if="pendingQuote" class="quote-banner">
          <span>针对这段：</span>
          <q>{{ pendingQuote }}</q>
          <button type="button" @click="cancelQuote">取消</button>
        </div>
        <textarea
          ref="textarea"
          v-model="content"
          rows="3"
          maxlength="800"
          :placeholder="replyTo ? `回复 @${replyTo.user.nickname}…` : '写下你的想法…'"
        ></textarea>
        <div class="comment-form-foot">
          <span class="hint">{{ content.length }} / 800 · 用 @用户名 提及他人</span>
          <button class="btn btn-primary btn-sm" type="submit" :disabled="submitting">
            {{ submitting ? '发布中…' : replyTo ? '回复' : '发布' }}
          </button>
        </div>
      </div>
    </form>

    <div v-else-if="open" class="comment-login">
      <p>登录后可以评论、点赞和回复。</p>
      <RouterLink class="btn btn-ghost btn-sm" :to="{ path: '/login', query: { redirect: $route.fullPath } }">
        去登录
      </RouterLink>
    </div>

    <p v-if="loading" class="muted loading-line">正在加载评论…</p>
    <p v-else-if="!items.length" class="empty-inline">
      {{ anchorFilter ? '这一段还没有评论，说说你的看法吧。' : '还没有评论，来写下第一条吧。' }}
    </p>

    <div v-else class="comment-list">
      <article
        v-for="comment in items"
        :key="comment.id"
        class="comment"
        :class="{ 'comment--anchored': comment.anchor }"
      >
        <UserAvatar :username="comment.user.username" :nickname="comment.user.nickname" :size="38" />
        <div class="comment-main">
          <header class="comment-head">
            <RouterLink :to="`/u/${comment.user.username}`" class="comment-author">{{ comment.user.nickname }}</RouterLink>
            <span class="comment-time" :title="dateTimeShort(comment.createdAt)">{{ timeAgo(comment.createdAt) }}</span>
            <button
              v-if="comment.anchor"
              type="button"
              class="comment-anchor-chip"
              title="只看这一段的讨论"
              @click="setAnchorFilter(comment.anchor)"
            >
              段落评论
            </button>
          </header>
          <blockquote v-if="comment.quote" class="comment-quote">{{ comment.quote }}</blockquote>
          <p class="comment-body"><MentionText :text="comment.content" /></p>
          <div class="comment-actions">
            <button
              type="button"
              :class="{ active: comment.liked }"
              :disabled="pendingLikeIds.has(comment.id)"
              :aria-busy="pendingLikeIds.has(comment.id) || undefined"
              @click="toggleLike(comment)"
            >
              <Icon name="heart" :size="14" />
              <span>{{ comment.likeCount || '' }}</span>
            </button>
            <button v-if="open" type="button" @click="startReply(comment)">回复</button>
            <button v-if="canDelete(comment)" type="button" class="danger" @click="remove(comment)">删除</button>
          </div>

          <p
            v-if="comment.replyTotal > (comment.replies?.length || 0)"
            class="comment-replies-more"
          >
            共 {{ comment.replyTotal }} 条回复，这里展示前 {{ comment.replies.length }} 条。
          </p>
          <div v-if="comment.replies?.length" class="comment-replies">
            <article v-for="reply in comment.replies" :key="reply.id" class="comment comment--reply">
              <UserAvatar :username="reply.user.username" :nickname="reply.user.nickname" :size="30" />
              <div class="comment-main">
                <header class="comment-head">
                  <RouterLink :to="`/u/${reply.user.username}`" class="comment-author">{{ reply.user.nickname }}</RouterLink>
                  <span v-if="reply.replyToName" class="reply-to">回复 @{{ reply.replyToName }}</span>
                  <span class="comment-time" :title="dateTimeShort(reply.createdAt)">{{ timeAgo(reply.createdAt) }}</span>
                </header>
                <p class="comment-body"><MentionText :text="reply.content" /></p>
                <div class="comment-actions">
                  <button
                    type="button"
                    :class="{ active: reply.liked }"
                    :disabled="pendingLikeIds.has(reply.id)"
                    :aria-busy="pendingLikeIds.has(reply.id) || undefined"
                    @click="toggleLike(reply)"
                  >
                    <Icon name="heart" :size="14" />
                    <span>{{ reply.likeCount || '' }}</span>
                  </button>
                  <button v-if="open" type="button" @click="startReply(reply)">回复</button>
                  <button v-if="canDelete(reply)" type="button" class="danger" @click="remove(reply)">删除</button>
                </div>
              </div>
            </article>
          </div>
        </div>
      </article>
    </div>

    <Pagination :page="page" :total="total" :page-size="pageSize" @change="changePage" />
  </section>
</template>
