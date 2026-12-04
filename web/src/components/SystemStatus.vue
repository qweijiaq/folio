<script setup>
import { computed, onMounted, ref } from 'vue'

// 系统自检：把 /api/health 的四项状态翻成访客能懂的四个状态卡。
// 接口只给聚合值（up/down/off、存储模式、运行时长），绝不展示路径、IP、SMTP 或 Redis 地址。
const health = ref(null)

onMounted(async () => {
  try {
    // 直接 fetch：DB 挂掉时 /api/health 返回 503，但响应体仍带可读的 dbStatus，
    // api 客户端把非 2xx 一律当错误抛出、读不到 body，这里必须自己读。
    const res = await fetch('/api/health', { headers: { Accept: 'application/json' } })
    health.value = await res.json().catch(() => null)
  } catch {
    health.value = null
  }
})

function toneOf(up, off) {
  if (off) return 'muted'
  return up ? 'ok' : 'down'
}

const cards = computed(() => {
  const h = health.value || {}
  const up = Boolean(h.ok)
  const dbUp = h.dbStatus === 'up'
  const redisOff = h.redis === 'off'
  const redisUp = h.redis === 'up'
  const known = Boolean(health.value)
  const storage = h.storage === 'qiniu' ? '对象存储（七牛）' : h.storage === 'local' ? '本地磁盘' : '—'
  const modeLabel = h.mode === 'demo' ? '演示模式' : h.mode === 'memory' ? '内存库' : h.mode === 'mysql' ? 'MySQL' : 'SQLite'
  return [
    {
      key: 'service',
      label: '服务',
      tone: up ? 'ok' : 'down',
      text: known ? (up ? '运行中' : '异常') : '不可用',
      note: `已运行 ${formatUptime(h.uptimeSeconds)}`
    },
    {
      key: 'db',
      label: '数据库',
      tone: toneOf(dbUp, false),
      text: dbUp ? '连接正常' : '不可用',
      note: modeLabel
    },
    {
      key: 'cache',
      label: '缓存',
      tone: redisOff ? 'muted' : toneOf(redisUp, false),
      text: redisOff ? '未启用' : redisUp ? '连接正常' : '不可用',
      note: redisOff ? '可选的加速层' : 'Redis'
    },
    {
      key: 'storage',
      label: '存储',
      tone: known ? 'ok' : 'down',
      text: known ? '可用' : '不可用',
      note: storage
    }
  ]
})

function formatUptime(seconds) {
  const total = Number(seconds) || 0
  if (total <= 0) return '—'
  const days = Math.floor(total / 86400)
  const hours = Math.floor((total % 86400) / 3600)
  const minutes = Math.floor((total % 3600) / 60)
  if (days > 0) return `${days} 天 ${hours} 小时`
  if (hours > 0) return `${hours} 小时 ${minutes} 分`
  return `${Math.max(1, minutes)} 分钟`
}
</script>

<template>
  <div class="system-status">
    <dl class="system-status-grid">
      <div v-for="card in cards" :key="card.key" class="system-status-card" :class="`is-${card.tone}`">
        <span class="system-status-dot" aria-hidden="true"></span>
        <div>
          <dt>{{ card.label }}</dt>
          <dd>{{ card.text }}</dd>
          <p>{{ card.note }}</p>
        </div>
      </div>
    </dl>
    <p class="system-status-foot">
      状态来自 <code>/api/health</code> 的实时探测，只公开聚合结果，不含内部地址与凭据。
    </p>
  </div>
</template>
