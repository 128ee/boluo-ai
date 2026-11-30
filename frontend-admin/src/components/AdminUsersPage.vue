<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import axios from 'axios'
import message from 'ant-design-vue/es/message'

const props = defineProps({ token: { type: String, required: true } })
const loading = ref(false)
const items = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = 20
const keyword = ref('')
const status = ref('all')
const selectedUser = ref(null)
const detail = ref(null)
const drawerOpen = ref(false)
const saving = ref(false)
const filters = reactive({ delta: 0, note: '', password: '' })
const profileForm = reactive({ nickname: '', email_verified: false })
const supportNote = ref('')
const headers = computed(() => ({ 'X-Admin-Token': props.token }))

async function loadUsers() {
  loading.value = true
  try {
    const { data } = await axios.get('/api/admin/users', {
      headers: headers.value,
      params: { limit: pageSize, offset: (page.value - 1) * pageSize, q: keyword.value.trim(), status: status.value }
    })
    items.value = data.items || []
    total.value = data.total || 0
  } catch (error) {
    message.error(error.response?.data?.error || '加载用户失败')
  } finally { loading.value = false }
}

async function openUser(user) {
  selectedUser.value = user
  drawerOpen.value = true
  filters.delta = 0
  filters.note = ''
  filters.password = ''
  supportNote.value = ''
  try {
    const { data } = await axios.get(`/api/admin/users/${user.id}`, { headers: headers.value })
    detail.value = data
    selectedUser.value = data.user
    profileForm.nickname = data.user.nickname || ''
    profileForm.email_verified = Boolean(data.user.email_verified)
  } catch (error) {
    message.error(error.response?.data?.error || '加载用户详情失败')
  }
}

async function saveProfile() {
  if (!selectedUser.value) return
  saving.value = true
  try {
    await axios.put(`/api/admin/users/${selectedUser.value.id}/profile`, {
      nickname: profileForm.nickname,
      email_verified: profileForm.email_verified
    }, { headers: headers.value })
    selectedUser.value.nickname = profileForm.nickname.trim()
    selectedUser.value.email_verified = profileForm.email_verified
    if (detail.value) detail.value.user = { ...detail.value.user, ...selectedUser.value }
    message.success('用户资料已更新')
    await loadUsers()
  } catch (error) { message.error(error.response?.data?.error || '更新用户资料失败') }
  finally { saving.value = false }
}

async function updateStatus(nextStatus) {
  if (!selectedUser.value) return
  saving.value = true
  try {
    await axios.put(`/api/admin/users/${selectedUser.value.id}/status`, { status: nextStatus }, { headers: headers.value })
    selectedUser.value.status = nextStatus
    if (detail.value) detail.value.user.status = nextStatus
    message.success('账号状态已更新')
    await loadUsers()
  } catch (error) { message.error(error.response?.data?.error || '更新账号状态失败') }
  finally { saving.value = false }
}

async function adjustCredits() {
  if (!selectedUser.value || !filters.delta) return
  saving.value = true
  try {
    await axios.post(`/api/admin/users/${selectedUser.value.id}/credits`, { delta: Number(filters.delta), note: filters.note }, { headers: headers.value })
    filters.delta = 0
    filters.note = ''
    message.success('钻石余额已调整')
    await openUser(selectedUser.value)
    await loadUsers()
  } catch (error) { message.error(error.response?.data?.error || '调整钻石失败') }
  finally { saving.value = false }
}

async function resetPassword() {
  if (!selectedUser.value || filters.password.length < 6) {
    message.warning('新密码至少需要 6 位')
    return
  }
  saving.value = true
  try {
    await axios.put(`/api/admin/users/${selectedUser.value.id}/password`, { password: filters.password }, { headers: headers.value })
    filters.password = ''
    message.success('密码已重置')
  } catch (error) { message.error(error.response?.data?.error || '重置密码失败') }
  finally { saving.value = false }
}

async function addSupportNote() {
  if (!selectedUser.value || !supportNote.value.trim()) return
  saving.value = true
  try {
    await axios.post(`/api/admin/users/${selectedUser.value.id}/notes`, { content: supportNote.value.trim() }, { headers: headers.value })
    supportNote.value = ''
    await openUser(selectedUser.value)
    message.success('客服备注已保存')
  } catch (error) { message.error(error.response?.data?.error || '保存备注失败') }
  finally { saving.value = false }
}

async function revokeSessions() {
  if (!selectedUser.value) return
  saving.value = true
  try {
    await axios.post(`/api/admin/users/${selectedUser.value.id}/revoke-sessions`, {}, { headers: headers.value })
    message.success('该用户的全部登录会话已注销')
  } catch (error) { message.error(error.response?.data?.error || '注销会话失败') }
  finally { saving.value = false }
}

const formatTime = (value) => value ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '-'
const statusLabel = (value) => value === 'active' ? '正常' : value === 'banned' ? '封禁' : '已停用'
const statusColor = (value) => value === 'active' ? 'success' : value === 'banned' ? 'error' : 'default'

onMounted(loadUsers)
</script>

<template>
  <div class="users-page">
    <a-form layout="inline" class="user-filters" @finish="loadUsers">
      <a-form-item label="账号状态">
        <a-select v-model:value="status" style="width: 130px" :options="[
          { label: '全部', value: 'all' }, { label: '正常', value: 'active' },
          { label: '已停用', value: 'disabled' }, { label: '封禁', value: 'banned' }
        ]" @change="page = 1; loadUsers()" />
      </a-form-item>
      <a-form-item label="搜索">
        <a-input v-model:value="keyword" allow-clear placeholder="邮箱、昵称、用户 ID、邀请码" @press-enter="page = 1; loadUsers()" />
      </a-form-item>
      <a-form-item><a-button type="primary" :loading="loading" @click="page = 1; loadUsers()">查询</a-button></a-form-item>
    </a-form>

    <a-table :data-source="items" :loading="loading" :pagination="false" row-key="id" size="middle" :scroll="{ x: 1000 }">
      <a-table-column title="用户" key="account" :width="240">
        <template #default="{ record }"><div class="user-cell"><strong>{{ record.nickname || '-' }}</strong><span>{{ record.email }}</span></div></template>
      </a-table-column>
      <a-table-column title="ID" data-index="id" :width="90" />
      <a-table-column title="钻石" data-index="credits" :width="100" />
      <a-table-column title="状态" key="status" :width="110">
        <template #default="{ record }"><a-tag :color="statusColor(record.status)">{{ statusLabel(record.status) }}</a-tag></template>
      </a-table-column>
      <a-table-column title="邮箱验证" key="verified" :width="100">
        <template #default="{ record }">{{ record.email_verified ? '已验证' : '未验证' }}</template>
      </a-table-column>
      <a-table-column title="注册时间" key="created" :width="180">
        <template #default="{ record }">{{ formatTime(record.created_at) }}</template>
      </a-table-column>
      <a-table-column title="最后登录" key="login" :width="180">
        <template #default="{ record }">{{ formatTime(record.last_login_at) }}</template>
      </a-table-column>
      <a-table-column title="操作" key="action" :width="100" fixed="right">
        <template #default="{ record }"><a-button type="link" @click="openUser(record)">管理</a-button></template>
      </a-table-column>
    </a-table>
    <div class="user-pagination"><a-pagination v-model:current="page" :page-size="pageSize" :total="total" @change="loadUsers" /></div>

    <a-drawer v-model:open="drawerOpen" :title="selectedUser ? `用户管理 · ${selectedUser.email}` : '用户管理'" width="560">
      <template v-if="detail && selectedUser">
        <a-descriptions bordered size="small" :column="1">
          <a-descriptions-item label="用户 ID">{{ selectedUser.id }}</a-descriptions-item>
          <a-descriptions-item label="账号状态"><a-tag :color="statusColor(selectedUser.status)">{{ statusLabel(selectedUser.status) }}</a-tag></a-descriptions-item>
          <a-descriptions-item label="注册时间">{{ formatTime(selectedUser.created_at) }}</a-descriptions-item>
          <a-descriptions-item label="最后登录">{{ formatTime(selectedUser.last_login_at) }}</a-descriptions-item>
          <a-descriptions-item label="生成次数">{{ detail.stats?.generations || 0 }}</a-descriptions-item>
          <a-descriptions-item label="邀请人数">{{ detail.stats?.invitations || 0 }}</a-descriptions-item>
        </a-descriptions>

        <h3>账号操作</h3>
        <div class="account-actions">
          <a-button v-if="selectedUser.status === 'active'" danger :loading="saving" @click="updateStatus('disabled')">停用账号</a-button>
          <a-button v-else type="primary" :loading="saving" @click="updateStatus('active')">恢复账号</a-button>
          <a-button v-if="selectedUser.status !== 'banned'" danger ghost :loading="saving" @click="updateStatus('banned')">封禁账号</a-button>
          <a-popconfirm title="强制注销该用户的全部登录会话？" @confirm="revokeSessions"><a-button :loading="saving">强制注销会话</a-button></a-popconfirm>
        </div>

        <h3>客服备注</h3>
        <a-list size="small" :data-source="detail.notes || []" bordered>
          <template #renderItem="{ item }"><a-list-item><div class="note-item"><span>{{ item.content }}</span><small>{{ item.operator_id }} · {{ formatTime(item.created_at) }}</small></div></a-list-item></template>
          <template #emptyText>暂无客服备注</template>
        </a-list>
        <a-form layout="vertical" class="note-form">
          <a-form-item><a-textarea v-model:value="supportNote" :rows="3" :maxlength="2000" placeholder="记录用户反馈或处理进展" /></a-form-item>
          <a-button type="primary" :loading="saving" :disabled="!supportNote.trim()" @click="addSupportNote">添加备注</a-button>
        </a-form>

        <h3>用户资料</h3>
        <a-form layout="vertical">
          <a-form-item label="昵称"><a-input v-model:value="profileForm.nickname" maxlength="100" /></a-form-item>
          <a-form-item label="邮箱已验证"><a-switch v-model:checked="profileForm.email_verified" /></a-form-item>
          <a-button type="primary" :loading="saving" @click="saveProfile">保存资料</a-button>
        </a-form>

        <h3>调整钻石</h3>
        <p class="balance-line">当前余额 <strong>{{ selectedUser.credits }}</strong></p>
        <a-form layout="vertical">
          <a-form-item label="变更数量，负数表示扣减"><a-input-number v-model:value="filters.delta" :min="-100000000" :max="100000000" style="width: 100%" /></a-form-item>
          <a-form-item label="操作备注"><a-input v-model:value="filters.note" maxlength="255" /></a-form-item>
          <a-button type="primary" :loading="saving" :disabled="!filters.delta" @click="adjustCredits">确认调整</a-button>
        </a-form>

        <h3>重置密码</h3>
        <a-input-password v-model:value="filters.password" placeholder="输入新密码，至少 6 位" />
        <a-button class="password-button" :loading="saving" @click="resetPassword">设置新密码</a-button>

        <h3>最近钻石流水</h3>
        <a-table :data-source="detail.transactions || []" :pagination="false" row-key="id" size="small" :scroll="{ y: 260 }">
          <a-table-column title="时间" key="time" :width="150"><template #default="{ record }">{{ formatTime(record.created_at) }}</template></a-table-column>
          <a-table-column title="变更" data-index="delta" :width="70" />
          <a-table-column title="余额" data-index="balance_after" :width="70" />
          <a-table-column title="备注" data-index="note" />
        </a-table>
      </template>
      <a-skeleton v-else active />
    </a-drawer>
  </div>
</template>

<style scoped>
.users-page { background: #fff; padding: 16px; border: 1px solid #edf1f7; }
.user-filters { margin-bottom: 16px; }
.user-cell { display: flex; flex-direction: column; gap: 3px; }
.user-cell span { color: rgba(0, 0, 0, .55); font-size: 12px; }
.user-pagination { display: flex; justify-content: flex-end; margin-top: 16px; }
.account-actions { display: flex; flex-wrap: wrap; gap: 8px; }
.balance-line { color: rgba(0, 0, 0, .55); }
.balance-line strong { color: rgba(0, 0, 0, .88); font-size: 18px; }
.password-button { margin-top: 8px; }
h3 { margin: 24px 0 12px; font-size: 15px; }
.note-item { display: flex; flex-direction: column; gap: 4px; width: 100%; }
.note-item small { color: rgba(0, 0, 0, .55); }
.note-form { margin-top: 12px; }
</style>
