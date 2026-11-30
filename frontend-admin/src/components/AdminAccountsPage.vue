<script setup>
import { computed, onMounted, reactive, ref } from 'vue'
import axios from 'axios'
import message from 'ant-design-vue/es/message'

const props = defineProps({ token: { type: String, required: true } })
const headers = computed(() => ({ 'X-Admin-Token': props.token }))
const loading = ref(false)
const actionLoading = ref('')
const items = ref([])
const open = ref(false)
const editing = ref(null)
const form = reactive({ username: '', password: '', role: 'operator', status: 'active' })

const roleOptions = [
  { label: '管理员', value: 'admin' },
  { label: '运营员', value: 'operator' },
  { label: '只读', value: 'viewer' }
]

const roleText = value => ({ owner: '所有者', admin: '管理员', operator: '运营员', viewer: '只读' }[value] || value)
const statusText = value => value === 'active' ? '正常' : '已禁用'
const formatTime = value => value ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '-'

function resetForm() {
  Object.assign(form, { username: '', password: '', role: 'operator', status: 'active' })
  editing.value = null
}

function showCreate() {
  resetForm()
  open.value = true
}

function showEdit(record) {
  editing.value = record
  Object.assign(form, { username: record.username, password: '', role: record.role, status: record.status })
  open.value = true
}

async function load() {
  loading.value = true
  try {
    const { data } = await axios.get('/api/admin/admin-users', { headers: headers.value })
    items.value = data.items || []
  } catch (error) {
    message.error(error.response?.data?.error || '加载管理员列表失败')
  } finally { loading.value = false }
}

async function submit() {
  if (!form.password && !editing.value) {
    message.warning('请输入至少 12 位密码')
    return
  }
  actionLoading.value = editing.value?.id || 'create'
  try {
    const payload = { username: form.username.trim(), password: form.password, role: form.role, status: form.status }
    if (editing.value) {
      await axios.put(`/api/admin/admin-users/${editing.value.id}`, payload, { headers: headers.value })
    } else {
      await axios.post('/api/admin/admin-users', payload, { headers: headers.value })
    }
    message.success(editing.value ? '管理员已更新' : '管理员已创建')
    open.value = false
    resetForm()
    await load()
  } catch (error) {
    message.error(error.response?.data?.error || '保存管理员失败')
  } finally { actionLoading.value = '' }
}

async function revokeSessions(record) {
  actionLoading.value = `revoke-${record.id}`
  try {
    await axios.delete(`/api/admin/admin-users/${record.id}/sessions`, { headers: headers.value })
    message.success('该管理员的会话已撤销')
  } catch (error) {
    message.error(error.response?.data?.error || '撤销会话失败')
  } finally { actionLoading.value = '' }
}

onMounted(load)
</script>

<template>
  <section class="accounts-page">
    <div class="toolbar">
      <div>
        <h3>管理员账号</h3>
        <p>管理后台登录账号、角色和会话。</p>
      </div>
      <a-button type="primary" @click="showCreate">新建管理员</a-button>
    </div>
    <a-table :data-source="items" :loading="loading" row-key="id" :pagination="false" size="small">
      <a-table-column title="账号" data-index="username" />
      <a-table-column title="角色"><template #default="{ record }"><a-tag>{{ roleText(record.role) }}</a-tag></template></a-table-column>
      <a-table-column title="状态"><template #default="{ record }"><a-tag :color="record.status === 'active' ? 'success' : 'default'">{{ statusText(record.status) }}</a-tag></template></a-table-column>
      <a-table-column title="最近登录"><template #default="{ record }">{{ formatTime(record.last_login_at) }}</template></a-table-column>
      <a-table-column title="创建时间"><template #default="{ record }">{{ formatTime(record.created_at) }}</template></a-table-column>
      <a-table-column title="操作" width="210"><template #default="{ record }">
        <template v-if="record.role === 'owner'"><span class="muted">系统所有者</span></template>
        <template v-else>
          <a-button type="link" size="small" @click="showEdit(record)">编辑</a-button>
          <a-button type="link" size="small" :loading="actionLoading === `revoke-${record.id}`" @click="revokeSessions(record)">撤销会话</a-button>
        </template>
      </template></a-table-column>
    </a-table>

    <a-modal v-model:open="open" :title="editing ? '编辑管理员' : '新建管理员'" ok-text="保存" cancel-text="取消" :confirm-loading="!!actionLoading" @ok="submit">
      <a-form layout="vertical">
        <a-form-item label="账号"><a-input v-model:value="form.username" :disabled="!!editing" maxlength="80" /></a-form-item>
        <a-form-item label="密码"><a-input-password v-model:value="form.password" :placeholder="editing ? '留空则保持不变' : '至少 12 位'" /></a-form-item>
        <a-form-item label="角色"><a-select v-model:value="form.role" :options="roleOptions" /></a-form-item>
        <a-form-item v-if="editing" label="状态"><a-select v-model:value="form.status" :options="[{ label: '正常', value: 'active' }, { label: '禁用', value: 'disabled' }]" /></a-form-item>
      </a-form>
    </a-modal>
  </section>
</template>

<style scoped>
.accounts-page { background: #fff; padding: 16px; border: 1px solid #edf1f7; }
.toolbar { display: flex; align-items: center; justify-content: space-between; margin-bottom: 16px; }
.toolbar h3 { margin: 0 0 4px; }.toolbar p { margin: 0; color: #8c8c8c; }.muted { color: #8c8c8c; }
</style>
