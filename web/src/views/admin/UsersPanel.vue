<script setup>
import { onMounted, reactive, ref } from 'vue'
import { api } from '../../api/client'
import { toast, toastError } from '../../stores/toast'
import { confirmDialog } from '../../stores/confirm'
import { timeAgo, dateTimeShort } from '../../utils/format'
import { useGuardedAsync } from '../../composables/useRequest'
import UserAvatar from '../../components/UserAvatar.vue'
import Icon from '../../components/Icon.vue'
import PasswordInput from '../../components/PasswordInput.vue'
import SelectBox from '../../components/SelectBox.vue'
import Pagination from '../../components/Pagination.vue'
import { LIST_PAGE_SIZE, reloadAfterRemove } from './shared'

const emit = defineEmits(['loaded'])

const { run: guardedRun } = useGuardedAsync()

const loading = ref(true)
const users = ref([])
const userQuery = ref('')
const userPage = ref(1)
const userTotal = ref(0)
const newUser = reactive({ username: '', nickname: '', email: '', password: '', role: 'user' })
const creatingUser = ref(false)
const savingRole = ref(0)

const roleOptions = [
  { value: 'user', label: '读者' },
  { value: 'admin', label: '管理员' }
]

// loadUsers 加载后台用户列表。
async function loadUsers(page = userPage.value) {
  userPage.value = page
  const { stale, value, error } = await guardedRun(({ signal }) =>
    api.get(
      '/admin/users',
      {
        page,
        q: userQuery.value.trim() || undefined,
        pageSize: LIST_PAGE_SIZE
      },
      { signal }
    )
  )
  if (stale) return
  if (error) {
    toastError(error)
  } else {
    users.value = value.items
    userTotal.value = value.total
  }
  loading.value = false
  emit('loaded')
}

// searchUsers 按关键词筛选用户。
function searchUsers() {
  userPage.value = 1
  loadUsers(1)
}

// createUser 由管理员创建用户。
async function createUser() {
  const username = newUser.username.trim()
  if (!/^[A-Za-z0-9_]{2,20}$/.test(username)) {
    toast('用户名需为 2-20 位字母、数字或下划线')
    return
  }
  if (newUser.password.length < 6) {
    toast('密码至少 6 位')
    return
  }
  creatingUser.value = true
  try {
    await api.post('/admin/users', {
      username,
      nickname: newUser.nickname.trim() || username,
      email: newUser.email.trim(),
      password: newUser.password,
      role: newUser.role
    })
    newUser.username = ''
    newUser.nickname = ''
    newUser.email = ''
    newUser.password = ''
    newUser.role = 'user'
    await loadUsers()
    toast('用户已创建')
  } catch (err) {
    toastError(err)
  } finally {
    creatingUser.value = false
  }
}

// updateRole 修改指定用户的角色。
async function updateRole(user, role) {
  const next = role
  if (!next || next === user.role) return
  savingRole.value = user.id
  try {
    await api.put(`/admin/users/${user.id}/role`, { role: next })
    user.role = next
    toast(next === 'admin' ? `已将 ${user.nickname} 设为管理员` : `已取消 ${user.nickname} 的管理员权限`)
  } catch (err) {
    toastError(err)
    await loadUsers()
  } finally {
    savingRole.value = 0
  }
}

// removeUser 删除指定用户。
async function removeUser(user) {
  if (!(await confirmDialog({ title: '删除用户', message: `删除用户 @${user.username} 及其全部内容？这个操作不可撤销。`, confirmText: '永久删除', danger: true }))) return
  try {
    await api.del(`/admin/users/${user.id}`)
    await reloadAfterRemove(users, userPage, loadUsers)
    toast('用户已删除')
  } catch (err) {
    toastError(err)
  }
}

onMounted(() => loadUsers(1))
</script>

<template>
  <div class="panel">
    <header class="panel-head panel-head--row">
      <div>
        <h2>用户列表</h2>
        <p>超级管理员可以设置管理员。管理员可以发布内容，但不能管理用户。</p>
      </div>
      <form class="admin-search" @submit.prevent="searchUsers">
        <input v-model="userQuery" type="search" placeholder="搜索用户名、昵称或邮箱" />
        <button class="btn btn-ghost btn-sm" type="submit">搜索</button>
      </form>
    </header>

    <div class="admin-user-tools admin-user-tools--single">
      <section class="admin-tool-card">
        <header class="admin-tool-head">
          <div>
            <h3>直接创建用户</h3>
            <p>不需要邮箱验证，适合帮朋友开账号。</p>
          </div>
        </header>
        <form class="create-user-form" @submit.prevent="createUser">
          <div class="form-row">
            <div class="field">
              <label for="new-user-name">用户名</label>
              <input id="new-user-name" v-model="newUser.username" maxlength="20" placeholder="字母、数字或下划线" />
            </div>
            <div class="field">
              <label for="new-user-nick">昵称</label>
              <input id="new-user-nick" v-model="newUser.nickname" maxlength="24" placeholder="可选" />
            </div>
          </div>
          <div class="form-row">
            <div class="field">
              <label for="new-user-email">邮箱</label>
              <input id="new-user-email" v-model="newUser.email" type="email" placeholder="可选" />
            </div>
            <div class="field">
              <label for="new-user-password">初始密码</label>
              <PasswordInput id="new-user-password" v-model="newUser.password" autocomplete="new-password" placeholder="至少 6 位" />
            </div>
          </div>
          <div class="form-row">
            <div class="field">
              <label for="new-user-role">角色</label>
              <SelectBox id="new-user-role" v-model="newUser.role" :options="roleOptions" />
            </div>
            <div class="form-actions">
              <button class="btn btn-primary btn-sm" type="submit" :disabled="creatingUser">
                {{ creatingUser ? '创建中…' : '创建用户' }}
              </button>
            </div>
          </div>
        </form>
      </section>
    </div>

    <p v-if="loading" class="muted loading-line">正在加载…</p>
    <div v-else class="admin-table admin-users-table">
      <div class="admin-table-head">
        <span>用户</span>
        <span>邮箱</span>
        <span>角色</span>
        <span>内容</span>
        <span>加入时间</span>
        <span></span>
      </div>
      <div v-for="user in users" :key="user.id" class="admin-table-row">
        <RouterLink :to="`/u/${user.username}`" class="admin-user" data-label="用户">
          <UserAvatar :username="user.username" :nickname="user.nickname" :size="34" />
          <span>
            <strong>{{ user.nickname }}</strong>
            <span>@{{ user.username }}</span>
          </span>
        </RouterLink>
        <span class="admin-email" data-label="邮箱">{{ user.email || '—' }}</span>
        <span class="admin-role-cell" data-label="角色">
          <template v-if="user.role === 'super_admin'">
            <span class="badge badge-admin">超级管理员</span>
          </template>
          <template v-else>
            <SelectBox
              class="role-select"
              :model-value="user.role"
              :options="roleOptions"
              :disabled="savingRole === user.id"
              @update:model-value="updateRole(user, $event)"
            />
          </template>
        </span>
        <span data-label="内容">{{ user.articles }} 文章 / {{ user.docs }} 文档</span>
        <span data-label="加入时间"><time :datetime="user.createdAt" :title="dateTimeShort(user.createdAt)">{{ timeAgo(user.createdAt) }}</time></span>
        <button
          v-if="user.role !== 'super_admin'"
          class="icon-btn danger"
          type="button"
          aria-label="删除用户"
          @click="removeUser(user)"
        >
          <Icon name="trash" :size="17" />
        </button>
        <span v-else class="hint">当前站点所有者</span>
      </div>
    </div>
    <Pagination v-if="!loading" :page="userPage" :total="userTotal" :page-size="LIST_PAGE_SIZE" @change="loadUsers" />
  </div>
</template>
