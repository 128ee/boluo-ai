<script setup>
import { computed, onMounted, reactive, ref, watch } from 'vue'
import message from 'ant-design-vue/es/message'
import Modal from 'ant-design-vue/es/modal'
import axios from 'axios'

const props = defineProps({ token: { type: String, required: true }, moduleKey: { type: String, required: true } })
const loading = ref(false)
const actionLoading = ref('')
const detailLoading = ref(false)
const detailOpen = ref(false)
const generationDetail = ref(null)
const items = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = 20
const filters = reactive({ q: '', status: 'all', type: 'all', user_id: '', start_date: '', end_date: '' })
const audit = computed(() => props.moduleKey === 'audit_logs')
const credits = computed(() => props.moduleKey === 'credit_transactions')
const orders = computed(() => props.moduleKey === 'payment_orders')
const headers = () => ({ 'X-Admin-Token': props.token })
const endpoint = computed(() => audit.value ? '/api/admin/audit-logs' : credits.value ? '/api/admin/credit-transactions' : orders.value ? '/api/admin/payment-orders' : '/api/admin/generations')
const statusOptions = computed(() => audit.value || credits.value ? [] : [{ label: '全部状态', value: 'all' }, ...(orders.value ? [{ label: '待支付', value: 'pending' }, { label: '已支付', value: 'paid' }, { label: '已关闭', value: 'closed' }, { label: '失败', value: 'failed' }] : [{ label: '生成中', value: 'generating' }, { label: '排队中', value: 'queued' }, { label: '处理中', value: 'running' }, { label: '成功', value: 'success' }, { label: '失败', value: 'failed' }, { label: '已过期', value: 'expired' }])])
const typeOptions = [{ label: '全部类型', value: 'all' }, { label: '图片', value: 'image' }, { label: '视频', value: 'video' }]
const creditTypeOptions = [
  { label: '全部流水类型', value: 'all' }, { label: '注册赠送', value: 'register_gift' },
  { label: '邀请奖励', value: 'invite_reward' }, { label: '兑换码', value: 'redeem' },
  { label: '在线支付', value: 'online_payment' }, { label: '生成扣费', value: 'generate_cost' },
  { label: '提示词优化', value: 'prompt_optimize_cost' }, { label: '退款', value: 'refund' },
  { label: '每日签到', value: 'daily_checkin' }, { label: '审核奖励', value: 'inspiration_review_reward' },
  { label: '管理员调整', value: 'admin_adjustment' }
]
const columns = computed(() => audit.value ? [
  { title: '时间', dataIndex: 'created_at' }, { title: '管理员', dataIndex: 'operator_id' }, { title: '操作', dataIndex: 'action' },
  { title: '对象', dataIndex: 'target_type' }, { title: '对象 ID', dataIndex: 'target_id' }, { title: '详情', dataIndex: 'details' }, { title: 'IP', dataIndex: 'ip_address' }
] : credits.value ? [
  { title: '时间', dataIndex: 'created_at' }, { title: '用户', dataIndex: 'user_email' }, { title: '用户 ID', dataIndex: 'user_id' },
  { title: '变动', dataIndex: 'delta' }, { title: '余额', dataIndex: 'balance_after' }, { title: '类型', dataIndex: 'type' },
  { title: '来源', dataIndex: 'source' }, { title: '备注', dataIndex: 'note' }
] : orders.value ? [
  { title: '创建时间', dataIndex: 'created_at' }, { title: '订单号', dataIndex: 'order_no' }, { title: '用户', dataIndex: 'user_email' },
  { title: '渠道', dataIndex: 'provider' }, { title: '套餐', dataIndex: 'plan_name' }, { title: '金额', dataIndex: 'amount' },
  { title: '钻石', dataIndex: 'diamonds' }, { title: '状态', dataIndex: 'status' }, { title: '支付时间', dataIndex: 'paid_at' }, { title: '操作', key: 'actions', fixed: 'right' }
] : [
  { title: '创建时间', dataIndex: 'created_at' }, { title: '任务 ID', dataIndex: 'id' }, { title: '用户', dataIndex: 'user_email' },
  { title: '类型', dataIndex: 'type' }, { title: '模型任务号', dataIndex: 'task_id' }, { title: '提示词', dataIndex: 'prompt' },
  { title: '状态', dataIndex: 'status' }, { title: '钻石', dataIndex: 'credits_cost' }, { title: '错误', dataIndex: 'error_msg' }, { title: '操作', key: 'actions', fixed: 'right' }
])
const formatTime = value => value ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '-'
const formatJSON = value => {
  if (!value) return '-'
  try { return JSON.stringify(JSON.parse(value), null, 2) } catch { return value }
}
async function viewGeneration(record) {
  detailOpen.value = true
  detailLoading.value = true
  generationDetail.value = null
  try {
    const { data } = await axios.get(`/api/admin/generations/${record.id}`, { headers: headers() })
    generationDetail.value = data
  } catch (error) {
    detailOpen.value = false
    message.error(error.response?.data?.error || '加载任务详情失败')
  } finally { detailLoading.value = false }
}
async function forceFailGeneration(record) {
  Modal.confirm({
    title: '结束生成任务并退款',
    content: `任务 ${record.id} 将标记为失败，并退还 ${record.credits_cost || 0} 钻石。此操作适用于已卡死或确认放弃的任务。`,
    okText: '确认处理',
    okType: 'danger',
    cancelText: '取消',
    async onOk() {
      actionLoading.value = `generation-${record.id}`
      try {
        const { data } = await axios.post(`/api/admin/generations/${record.id}/fail`, { reason: '管理员后台结束任务并退款' }, { headers: headers() })
        message.success(`任务已结束，退还 ${data.refunded || 0} 钻石`)
        await load(false)
      } catch (error) {
        message.error(error.response?.data?.error || '处理生成任务失败')
        throw error
      } finally { actionLoading.value = '' }
    }
  })
}
async function retryGeneration(record) {
  Modal.confirm({
    title: '重新提交生成任务',
    content: `将按原任务费用 ${record.credits_cost || 0} 钻石重新提交。新任务失败时会自动退款。`,
    okText: '确认重试',
    cancelText: '取消',
    async onOk() {
      actionLoading.value = `retry-${record.id}`
      try {
        const { data } = await axios.post(`/api/admin/generations/${record.id}/retry`, {}, { headers: headers() })
        message.success(`已创建新任务 ${data.task_id}，扣除 ${data.credits_spent} 钻石`)
        await load(false)
        detailOpen.value = false
      } catch (error) {
        const data = error.response?.data
        message.error(data?.task_id ? `${data.error}，重试任务 ID ${data.task_id}` : (data?.error || '重试生成任务失败'))
        throw error
      } finally { actionLoading.value = '' }
    }
  })
}
async function exportAuditLogs() {
  try {
    const { data } = await axios.get('/api/admin/audit-logs/export', {
      headers: headers(), responseType: 'blob', params: { q: filters.q.trim(), start_date: filters.start_date, end_date: filters.end_date }
    })
    const url = URL.createObjectURL(data)
    const link = document.createElement('a')
    link.href = url
    link.download = 'admin-audit-logs.csv'
    link.click()
    URL.revokeObjectURL(url)
  } catch (error) { message.error(error.response?.data?.error || '导出审计记录失败') }
}
async function queryPaymentOrder(record) {
  Modal.confirm({
    title: '主动查询支付订单',
    content: `将向彩虹易支付查询订单 ${record.order_no}，如果已支付会自动补发钻石。`,
    okText: '查询',
    cancelText: '取消',
    async onOk() {
      actionLoading.value = record.order_no
      try {
        const { data } = await axios.post(`/api/admin/payment-orders/${encodeURIComponent(record.order_no)}/query`, {}, { headers: headers() })
        message.success(data.fulfilled ? '查单成功，钻石已补发' : `当前订单状态：${data.status}`)
        await load(false)
      } catch (error) {
        message.error(error.response?.data?.error || '查单失败')
        throw error
      } finally { actionLoading.value = '' }
    }
  })
}
async function reconcilePaymentOrders() {
  Modal.confirm({
    title: '批量核对待支付订单',
    content: '将按创建时间检查最多 100 笔待支付订单，已支付订单会自动补发钻石。',
    okText: '开始对账',
    cancelText: '取消',
    async onOk() {
      actionLoading.value = 'reconcile'
      try {
        const { data } = await axios.post('/api/admin/payment-orders/reconcile?limit=100', {}, { headers: headers() })
        message.success(`对账完成：检查 ${data.checked} 笔，补发 ${data.fulfilled} 笔，失败 ${data.failed} 笔`)
        await load(false)
      } catch (error) {
        message.error(error.response?.data?.error || '批量对账失败')
        throw error
      } finally { actionLoading.value = '' }
    }
  })
}
async function load(reset = false) {
  if (reset) page.value = 1
  loading.value = true
  try {
    const params = { limit: pageSize, offset: (page.value - 1) * pageSize, q: filters.q.trim(), start_date: filters.start_date, end_date: filters.end_date }
    if (credits.value && filters.user_id.trim()) params.user_id = filters.user_id.trim()
    if (!audit.value && !credits.value) params.status = filters.status
    if (!audit.value && !orders.value && !credits.value) params.type = filters.type
    if (credits.value) params.type = filters.type
    const { data } = await axios.get(endpoint.value, { params, headers: headers() })
    items.value = data.items || []
    total.value = data.total || 0
  } catch (error) { message.error(error.response?.data?.error || '加载记录失败') }
  finally { loading.value = false }
}
watch(() => props.moduleKey, () => { filters.q = ''; filters.status = 'all'; filters.type = 'all'; filters.user_id = ''; filters.start_date = ''; filters.end_date = ''; load(true) })
onMounted(() => load(true))
</script>

<template>
  <section class="operations-page">
    <a-form layout="inline" class="operations-filters" @submit.prevent="load(true)">
      <a-form-item label="关键词"><a-input v-model:value="filters.q" allow-clear :placeholder="audit ? '操作、管理员或对象 ID' : orders ? '订单号、交易号或用户 ID' : credits ? '邮箱、来源 ID 或备注' : '任务提示词、任务号或用户 ID'" @press-enter="load(true)" /></a-form-item>
      <a-form-item v-if="!audit && !credits" label="状态"><a-select v-model:value="filters.status" :options="statusOptions" style="width: 130px" /></a-form-item>
      <a-form-item v-if="!audit && !orders && !credits" label="类型"><a-select v-model:value="filters.type" :options="typeOptions" style="width: 120px" /></a-form-item>
      <a-form-item v-if="credits" label="用户 ID"><a-input v-model:value="filters.user_id" allow-clear style="width: 120px" /></a-form-item>
      <a-form-item v-if="credits" label="流水类型"><a-select v-model:value="filters.type" :options="creditTypeOptions" style="width: 150px" /></a-form-item>
      <a-form-item label="开始"><input v-model="filters.start_date" type="date" class="native-date" /></a-form-item>
      <a-form-item label="结束"><input v-model="filters.end_date" type="date" class="native-date" /></a-form-item>
      <a-form-item><a-button type="primary" :loading="loading" @click="load(true)">查询</a-button></a-form-item>
      <a-form-item><a-button :loading="loading" @click="load(false)">刷新</a-button></a-form-item>
      <a-form-item v-if="audit"><a-button :loading="loading" @click="exportAuditLogs">导出 CSV</a-button></a-form-item>
      <a-form-item v-if="orders"><a-button :loading="actionLoading === 'reconcile'" @click="reconcilePaymentOrders">批量对账</a-button></a-form-item>
    </a-form>
    <a-table :data-source="items" :columns="columns" :loading="loading" :pagination="false" :row-key="row => row.id" :scroll="{ x: 1100 }" size="small">
      <template #bodyCell="{ column, record }">
        <template v-if="['created_at', 'paid_at'].includes(column.dataIndex)">{{ formatTime(record[column.dataIndex]) }}</template>
        <template v-else-if="column.dataIndex === 'prompt'"><a-tooltip :title="record.prompt"><span class="truncate">{{ record.prompt }}</span></a-tooltip></template>
        <template v-else-if="column.dataIndex === 'error_msg' || column.dataIndex === 'details'"><a-tooltip :title="record[column.dataIndex]"><span class="truncate">{{ record[column.dataIndex] || '-' }}</span></a-tooltip></template>
        <template v-else-if="column.dataIndex === 'status'"><a-tag :color="record.status === 'paid' || record.status === 'success' ? 'success' : record.status === 'failed' ? 'error' : 'default'">{{ record.status }}</a-tag></template>
        <template v-else-if="column.key === 'actions'"><a-button v-if="orders && record.status === 'pending'" type="link" size="small" :loading="actionLoading === record.order_no" @click="queryPaymentOrder(record)">主动查单</a-button><template v-else-if="!orders && !audit && !credits"><a-button type="link" size="small" @click="viewGeneration(record)">查看详情</a-button><a-button v-if="['generating', 'queued', 'running', 'pending'].includes(record.status)" type="link" danger size="small" :loading="actionLoading === `generation-${record.id}`" @click="forceFailGeneration(record)">结束并退款</a-button><a-button v-if="['failed', 'expired'].includes(record.status)" type="link" size="small" :loading="actionLoading === `retry-${record.id}`" @click="retryGeneration(record)">重试并扣费</a-button></template><span v-else>-</span></template>
        <template v-else>{{ record[column.dataIndex] ?? '-' }}</template>
      </template>
    </a-table>
    <div class="operations-pagination"><a-pagination :current="page" :page-size="pageSize" :total="total" @change="value => { page = value; load() }" /></div>
    <a-drawer v-model:open="detailOpen" title="生成任务详情" width="680">
      <a-spin :spinning="detailLoading">
        <template v-if="generationDetail?.generation">
          <a-descriptions bordered size="small" :column="1">
            <a-descriptions-item label="任务 ID">{{ generationDetail.generation.id }}</a-descriptions-item>
            <a-descriptions-item v-if="generationDetail.generation.retry_of_id" label="重试来源任务">{{ generationDetail.generation.retry_of_id }}</a-descriptions-item>
            <a-descriptions-item label="用户">{{ generationDetail.user?.email || '-' }}（{{ generationDetail.user?.id || '-' }}）</a-descriptions-item>
            <a-descriptions-item label="状态">{{ generationDetail.generation.status }}</a-descriptions-item>
            <a-descriptions-item label="类型">{{ generationDetail.generation.type }}</a-descriptions-item>
            <a-descriptions-item label="模型任务号">{{ generationDetail.generation.task_id || '-' }}</a-descriptions-item>
            <a-descriptions-item label="钻石消耗">{{ generationDetail.generation.credits_cost }}</a-descriptions-item>
            <a-descriptions-item label="创建时间">{{ formatTime(generationDetail.generation.created_at) }}</a-descriptions-item>
            <a-descriptions-item label="更新时间">{{ formatTime(generationDetail.generation.updated_at) }}</a-descriptions-item>
            <a-descriptions-item label="错误信息">{{ generationDetail.generation.error_msg || '-' }}</a-descriptions-item>
          </a-descriptions>
          <a-button v-if="['failed', 'expired'].includes(generationDetail.generation.status)" type="primary" :loading="actionLoading === `retry-${generationDetail.generation.id}`" @click="retryGeneration(generationDetail.generation)">按原参数重试并扣费</a-button>
          <h4>提示词</h4><pre class="detail-pre">{{ generationDetail.generation.prompt || '-' }}</pre>
          <h4>参数</h4><pre class="detail-pre">{{ formatJSON(generationDetail.generation.params) }}</pre>
          <h4>产物</h4><pre class="detail-pre">{{ formatJSON(generationDetail.generation.images) }}</pre>
        </template>
      </a-spin>
    </a-drawer>
  </section>
</template>

<style scoped>
.operations-page { background: #fff; padding: 16px; border: 1px solid #e8e8e8; border-radius: 6px; }
.operations-filters { margin-bottom: 16px; }
.truncate { display: inline-block; max-width: 300px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; vertical-align: bottom; }
.operations-pagination { display: flex; justify-content: flex-end; padding-top: 16px; }
.native-date { height: 32px; padding: 4px 8px; border: 1px solid #d9d9d9; border-radius: 6px; }
.detail-pre { white-space: pre-wrap; overflow-wrap: anywhere; max-height: 260px; overflow: auto; background: #f6f8fa; padding: 10px; border-radius: 4px; }
h4 { margin: 20px 0 8px; }
</style>
