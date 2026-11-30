<script setup>
import { onMounted, ref } from 'vue'
import axios from 'axios'
import message from 'ant-design-vue/es/message'

const props = defineProps({ token: { type: String, required: true } })
const loading = ref(false)
const summary = ref({})
const headers = () => ({ 'X-Admin-Token': props.token })
const formatMoney = value => `¥${Number(value || 0).toFixed(2)}`

async function load() {
  loading.value = true
  try {
    const { data } = await axios.get('/api/admin/dashboard', { headers: headers() })
    summary.value = data.summary || {}
  } catch (error) {
    message.error(error.response?.data?.error || '加载运营总览失败')
  } finally { loading.value = false }
}

onMounted(load)
</script>

<template>
  <div class="dashboard-page">
    <a-spin :spinning="loading">
      <a-row :gutter="16">
        <a-col :xs="24" :sm="12" :lg="6"><a-card><a-statistic title="用户总数" :value="summary.users_total || 0" /><small>今日新增 {{ summary.users_today || 0 }} · 正常 {{ summary.active_users || 0 }}</small></a-card></a-col>
        <a-col :xs="24" :sm="12" :lg="6"><a-card><a-statistic title="生成任务" :value="summary.generations_total || 0" /><small>今日新增 {{ summary.generations_today || 0 }} · 失败 {{ summary.failed_generations || 0 }}</small></a-card></a-col>
        <a-col :xs="24" :sm="12" :lg="6"><a-card><a-statistic title="已支付订单" :value="summary.paid_orders_total || 0" /><small>待支付 {{ summary.pending_orders || 0 }}</small></a-card></a-col>
        <a-col :xs="24" :sm="12" :lg="6"><a-card><a-statistic title="累计收入" :value="formatMoney(summary.revenue_total)" /><small>近 30 天 {{ formatMoney(summary.revenue_30_days) }}</small></a-card></a-col>
        <a-col :xs="24" :sm="12" :lg="6"><a-card><a-statistic title="24 小时 API 调用" :value="summary.api_calls_24h || 0" /></a-card></a-col>
        <a-col :xs="24" :sm="12" :lg="6"><a-card><a-statistic title="24 小时 API 错误" :value="summary.api_errors_24h || 0" /><small>错误率 {{ Number(summary.api_error_rate || 0).toFixed(1) }}%</small></a-card></a-col>
      </a-row>
      <a-card class="dashboard-note" title="运营概览">
        <p>收入按已支付订单金额汇总，生成任务和用户数量来自当前数据库。</p>
        <a-button :loading="loading" @click="load">刷新数据</a-button>
      </a-card>
    </a-spin>
  </div>
</template>

<style scoped>
.dashboard-page { max-width: 1120px; }
.dashboard-page small { color: #8c8c8c; }
.dashboard-note { margin-top: 16px; }
.dashboard-note p { color: #595959; }
</style>
