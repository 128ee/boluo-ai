<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import axios from 'axios'
import message from 'ant-design-vue/es/message'

const props = defineProps({ token: { type: String, required: true }, moduleKey: { type: String, required: true } })
const headers = computed(() => ({ 'X-Admin-Token': props.token }))
const loading = ref(false)
const actionLoading = ref('')
const items = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = 20
const keysOpen = ref(false)
const generatedKeys = ref('')
const filters = reactive({ q: '', status: 'all', user_id: '', endpoint: '', response_code: '', start_date: '', end_date: '' })
const licenseForm = reactive({ credits: 100, count: 1, expires_at: null })
const notificationForm = reactive({ user_id: '', title: '', summary: '', content: '' })

const licenses = computed(() => props.moduleKey === 'licenses')
const notifications = computed(() => props.moduleKey === 'notifications')
const logs = computed(() => props.moduleKey === 'api_logs')
const formatTime = value => value ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '-'
const statusColor = value => value === 'active' ? 'success' : value === 'redeemed' ? 'blue' : 'default'
const maskedID = value => value ? `${value.slice(0, 8)}...` : '-'

function resetFilters() {
  Object.assign(filters, { q: '', status: 'all', user_id: '', endpoint: '', response_code: '', start_date: '', end_date: '' })
  page.value = 1
}

async function load(reset = false) {
  if (reset) page.value = 1
  loading.value = true
  try {
    const params = { limit: pageSize, offset: (page.value - 1) * pageSize }
    if (licenses.value) Object.assign(params, { q: filters.q.trim(), status: filters.status })
    if (notifications.value) Object.assign(params, { q: filters.q.trim(), user_id: filters.user_id.trim() })
    if (logs.value) Object.assign(params, { endpoint: filters.endpoint.trim(), user_id: filters.user_id.trim(), response_code: filters.response_code.trim(), start_date: filters.start_date, end_date: filters.end_date })
    const endpoint = licenses.value ? '/api/admin/licenses' : notifications.value ? '/api/admin/notifications' : '/api/admin/api-logs'
    const { data } = await axios.get(endpoint, { params, headers: headers.value })
    items.value = data.items || []
    total.value = data.total || 0
  } catch (error) {
    message.error(error.response?.data?.error || '加载数据失败')
  } finally { loading.value = false }
}

async function generateLicenses() {
  actionLoading.value = 'generate'
  try {
    const { data } = await axios.post('/api/admin/licenses', { credits: Number(licenseForm.credits), count: Number(licenseForm.count), expires_at: licenseForm.expires_at ? new Date(licenseForm.expires_at).toISOString() : null }, { headers: headers.value })
    generatedKeys.value = (data.keys || []).join('\n')
    keysOpen.value = true
    message.success(`已生成 ${data.count} 个兑换码`)
    await load(true)
  } catch (error) { message.error(error.response?.data?.error || '生成兑换码失败') }
  finally { actionLoading.value = '' }
}

async function toggleLicense(record) {
  const next = record.status === 'active' ? 'disabled' : 'active'
  actionLoading.value = record.id
  try {
    await axios.put(`/api/admin/licenses/${encodeURIComponent(record.id)}/status`, { status: next }, { headers: headers.value })
    message.success(next === 'active' ? '兑换码已启用' : '兑换码已禁用')
    await load(false)
  } catch (error) { message.error(error.response?.data?.error || '更新兑换码失败') }
  finally { actionLoading.value = '' }
}

async function sendNotification() {
  if (!notificationForm.title.trim()) { message.warning('请输入通知标题'); return }
  actionLoading.value = 'send'
  try {
    const payload = { title: notificationForm.title, summary: notificationForm.summary, content: notificationForm.content }
    if (notificationForm.user_id.trim()) payload.user_id = Number(notificationForm.user_id)
    const { data } = await axios.post('/api/admin/notifications', payload, { headers: headers.value })
    message.success(`已发送 ${data.sent} 条通知`)
    Object.assign(notificationForm, { user_id: '', title: '', summary: '', content: '' })
    await load(true)
  } catch (error) { message.error(error.response?.data?.error || '发送通知失败') }
  finally { actionLoading.value = '' }
}

watch(() => props.moduleKey, () => { resetFilters(); load(true) })
onMounted(() => load(true))
</script>

<template>
  <section class="management-page">
    <template v-if="licenses">
      <a-card title="生成兑换码" class="form-card">
        <a-form layout="inline" @submit.prevent="generateLicenses">
          <a-form-item label="钻石数量"><a-input-number v-model:value="licenseForm.credits" :min="1" :max="100000000" /></a-form-item>
          <a-form-item label="生成数量"><a-input-number v-model:value="licenseForm.count" :min="1" :max="500" /></a-form-item>
          <a-form-item label="有效期"><a-date-picker v-model:value="licenseForm.expires_at" show-time placeholder="不设置则永久有效" /></a-form-item>
          <a-form-item><a-button type="primary" :loading="actionLoading === 'generate'" @click="generateLicenses">批量生成</a-button></a-form-item>
        </a-form>
      </a-card>
      <div class="filter-row">
        <a-input v-model:value="filters.q" allow-clear placeholder="兑换码 ID 或兑换用户 ID" @press-enter="load(true)" />
        <a-select v-model:value="filters.status" :options="[{ label: '全部状态', value: 'all' }, { label: '可用', value: 'active' }, { label: '已禁用', value: 'disabled' }, { label: '已兑换', value: 'redeemed' }]" />
        <a-button type="primary" :loading="loading" @click="load(true)">查询</a-button><a-button @click="resetFilters(); load(true)">重置</a-button>
      </div>
      <a-table :data-source="items" :loading="loading" :pagination="false" row-key="id" size="small" :scroll="{ x: 1000 }">
        <a-table-column title="兑换码 ID" data-index="id"><template #default="{ record }"><a-tooltip :title="record.id">{{ maskedID(record.id) }}</a-tooltip></template></a-table-column>
        <a-table-column title="钻石" data-index="balance" /><a-table-column title="状态"><template #default="{ record }"><a-tag :color="statusColor(record.status)">{{ record.status }}</a-tag></template></a-table-column>
        <a-table-column title="有效期"><template #default="{ record }">{{ formatTime(record.expires_at) }}</template></a-table-column><a-table-column title="兑换用户" data-index="redeemed_by" /><a-table-column title="创建时间"><template #default="{ record }">{{ formatTime(record.created_at) }}</template></a-table-column>
        <a-table-column title="操作"><template #default="{ record }"><a-button v-if="record.status !== 'redeemed'" type="link" size="small" :loading="actionLoading === record.id" @click="toggleLicense(record)">{{ record.status === 'active' ? '禁用' : '启用' }}</a-button><span v-else>-</span></template></a-table-column>
      </a-table>
    </template>

    <template v-else-if="notifications">
      <a-card title="发送站内通知" class="form-card">
        <a-form layout="vertical"><a-form-item label="接收用户 ID"><a-input v-model:value="notificationForm.user_id" placeholder="留空发送给全部用户" /></a-form-item><a-form-item label="标题"><a-input v-model:value="notificationForm.title" maxlength="200" /></a-form-item><a-form-item label="摘要"><a-input v-model:value="notificationForm.summary" maxlength="500" /></a-form-item><a-form-item label="正文"><a-textarea v-model:value="notificationForm.content" :rows="3" maxlength="6000" /></a-form-item><a-button type="primary" :loading="actionLoading === 'send'" @click="sendNotification">发送通知</a-button></a-form>
      </a-card>
      <div class="filter-row"><a-input v-model:value="filters.q" allow-clear placeholder="标题、摘要或用户邮箱" @press-enter="load(true)" /><a-input v-model:value="filters.user_id" allow-clear placeholder="用户 ID" /><a-button type="primary" :loading="loading" @click="load(true)">查询</a-button></div>
      <a-table :data-source="items" :loading="loading" :pagination="false" row-key="id" size="small" :scroll="{ x: 900 }"><a-table-column title="时间"><template #default="{ record }">{{ formatTime(record.created_at) }}</template></a-table-column><a-table-column title="用户"><template #default="{ record }">{{ record.user_email || `用户 ${record.user_id}` }}</template></a-table-column><a-table-column title="标题" data-index="title" /><a-table-column title="摘要" data-index="summary" /><a-table-column title="状态"><template #default="{ record }">{{ record.is_read ? '已读' : '未读' }}</template></a-table-column></a-table>
    </template>

    <template v-else>
      <div class="filter-row"><a-input v-model:value="filters.endpoint" allow-clear placeholder="接口路径" /><a-input v-model:value="filters.user_id" allow-clear placeholder="用户 ID" /><a-input v-model:value="filters.response_code" allow-clear placeholder="HTTP 状态码" /><input v-model="filters.start_date" type="date" class="native-date" /><input v-model="filters.end_date" type="date" class="native-date" /><a-button type="primary" :loading="loading" @click="load(true)">查询</a-button><a-button @click="resetFilters(); load(true)">重置</a-button></div>
      <a-table :data-source="items" :loading="loading" :pagination="false" row-key="id" size="small" :scroll="{ x: 900 }"><a-table-column title="时间"><template #default="{ record }">{{ formatTime(record.created_at) }}</template></a-table-column><a-table-column title="用户 ID" data-index="user_id" /><a-table-column title="接口" data-index="endpoint" /><a-table-column title="状态码"><template #default="{ record }"><a-tag :color="record.response_code >= 500 ? 'error' : record.response_code >= 400 ? 'warning' : 'success'">{{ record.response_code || '-' }}</a-tag></template></a-table-column><a-table-column title="耗时"><template #default="{ record }">{{ record.duration_ms || 0 }} ms</template></a-table-column></a-table>
    </template>
    <div class="pagination"><a-pagination v-model:current="page" :page-size="pageSize" :total="total" @change="load" /></div>
    <a-modal v-model:open="keysOpen" title="兑换码已生成" width="720px" ok-text="关闭" :cancel-button-props="{ style: { display: 'none' } }"><a-alert message="请立即复制保存，后台列表不会显示兑换码原文。" type="warning" show-icon /><a-textarea :value="generatedKeys" :rows="12" readonly class="keys-area" /></a-modal>
  </section>
</template>

<style scoped>
.management-page { background: #fff; padding: 16px; border: 1px solid #edf1f7; }
.form-card { margin-bottom: 16px; }
.filter-row { display: flex; flex-wrap: wrap; gap: 8px; margin-bottom: 16px; align-items: center; }
.filter-row .ant-input { width: 240px; }.filter-row .ant-select { width: 140px; }.native-date { height: 32px; border: 1px solid #d9d9d9; border-radius: 6px; padding: 0 8px; color: rgba(0,0,0,.88); }
.pagination { display: flex; justify-content: flex-end; padding-top: 16px; }.keys-area { margin-top: 16px; font-family: monospace; }
</style>
