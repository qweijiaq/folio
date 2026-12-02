// 批量发布续传游标：纯状态机，Publish.vue 持有一个实例按轮次驱动，方便单测。
// 每轮发布用一个 batchId 派生幂等键（batchId + '-' + 章节下标/目录名），服务端按
// (作者, dedupe_key) 合并重复创建（内容有改动时以新载荷覆盖旧文档）；失败中断后
// 下一轮沿用同一 batchId 从失败章节续跑。

export function createBatchCursor() {
  return { batchId: '', failedAt: -1, created: 0 }
}

// 开启一轮批量发布：上一轮有失败位置且批次未丢，则沿用同一 batchId、从失败章节
// 续跑（此前完成的章节数计入 created）；否则生成新 batchId 从第 0 章开始。
// 返回本轮起点章节下标。
export function beginBatchRun(cursor, generateId) {
  const resume = Boolean(cursor.batchId) && cursor.failedAt >= 0
  if (!resume) cursor.batchId = generateId()
  const from = resume ? cursor.failedAt : 0
  cursor.failedAt = -1
  cursor.created = from
  return from
}

// 章节请求携带的幂等键。
export function chapterDedupeKey(cursor, index) {
  return `${cursor.batchId}-${index}`
}

// 目录节点（root/section）请求携带的幂等键，防止假失败重试重复建目录。
export function scopeDedupeKey(cursor, name) {
  return `${cursor.batchId}-${name}`
}

// 单章成功：服务端 dedupe 合并（超时假失败后的重放）返回 deduped 时不再累加计数。
export function markChapterCreated(cursor, response) {
  if (response && response.deduped) return cursor
  cursor.created += 1
  return cursor
}

// 单章失败：记下失败位置，按钮变"从第 N 章重试"，下一轮从这里续传。
export function markChapterFailed(cursor, index) {
  cursor.failedAt = index
  return cursor
}

// 整批成功后清批，下一次发布重新开批。
export function finishBatchRun(cursor) {
  cursor.batchId = ''
  cursor.failedAt = -1
  cursor.created = 0
  return cursor
}
