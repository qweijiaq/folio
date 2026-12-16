import { describe, expect, it, vi } from 'vitest'
import {
  createFailureGate,
  isModerationNotification,
  mergeMessagesById,
  isManualLoad,
  notificationIcon,
  notificationTarget,
  notificationText
} from './messages.js'

describe('mergeMessagesById', () => {
  it('同一 message.id 重复到达（WS 刷新与轮询交叠）只保留一条', () => {
    const existing = [{ id: 2, content: 'a' }, { id: 3, content: 'b' }]
    const incoming = [{ id: 2, content: 'a' }, { id: 4, content: 'c' }, { id: 3, content: 'b' }]
    expect(mergeMessagesById(existing, incoming).map((m) => m.id)).toEqual([2, 3, 4])
  })

  it('加载更早页按 id 升序合并到列表头部', () => {
    const existing = [{ id: 5 }, { id: 6 }]
    const older = [{ id: 3 }, { id: 5 }]
    expect(mergeMessagesById(existing, older).map((m) => m.id)).toEqual([3, 5, 6])
  })

  it('不改动入参数组', () => {
    const existing = [{ id: 1 }]
    const incoming = [{ id: 2 }]
    mergeMessagesById(existing, incoming)
    expect(existing).toHaveLength(1)
    expect(incoming).toHaveLength(1)
  })
})

describe('createFailureGate', () => {
  it('轮询连续失败只放行首次提示，恢复后再次放行', () => {
    const gate = createFailureGate()
    expect(gate.onFailure()).toBe(true)
    expect(gate.onFailure()).toBe(false)
    expect(gate.onFailure()).toBe(false)
    gate.onSuccess()
    expect(gate.onFailure()).toBe(true)
  })
})

describe('isManualLoad', () => {
  it('轮询（auto=true）失败不清空会话，手动加载失败才清空', () => {
    expect(isManualLoad(true)).toBe(false)
    expect(isManualLoad(false)).toBe(true)
    expect(isManualLoad(undefined)).toBe(true)
  })
})

describe('审核通知按类型分支', () => {
  const moderation = { id: 1, type: 'moderation', content: '你的留言已通过审核', actor: { username: 'weijia', nickname: '知微' } }

  it('moderation 被识别为审核结果通知，不套评论模板', () => {
    expect(isModerationNotification(moderation)).toBe(true)
    expect(isModerationNotification({ type: 'comment' })).toBe(false)
    expect(notificationText(moderation)).toBe('你的留言已通过审核')
    // 不会被渲染成「评论了你的文章」
    expect(notificationText(moderation)).not.toContain('评论了')
  })

  it('历史审核通知不再跳转到已下线的审核队列', () => {
    expect(notificationTarget(moderation)).toBe('')
  })

  it('审核通知用结果图标而不是评论气泡', () => {
    expect(notificationIcon(moderation)).toBe('check')
    expect(notificationIcon({ type: 'comment', actor: {} })).toBe('comment')
  })

  it('评论/关注等旧类型行为保持不变', () => {
    const comment = { type: 'comment', docID: 7, docKind: 'article', actor: { username: 'u' } }
    expect(notificationTarget(comment)).toBe('/articles/7')
    expect(notificationText(comment)).toBe('评论了你的文章')
    expect(notificationIcon(comment)).toBe('comment')
    const follow = { type: 'follow', actor: { username: 'u2' } }
    expect(notificationTarget(follow)).toBe('/u/u2')
    expect(notificationText(follow)).toBe('关注了你')
    expect(notificationIcon(follow)).toBe('follow')
    const access = { type: 'access_request' }
    expect(notificationTarget(access)).toBe('/admin?tab=requests')
    expect(notificationIcon(access)).toBe('lock')
  })
})
