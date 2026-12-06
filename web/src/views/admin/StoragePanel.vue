<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { useGuardedAsync } from '../../composables/useRequest'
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

async function loadStorage() {
  storageTestResult.value = { ok: null, message: '' }
  const { stale, value, error } = await guardedRun(({ signal }) => api.get('/admin/storage', undefined, { signal }))
  if (stale) return
  if (error) toastError(error)
  else applyStorageInfo(value.storage)
  loading.value = false
  emit('loaded')
}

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

onMounted(loadStorage)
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
  </div>
</template>
