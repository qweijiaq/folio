<script setup>
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { useGuardedAsync } from '../../composables/useRequest'
import { confirmDialog } from '../../stores/confirm'
import PasswordInput from '../../components/PasswordInput.vue'
import SelectBox from '../../components/SelectBox.vue'

const emit = defineEmits(['loaded'])

const { run: guardedRun } = useGuardedAsync()

const loading = ref(true)
const savingStorage = ref(false)
const testingStorage = ref(false)
const storageTestResult = ref({ ok: null, message: '' })
const storageForm = reactive({
  provider: 'local',
  qiniuAccessKey: '',
  qiniuSecretKey: '',
  qiniuBucket: '',
  qiniuDomain: '',
  qiniuRegion: '',
  qiniuPrefix: 'folio'
})
// 本地 → 七牛的迁移：范围选择 + 后台任务轮询进度。
const migrateScope = ref('all')
const migrateScopes = [
  { value: 'all', label: '全部（图片+媒体+附件）' },
  { value: 'images', label: '仅图片' },
  { value: 'media', label: '仅历史媒体' },
  { value: 'attachments', label: '仅附件' }
]
const migrateJob = reactive({ running: false, total: 0, done: 0, failed: 0, migrated: 0, endedAt: null, lastError: '' })
const migrating = ref(false)
let migrateTimer = 0

const migratePercent = computed(() => (migrateJob.total ? Math.round((migrateJob.done / migrateJob.total) * 100) : 0))
const canMigrate = computed(() => storageInfo.active === 'qiniu' && !migrateJob.running)

// applyMigrateJob 用最新迁移任务状态更新界面。
function applyMigrateJob(job = {}) {
  Object.assign(migrateJob, {
    running: Boolean(job.running),
    total: Number(job.total) || 0,
    done: Number(job.done) || 0,
    failed: Number(job.failed) || 0,
    migrated: Number(job.migrated) || 0,
    endedAt: job.endedAt || null,
    lastError: job.lastError || ''
  })
}

// pollMigrate 轮询本地到云存储的迁移进度。
async function pollMigrate() {
  try {
    const data = await api.get('/admin/storage/migrate/status')
    applyMigrateJob(data.job)
    if (migrateJob.running) {
      migrateTimer = window.setTimeout(pollMigrate, 1000)
    } else {
      migrating.value = false
      if (migrateJob.failed) toast(`迁移结束：成功 ${migrateJob.migrated}，失败 ${migrateJob.failed}`, 'error')
      else if (migrateJob.total) toast(`迁移完成：${migrateJob.migrated} 个文件已上七牛`)
    }
  } catch (err) {
    migrating.value = false
    toastError(err)
  }
}

// startMigrate 启动存储迁移任务。
async function startMigrate() {
  if (!canMigrate.value) return
  const label = migrateScopes.find((item) => item.value === migrateScope.value)?.label || migrateScope.value
  if (!(await confirmDialog({
    title: '迁移历史资源到七牛',
    message: `将把本地已选范围（${label}）的文件上传到七牛并改写正文引用，过程只新增记录、不删除本地文件。确定开始？`,
    confirmText: '开始迁移'
  }))) return
  migrating.value = true
  try {
    const data = await api.post('/admin/storage/migrate', { scope: migrateScope.value })
    applyMigrateJob(data.job)
    pollMigrate()
  } catch (err) {
    migrating.value = false
    toastError(err)
  }
}

const storageInfo = reactive({
  provider: 'local',
  active: 'local',
  source: 'none',
  configured: false,
  hasAccessKey: false,
  hasSecretKey: false,
  qiniuBucket: '',
  qiniuDomain: '',
  qiniuRegion: '',
  qiniuPrefix: 'folio',
  localUploadDir: ''
})

const storageSourceLabel = computed(() => ({
  env: '环境变量',
  database: '网页设置',
  none: '未配置'
}[storageInfo.source] || '未配置'))
const storageActiveLabel = computed(() => (storageInfo.active === 'qiniu' ? '七牛云' : '本地磁盘'))
const storageProviderOptions = [
  { value: 'local', label: '本地磁盘' },
  { value: 'qiniu', label: '七牛云对象存储' }
]
const storageRegionOptions = [
  { value: '', label: '自动识别' },
  { value: 'z0', label: 'z0 · 华东' },
  { value: 'cn-east-2', label: 'cn-east-2 · 浙江' },
  { value: 'z1', label: 'z1 · 华北' },
  { value: 'z2', label: 'z2 · 华南' },
  { value: 'na0', label: 'na0 · 北美' },
  { value: 'as0', label: 'as0 · 新加坡' }
]

onBeforeUnmount(() => {
  if (migrateTimer) window.clearTimeout(migrateTimer)
})

// applyStorageInfo 将存储配置状态填入表单。
function applyStorageInfo(storage = {}) {
  Object.assign(storageInfo, {
    provider: storage.provider || 'local',
    active: storage.active || 'local',
    source: storage.source || 'none',
    configured: Boolean(storage.configured),
    hasAccessKey: Boolean(storage.hasAccessKey),
    hasSecretKey: Boolean(storage.hasSecretKey),
    qiniuBucket: storage.qiniuBucket || '',
    qiniuDomain: storage.qiniuDomain || '',
    qiniuRegion: storage.qiniuRegion || '',
    qiniuPrefix: storage.qiniuPrefix || 'folio',
    localUploadDir: storage.localUploadDir || ''
  })
  storageForm.provider = storageInfo.provider
  storageForm.qiniuBucket = storageInfo.qiniuBucket
  storageForm.qiniuDomain = storageInfo.qiniuDomain
  storageForm.qiniuRegion = storageInfo.qiniuRegion
  storageForm.qiniuPrefix = storageInfo.qiniuPrefix
  storageForm.qiniuAccessKey = ''
  storageForm.qiniuSecretKey = ''
}

// loadStorage 加载存储配置状态。
async function loadStorage() {
  storageTestResult.value = { ok: null, message: '' }
  const { stale, value, error } = await guardedRun(({ signal }) => api.get('/admin/storage', undefined, { signal }))
  if (stale) return
  if (error) toastError(error)
  else applyStorageInfo(value.storage)
  loading.value = false
  emit('loaded')
}

// storagePayload 组装保存存储设置所需的请求体。
function storagePayload() {
  return {
    provider: storageForm.provider,
    qiniuAccessKey: storageForm.qiniuAccessKey,
    qiniuSecretKey: storageForm.qiniuSecretKey,
    qiniuBucket: storageForm.qiniuBucket,
    qiniuDomain: storageForm.qiniuDomain,
    qiniuRegion: storageForm.qiniuRegion,
    qiniuPrefix: storageForm.qiniuPrefix
  }
}

// validateStorageForm 校验存储表单并返回错误信息。
function validateStorageForm() {
  if (storageForm.provider !== 'qiniu') return true
  if (!storageForm.qiniuAccessKey.trim() && !storageInfo.hasAccessKey) {
    toast('请填写七牛 AccessKey')
    return false
  }
  if (!storageForm.qiniuSecretKey.trim() && !storageInfo.hasSecretKey) {
    toast('请填写七牛 SecretKey')
    return false
  }
  if (!storageForm.qiniuBucket.trim()) {
    toast('请填写七牛空间名')
    return false
  }
  if (!storageForm.qiniuDomain.trim()) {
    toast('请填写七牛绑定域名')
    return false
  }
  return true
}

// saveStorage 保存存储配置。
async function saveStorage() {
  if (!validateStorageForm()) return
  savingStorage.value = true
  try {
    const data = await api.put('/admin/storage', storagePayload())
    applyStorageInfo(data.storage)
    storageTestResult.value = { ok: null, message: '' }
    toast(storageInfo.provider === 'qiniu' ? '已切换到七牛云存储' : '已切换到本地存储')
  } catch (err) {
    toastError(err)
  } finally {
    savingStorage.value = false
  }
}

// testStorage 测试当前存储配置是否可写。
async function testStorage() {
  if (!validateStorageForm()) return
  testingStorage.value = true
  storageTestResult.value = { ok: null, message: '' }
  try {
    const data = await api.post('/admin/storage/test', storagePayload())
    storageTestResult.value = { ok: true, message: data.message || '连接成功' }
  } catch (err) {
    storageTestResult.value = { ok: false, message: err.message || '连接失败' }
  } finally {
    testingStorage.value = false
  }
}

watch(storageForm, () => {
  if (storageTestResult.value.message) storageTestResult.value = { ok: null, message: '' }
}, { deep: true })

onMounted(() => {
  loadStorage()
  // 进页面时若已有迁移在跑（之前离开过），接着轮询进度。
  api
    .get('/admin/storage/migrate/status')
    .then((data) => {
      applyMigrateJob(data.job)
      if (migrateJob.running) pollMigrate()
    })
    .catch(() => {})
})
</script>

<template>
  <div class="panel">
    <header class="panel-head">
      <h2>图片存储</h2>
      <p>新上传的图片可以写入本地磁盘或七牛云。切换只影响之后的图片，历史图片仍按各自记录的方式访问。</p>
    </header>

    <p v-if="loading" class="muted loading-line">正在加载存储设置…</p>
    <form v-else class="settings-form" @submit.prevent="saveStorage">
      <div class="storage-current">
        <span class="badge">{{ storageActiveLabel }}生效中</span>
        <span>配置来源：{{ storageSourceLabel }}</span>
        <span v-if="storageInfo.source === 'env'" class="hint">保存后会以网页设置为准，环境变量仅作为首次启动的默认值。</span>
      </div>

      <div class="field">
        <label for="storage-provider">新图片存放位置</label>
        <SelectBox id="storage-provider" v-model="storageForm.provider" :options="storageProviderOptions" />
      </div>

      <template v-if="storageForm.provider === 'qiniu'">
        <div class="form-row">
          <div class="field">
            <label for="storage-access">AccessKey</label>
            <PasswordInput
              id="storage-access"
              v-model="storageForm.qiniuAccessKey"
              autocomplete="off"
              :placeholder="storageInfo.hasAccessKey ? '已配置，留空保持不变' : '七牛 AccessKey'"
            />
          </div>
          <div class="field">
            <label for="storage-secret">SecretKey</label>
            <PasswordInput
              id="storage-secret"
              v-model="storageForm.qiniuSecretKey"
              autocomplete="off"
              :placeholder="storageInfo.hasSecretKey ? '已配置，留空保持不变' : '七牛 SecretKey'"
            />
          </div>
        </div>

        <div class="form-row">
          <div class="field">
            <label for="storage-bucket">空间名</label>
            <input id="storage-bucket" v-model="storageForm.qiniuBucket" maxlength="128" placeholder="your-bucket" />
          </div>
          <div class="field">
            <label for="storage-domain">绑定域名</label>
            <input id="storage-domain" v-model="storageForm.qiniuDomain" maxlength="255" placeholder="https://image.example.com" />
          </div>
        </div>

        <div class="form-row">
          <div class="field">
            <label for="storage-region">区域</label>
            <SelectBox id="storage-region" v-model="storageForm.qiniuRegion" :options="storageRegionOptions" />
          </div>
          <div class="field">
            <label for="storage-prefix">对象前缀</label>
            <input id="storage-prefix" v-model="storageForm.qiniuPrefix" maxlength="64" placeholder="folio" />
          </div>
        </div>

        <p class="hint">
          密钥会使用站点 <code>FOLIO_SECRET</code> 加密后保存，接口不会回显。Bucket 需要是公开读空间；域名只填主机名，可以带 <code>https://</code>。
        </p>
        <div
          v-if="storageTestResult.message"
          class="storage-test-result"
          :class="storageTestResult.ok ? 'is-ok' : 'is-error'"
        >
          {{ storageTestResult.message }}
        </div>
      </template>
      <template v-else>
        <div class="storage-local-note">
          <strong>本地磁盘</strong>
          <span>新图片保存到 <code>{{ storageInfo.localUploadDir || 'FOLIO_UPLOAD_DIR' }}</code>，通过 <code>/uploads/*</code> 访问。</span>
        </div>
        <!-- 本地存储的代价要提前说清楚：容器重建 / 换机时 uploads 卷若没挂好，图片就没了。
             过去这里只写「保存到本地」，用户以为和对象存储等价。 -->
        <p class="storage-warning" role="note">
          本地磁盘不会自动异地备份：容器重建或换机时若没有挂载
          <code>uploads</code> 卷，图片会一并丢失。正式站建议切换到对象存储，并按
          <code>docs/BACKUP.md</code> 定期备份。
        </p>
      </template>

      <div class="form-actions">
        <button
          v-if="storageForm.provider === 'qiniu'"
          class="btn btn-ghost btn-sm"
          type="button"
          :disabled="testingStorage"
          @click="testStorage"
        >
          {{ testingStorage ? '测试中…' : '测试连接' }}
        </button>
        <button class="btn btn-primary btn-sm" type="submit" :disabled="savingStorage">
          {{ savingStorage ? '保存中…' : '保存并切换' }}
        </button>
      </div>
    </form>

    <!-- 历史资源一次性迁移：只在七牛生效时可用；只新增不删除本地文件。 -->
    <section v-if="!loading" class="storage-migrate">
      <header class="storage-migrate-head">
        <div>
          <h3>迁移历史资源到七牛</h3>
          <p class="hint">
            切换存储只影响新上传；这里把本地已有的图片、历史媒体与附件一次性上传到七牛，
            并把正文里的本地图片地址改写成七牛地址。本地文件不会被删除。
          </p>
        </div>
      </header>

      <p v-if="!canMigrate && !migrateJob.running" class="hint storage-migrate-hint">
        先把上面的存储切换为「七牛云对象存储」并保存，迁移才会可用。
      </p>

      <div class="storage-migrate-controls">
        <SelectBox
          id="migrate-scope"
          v-model="migrateScope"
          :options="migrateScopes"
          aria-label="迁移范围"
          :disabled="migrateJob.running"
        />
        <button
          class="btn btn-primary btn-sm"
          type="button"
          :disabled="!canMigrate || migrating"
          @click="startMigrate"
        >
          {{ migrateJob.running ? '迁移中…' : '开始迁移' }}
        </button>
      </div>

      <div v-if="migrateJob.total || migrateJob.running" class="storage-migrate-progress">
        <div class="storage-migrate-bar">
          <span :style="{ width: migratePercent + '%' }"></span>
        </div>
        <p class="hint">
          {{ migrateJob.done }} / {{ migrateJob.total }} · 成功 {{ migrateJob.migrated }} · 失败 {{ migrateJob.failed }}
          <template v-if="migrateJob.running"> · 迁移中，可离开本页，回来会继续显示进度</template>
          <template v-else-if="migrateJob.endedAt"> · 已结束</template>
        </p>
        <p v-if="migrateJob.lastError" class="form-error">最近一条失败：{{ migrateJob.lastError }}</p>
      </div>
    </section>
  </div>
</template>
