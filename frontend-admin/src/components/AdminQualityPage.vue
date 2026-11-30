<script setup>
import { computed, onMounted, ref } from 'vue'
import axios from 'axios'
import message from 'ant-design-vue/es/message'

const props = defineProps({ token: { type: String, required: true }, moduleKey: { type: String, required: true } })
const data = ref({})
const loading = ref(false)
const working = ref(false)
const rule = ref({ name: '', metric: 'api_error_rate', threshold: 10, window_min: 5, enabled: true })
const staleMinutes = ref(60)
const selectedTaskIDs = ref([])
const exportKind = ref('users')
const rules = computed(() => data.value.rules || [])
const headers = () => ({ 'X-Admin-Token': props.token })

async function load() {
  loading.value = true
  try {
    if (props.moduleKey === 'security') data.value = (await axios.get('/api/admin/security', { headers: headers() })).data
    else if (props.moduleKey === 'alerts') data.value = (await axios.get('/api/admin/alerts', { headers: headers() })).data
    else if (props.moduleKey === 'backups') data.value = (await axios.get('/api/admin/backups', { headers: headers() })).data
    else if (props.moduleKey === 'task_health') data.value = (await axios.get('/api/admin/task-health', { headers: headers(), params: { stale_minutes: staleMinutes.value } })).data
  } catch (error) {
    message.error(error.response?.data?.error || '加载失败')
  } finally {
    loading.value = false
  }
}

async function saveRule() {
  try {
    await axios.post('/api/admin/alerts/rules', rule.value, { headers: headers() })
    rule.value = { name: '', metric: 'api_error_rate', threshold: 10, window_min: 5, enabled: true }
    message.success('告警规则已保存')
    await load()
  } catch (error) {
    message.error(error.response?.data?.error || '保存失败')
  }
}

async function toggleRule(item) {
  try {
    await axios.put(`/api/admin/alerts/rules/${item.id}`, { ...item, enabled: !item.enabled }, { headers: headers() })
    message.success('告警规则已更新')
    await load()
  } catch (error) {
    message.error(error.response?.data?.error || '更新失败')
  }
}

async function evaluate() {
  try {
    await axios.post('/api/admin/alerts/evaluate', {}, { headers: headers() })
    message.success('告警检查完成')
    await load()
  } catch (error) {
    message.error(error.response?.data?.error || '检查失败')
  }
}

async function backup() {
  working.value = true
  try {
    await axios.post('/api/admin/backups', {}, { headers: headers() })
    message.success('数据库备份已完成')
    await load()
  } catch (error) {
    message.error(error.response?.data?.error || '备份失败')
  } finally {
    working.value = false
  }
}

async function downloadBackup(item) {
  try {
    const { data: blob } = await axios.get(`/api/admin/backups/${item.id}/download`, { headers: headers(), responseType: 'blob' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = item.path
    link.click()
    URL.revokeObjectURL(url)
  } catch {
    message.error('下载备份失败')
  }
}

async function revokeSession(id) {
  try {
    await axios.delete(`/api/admin/security/sessions/${id}`, { headers: headers() })
    message.success('管理员会话已撤销')
    await load()
  } catch (error) {
    message.error(error.response?.data?.error || '撤销会话失败')
  }
}

async function resolveAlert(id) {
  try {
    await axios.post(`/api/admin/alerts/${id}/resolve`, {}, { headers: headers() })
    await load()
  } catch (error) {
    message.error(error.response?.data?.error || '处理告警失败')
  }
}

async function recoverTasks() {
  if (!selectedTaskIDs.value.length) return
  working.value = true
  try {
    const { data: result } = await axios.post('/api/admin/tasks/recover-stale', { ids: selectedTaskIDs.value, stale_minutes: staleMinutes.value }, { headers: headers() })
    selectedTaskIDs.value = []
    message.success(`已处置 ${result.processed} 个超时任务，按原任务费用退还钻石`)
    await load()
  } catch (error) {
    message.error(error.response?.data?.error || '处置任务失败')
  } finally {
    working.value = false
  }
}

async function exportData() {
  try {
    const { data: blob } = await axios.get('/api/admin/data/export', { headers: headers(), params: { kind: exportKind.value }, responseType: 'blob' })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `${exportKind.value}.csv`
    link.click()
    URL.revokeObjectURL(url)
  } catch {
    message.error('导出失败')
  }
}

const formatTime = value => value ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '-'
const formatSize = value => value < 1024 * 1024 ? `${(value / 1024).toFixed(1)} KB` : `${(value / 1024 / 1024).toFixed(1)} MB`
onMounted(load)
</script>

<template>
  <section class="admin-quality-page">
    <a-space class="toolbar">
      <a-button :loading="loading" @click="load">刷新</a-button>
      <a-button v-if="moduleKey === 'alerts'" type="primary" @click="evaluate">立即检查告警</a-button>
      <a-button v-if="moduleKey === 'backups'" type="primary" :loading="working" @click="backup">创建数据库备份</a-button>
      <a-popconfirm v-if="moduleKey === 'task_health'" title="所选任务将被结束并退还生成费用，继续吗？" @confirm="recoverTasks"><a-button type="primary" danger :disabled="!selectedTaskIDs.length" :loading="working">结束并退款所选任务</a-button></a-popconfirm>
    </a-space>

    <template v-if="moduleKey === 'security'">
      <a-card title="管理员登录记录">
        <a-table :data-source="data.events || []" :pagination="{ pageSize: 20 }" row-key="id" size="small">
          <a-table-column title="时间" data-index="created_at"><template #default="{ record }">{{ formatTime(record.created_at) }}</template></a-table-column>
          <a-table-column title="账号" data-index="username" />
          <a-table-column title="结果" key="success"><template #default="{ record }"><a-tag :color="record.success ? 'success' : 'error'">{{ record.success ? '成功' : '失败' }}</a-tag></template></a-table-column>
          <a-table-column title="IP" data-index="ip_address" />
          <a-table-column title="原因" data-index="reason" />
        </a-table>
      </a-card>
      <a-card title="活动会话" class="section-card">
        <a-table :data-source="data.sessions || []" row-key="id" :pagination="false" size="small">
          <a-table-column title="管理员 ID" data-index="admin_id" />
          <a-table-column title="IP" data-index="ip_address" />
          <a-table-column title="创建时间" data-index="created_at"><template #default="{ record }">{{ formatTime(record.created_at) }}</template></a-table-column>
          <a-table-column title="到期时间" data-index="expires_at"><template #default="{ record }">{{ formatTime(record.expires_at) }}</template></a-table-column>
          <a-table-column title="操作"><template #default="{ record }"><a-popconfirm title="撤销此管理员会话？" @confirm="revokeSession(record.id)"><a-button danger size="small">撤销</a-button></a-popconfirm></template></a-table-column>
        </a-table>
      </a-card>
    </template>

    <template v-else-if="moduleKey === 'alerts'">
      <a-card title="告警规则">
        <a-form layout="inline" class="rule-form" @submit.prevent="saveRule">
          <a-form-item label="名称"><a-input v-model:value="rule.name" /></a-form-item>
          <a-form-item label="指标"><a-select v-model:value="rule.metric" style="width: 170px"><a-select-option value="api_error_rate">API 错误率 (%)</a-select-option><a-select-option value="queued_tasks">积压任务</a-select-option><a-select-option value="failed_tasks">失败任务</a-select-option><a-select-option value="pending_orders">待支付订单</a-select-option></a-select></a-form-item>
          <a-form-item label="阈值"><a-input-number v-model:value="rule.threshold" :min="0.1" /></a-form-item>
          <a-form-item label="统计窗口(分钟)"><a-input-number v-model:value="rule.window_min" :min="1" :max="1440" /></a-form-item>
          <a-button type="primary" html-type="submit">添加规则</a-button>
        </a-form>
        <a-table :data-source="rules" row-key="id" size="small" class="section-card">
          <a-table-column title="规则" data-index="name" />
          <a-table-column title="指标" data-index="metric" />
          <a-table-column title="阈值" data-index="threshold" />
          <a-table-column title="窗口(分钟)" data-index="window_min" />
          <a-table-column title="启用" key="enabled"><template #default="{ record }"><a-switch :checked="record.enabled" @change="toggleRule(record)" /></template></a-table-column>
        </a-table>
      </a-card>
      <a-card title="告警事件" class="section-card">
        <a-table :data-source="data.events || []" row-key="id" size="small">
          <a-table-column title="时间" data-index="created_at"><template #default="{ record }">{{ formatTime(record.created_at) }}</template></a-table-column>
          <a-table-column title="告警" data-index="title" />
          <a-table-column title="说明" data-index="message" />
          <a-table-column title="状态" data-index="status" />
          <a-table-column title="操作"><template #default="{ record }"><a-button v-if="record.status === 'open'" size="small" @click="resolveAlert(record.id)">标记已处理</a-button></template></a-table-column>
        </a-table>
      </a-card>
    </template>

    <a-card v-else-if="moduleKey === 'backups'" title="数据库备份">
      <a-alert message="备份文件保存在服务器 BACKUP_DIR 或项目 backups 目录。请定期将备份复制到独立存储。" type="info" show-icon class="section-card" />
      <a-table :data-source="data.items || []" row-key="id" size="small" class="section-card">
        <a-table-column title="时间" data-index="created_at"><template #default="{ record }">{{ formatTime(record.created_at) }}</template></a-table-column>
        <a-table-column title="类型" data-index="kind" />
        <a-table-column title="大小" data-index="size"><template #default="{ record }">{{ formatSize(record.size || 0) }}</template></a-table-column>
        <a-table-column title="状态" data-index="status" />
        <a-table-column title="下载"><template #default="{ record }"><a-button v-if="record.status === 'completed'" size="small" @click="downloadBackup(record)">下载 SQL</a-button></template></a-table-column>
      </a-table>
    </a-card>

    <template v-else-if="moduleKey === 'task_health'">
      <a-card title="卡住任务">
        <a-space class="task-filter"><span>超过</span><a-input-number v-model:value="staleMinutes" :min="10" :max="10080" /><span>分钟未更新</span><a-button @click="load">查询</a-button></a-space>
        <a-alert :message="`发现 ${data.total || 0} 个卡住任务。处置会将任务标记失败并退还生成费用，不涉及充值余额退款。`" type="warning" show-icon class="section-card" />
        <a-table :data-source="data.items || []" row-key="id" :row-selection="{ selectedRowKeys: selectedTaskIDs, onChange: ids => selectedTaskIDs = ids }" size="small">
          <a-table-column title="任务 ID" data-index="id" />
          <a-table-column title="用户 ID" data-index="user_id" />
          <a-table-column title="类型" data-index="type" />
          <a-table-column title="状态" data-index="status" />
          <a-table-column title="费用" data-index="credits_cost" />
          <a-table-column title="更新时间" data-index="updated_at"><template #default="{ record }">{{ formatTime(record.updated_at) }}</template></a-table-column>
        </a-table>
      </a-card>
      <a-card title="客服备注" class="section-card"><a-alert message="请在用户列表中打开对应用户详情添加和查看备注。" type="info" show-icon /></a-card>
    </template>

    <a-card v-else title="导出管理数据">
      <a-space><a-select v-model:value="exportKind" style="width: 200px"><a-select-option value="users">用户</a-select-option><a-select-option value="orders">支付订单</a-select-option><a-select-option value="transactions">钻石流水</a-select-option><a-select-option value="generations">生成任务</a-select-option></a-select><a-button type="primary" @click="exportData">导出 CSV</a-button></a-space>
    </a-card>
  </section>
</template>

<style scoped>
.toolbar { margin-bottom: 16px; }
.section-card { margin-top: 16px; }
.rule-form { row-gap: 12px; }
.task-filter { margin-bottom: 12px; }
</style>
