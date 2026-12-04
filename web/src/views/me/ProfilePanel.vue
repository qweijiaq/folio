<script setup>
// 资料设置面板：昵称/简介走 /me，身份四字段走 /me/settings。
// 两个接口分开是因为身份字段是公开信息、隐私开关在另一个面板整体提交，
// 混在 /me 里会让保存资料时顺手改动隐私。
import { onMounted, reactive, ref } from 'vue'
import { api } from '../../api/client'
import { auth, refreshMe } from '../../stores/auth'
import { toast, toastError } from '../../stores/toast'
import UserAvatar from '../../components/UserAvatar.vue'
import { applySketchCursor, setSketchCursor, sketchCursor } from '../../composables/useSketchCursor'
import { setDynamicCover, setFestivalDecor, ui } from '../../stores/ui'
import { clearOfflineCaches } from '../../composables/useServiceWorker'

async function clearOffline() {
  const ok = await clearOfflineCaches()
  toast(ok ? '离线缓存已清理' : '当前环境不支持离线缓存')
}

const emit = defineEmits(['loaded'])

const profileForm = reactive({ nickname: '', bio: '' })
const identityForm = reactive({ title: '', company: '', location: '', githubURL: '' })
const savingProfile = ref(false)
const savingIdentity = ref(false)

function fillProfile() {
  if (!auth.user) return
  profileForm.nickname = auth.user.nickname || ''
  profileForm.bio = auth.user.bio || ''
}

async function fillIdentity() {
  try {
    const data = await api.get('/me/settings')
    const setting = data.settings || {}
    identityForm.title = setting.title || ''
    identityForm.company = setting.company || ''
    identityForm.location = setting.location || ''
    identityForm.githubURL = setting.githubURL || ''
  } catch (err) {
    toastError(err)
  }
}

async function saveProfile() {
  savingProfile.value = true
  try {
    await api.put('/me', {
      nickname: profileForm.nickname,
      bio: profileForm.bio
    })
    await refreshMe()
    fillProfile()
    toast('资料已保存')
  } catch (err) {
    toastError(err)
  } finally {
    savingProfile.value = false
  }
}

async function saveIdentity() {
  savingIdentity.value = true
  try {
    const data = await api.put('/me/settings', {
      title: identityForm.title.trim(),
      company: identityForm.company.trim(),
      location: identityForm.location.trim(),
      githubURL: identityForm.githubURL.trim()
    })
    // 回填服务端结果：非 http(s) 链接会被清空，界面要跟上而不是留着用户输入。
    const setting = data.settings || {}
    identityForm.title = setting.title || ''
    identityForm.company = setting.company || ''
    identityForm.location = setting.location || ''
    identityForm.githubURL = setting.githubURL || ''
    toast('身份信息已保存')
  } catch (err) {
    toastError(err)
  } finally {
    savingIdentity.value = false
  }
}

onMounted(async () => {
  fillProfile()
  emit('loaded')
  // 身份字段依赖网络，放在 loaded 之后拉取，避免拖慢首个 tab 的遮罩揭开。
  await fillIdentity()
})
</script>

<template>
  <div class="panel">
    <header class="panel-head">
      <h2>资料设置</h2>
      <p>头像会根据用户名自动生成，所以只需要维护文字资料。</p>
    </header>
    <div class="profile-setting">
      <div class="profile-setting-avatar">
        <UserAvatar :username="auth.user.username" :nickname="profileForm.nickname" :size="88" />
        <span>自动生成的头像</span>
      </div>
      <form class="profile-form" @submit.prevent="saveProfile">
        <div class="form-row">
          <div class="field">
            <label>用户名</label>
            <input :value="auth.user.username" type="text" disabled />
            <span class="hint">用户名不可修改</span>
          </div>
          <div class="field">
            <label for="me-nickname">昵称</label>
            <input id="me-nickname" v-model="profileForm.nickname" type="text" maxlength="24" />
          </div>
        </div>
        <div class="field">
          <label for="me-bio">简介</label>
          <textarea id="me-bio" v-model="profileForm.bio" rows="3" maxlength="120" placeholder="一句话介绍自己…"></textarea>
          <span class="hint">{{ profileForm.bio.length }} / 120</span>
        </div>
        <div class="form-actions">
          <button class="btn btn-primary btn-sm" type="submit" :disabled="savingProfile">
            {{ savingProfile ? '保存中…' : '保存资料' }}
          </button>
        </div>
      </form>
    </div>

    <form class="email-bind" @submit.prevent="saveIdentity">
      <header>
        <h3>身份</h3>
        <p>公开主页与「关于」页会展示这些信息。一句话身份比头衔更容易被记住。</p>
      </header>
      <div class="field">
        <label for="me-title">一句话身份</label>
        <input id="me-title" v-model="identityForm.title" maxlength="64" placeholder="例如：独立开发者 · Go / Vue" />
        <span class="hint">{{ identityForm.title.length }} / 64</span>
      </div>
      <div class="form-row">
        <div class="field">
          <label for="me-company">在做的事 <span class="hint">可选</span></label>
          <input id="me-company" v-model="identityForm.company" maxlength="64" placeholder="例如：一个人的公司" />
        </div>
        <div class="field">
          <label for="me-location">所在城市 <span class="hint">可选</span></label>
          <input id="me-location" v-model="identityForm.location" maxlength="64" placeholder="例如：杭州" />
        </div>
      </div>
      <div class="field">
        <label for="me-github">GitHub <span class="hint">可选</span></label>
        <input id="me-github" v-model="identityForm.githubURL" maxlength="200" placeholder="https://github.com/…" />
        <span class="hint">链接只接受 http:// 或 https:// 开头，其他协议保存时会自动清空。</span>
      </div>
      <div class="form-actions">
        <button class="btn btn-primary btn-sm" type="submit" :disabled="savingIdentity">
          {{ savingIdentity ? '保存中…' : '保存身份' }}
        </button>
      </div>
    </form>

    <!-- 实验性外观开关：默认关闭，只影响本机（localStorage），触屏设备自动不生效。 -->
    <section class="profile-experimental">
      <header>
        <h3>实验性</h3>
        <p>只影响你自己的浏览体验，不会同步给其他人。</p>
      </header>
      <label class="switch-row">
        <input
          type="checkbox"
          :checked="sketchCursor.enabled"
          @change="setSketchCursor($event.target.checked)"
        />
        <span>手绘光标（实验性）</span>
        <span class="hint">把鼠标箭头换成手绘铅笔；输入框仍是普通光标。默认关闭。</span>
      </label>
      <label class="switch-row">
        <input
          type="checkbox"
          :checked="ui.dynamicCover"
          @change="setDynamicCover($event.target.checked)"
        />
        <span>动态封面（按时段配色）</span>
        <span class="hint">封面底色随早晚微调，文字不变。默认关闭，保持「同一篇永远同一张封面」。</span>
      </label>
      <label class="switch-row">
        <input
          type="checkbox"
          :checked="ui.festivalDecor"
          @change="setFestivalDecor($event.target.checked)"
        />
        <span>节日装饰</span>
        <span class="hint">开启后，命中节日的日期会在页面角落显示一枚小装饰。默认关闭。</span>
      </label>
      <div class="switch-row">
        <button type="button" class="btn btn-ghost btn-sm" @click="clearOffline">清理离线缓存</button>
        <span class="hint">清掉已缓存的文章与静态资源；下次访问会重新下载。</span>
      </div>
    </section>
  </div>
</template>
