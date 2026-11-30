<script setup>
import { computed, defineAsyncComponent, h, onMounted, ref } from 'vue'
import axios from 'axios'
import message from 'ant-design-vue/es/message'
import {
  UserOutlined,
  FileSearchOutlined,
  CameraOutlined,
  LockOutlined,
  ReloadOutlined,
  ApiOutlined,
  SettingOutlined,
  ShoppingOutlined,
  HistoryOutlined,
  WalletOutlined,
  TeamOutlined,
  AppstoreOutlined,
  EditOutlined
} from '@ant-design/icons-vue'
import { useAdminInspiration } from '../composables/useAdminInspiration'

const AdminSettingsPage = defineAsyncComponent(() => import('./AdminSettingsPage.vue'))
const AdminUsersPage = defineAsyncComponent(() => import('./AdminUsersPage.vue'))
const AdminOperationsPage = defineAsyncComponent(() => import('./AdminOperationsPage.vue'))
const AdminDashboardPage = defineAsyncComponent(() => import('./AdminDashboardPage.vue'))
const AdminManagementPage = defineAsyncComponent(() => import('./AdminManagementPage.vue'))
const AdminAccountsPage = defineAsyncComponent(() => import('./AdminAccountsPage.vue'))
const AdminModelsPage = defineAsyncComponent(() => import('./AdminModelsPage.vue'))
const AdminQualityPage = defineAsyncComponent(() => import('./AdminQualityPage.vue'))

const {
  getStoredAdminToken,
  saveAdminToken,
  loginAdmin,
  logoutAdmin,
  listAdminInspirations,
  reviewInspiration,
  updateInspirationContent
} = useAdminInspiration()

const adminToken = ref(getStoredAdminToken())
const loginTokenInput = ref(adminToken.value)
const loginUsername = ref('')
const loginPassword = ref('')
const authLoading = ref(false)
const currentAdmin = ref(null)

const activeModule = ref('dashboard')
const loading = ref(false)
const activePostID = ref(0)
const items = ref([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)

const reviewStatus = ref('pending')
const userID = ref('')
const keyword = ref('')
const startDate = ref('')
const endDate = ref('')
const visibility = ref('all')
const contentEditorOpen = ref(false)
const contentEditorSaving = ref(false)
const editingContent = ref(null)
const contentForm = ref({ title: '', description: '', status: 'published' })

const baseModuleMenuItems = [
  { key: 'inspiration_review', icon: () => h(FileSearchOutlined), label: '灵感内容审核' },
  { key: 'content_management', icon: () => h(EditOutlined), label: '运营内容' },
  { key: 'dashboard', icon: () => h(HistoryOutlined), label: '运营总览' },
  { key: 'user_list', icon: () => h(UserOutlined), label: '用户列表' },
  { key: 'generation_list', icon: () => h(CameraOutlined), label: '生成列表' },
  { key: 'auth_settings', icon: () => h(LockOutlined), label: '注册与登录' },
  { key: 'provider_settings', icon: () => h(ApiOutlined), label: '接口设置' },
  { key: 'model_settings', icon: () => h(AppstoreOutlined), label: '模型与定价' },
  { key: 'integration_settings', icon: () => h(ApiOutlined), label: '邮件与支付' },
  { key: 'site_settings', icon: () => h(SettingOutlined), label: '首页设置' },
  { key: 'payment_orders', icon: () => h(ShoppingOutlined), label: '支付订单' },
  { key: 'credit_transactions', icon: () => h(WalletOutlined), label: '钻石流水' },
  { key: 'audit_logs', icon: () => h(HistoryOutlined), label: '操作审计' },
  { key: 'licenses', icon: () => h(WalletOutlined), label: '兑换码管理' },
  { key: 'notifications', icon: () => h(ApiOutlined), label: '站内通知' },
  { key: 'api_logs', icon: () => h(HistoryOutlined), label: 'API 调用日志' },
  { key: 'security', icon: () => h(LockOutlined), label: '管理员安全' },
  { key: 'alerts', icon: () => h(ApiOutlined), label: '监控与告警' },
  { key: 'backups', icon: () => h(HistoryOutlined), label: '数据备份' },
  { key: 'task_health', icon: () => h(ReloadOutlined), label: '任务与客服' },
  { key: 'data_export', icon: () => h(ShoppingOutlined), label: '数据导出' }
]
const moduleMenuItems = computed(() => {
  const role = currentAdmin.value?.role
  let items = [...baseModuleMenuItems]
  if (role === 'operator' || role === 'viewer') {
    items = items.filter((item) => !['auth_settings', 'provider_settings', 'model_settings', 'integration_settings', 'site_settings'].includes(item.key))
  }
  if (role === 'operator') items = items.filter((item) => item.key !== 'licenses')
  if (role === 'viewer') items = items.filter((item) => !['licenses', 'notifications'].includes(item.key))
  if (role === 'operator' || role === 'viewer') items = items.filter((item) => !['security', 'backups', 'data_export'].includes(item.key))
  if (role === 'owner') items.push({ key: 'admin_accounts', icon: () => h(TeamOutlined), label: '管理员账号' })
  return items
})

const adminRoleLabel = computed(() => ({ owner: '所有者', admin: '管理员', operator: '运营员', viewer: '只读' }[currentAdmin.value?.role] || '未知角色'))

const reviewStatusOptions = [
  { label: '待审核', value: 'pending' },
  { label: '全部', value: 'all' },
  { label: '已通过', value: 'approved' },
  { label: '已驳回', value: 'rejected' }
]

const hasAdminToken = computed(() => !!adminToken.value)
const pendingCountInPage = computed(() => items.value.filter((item) => item.review_status === 'pending').length)
const approvedCountInPage = computed(() => items.value.filter((item) => item.review_status === 'approved').length)
const rejectedCountInPage = computed(() => items.value.filter((item) => item.review_status === 'rejected').length)

const moduleTitle = computed(() => {
  if (activeModule.value === 'dashboard') return '运营总览'
  if (activeModule.value === 'content_management') return '运营内容'
  if (activeModule.value === 'user_list') return '用户列表'
  if (activeModule.value === 'generation_list') return '生成列表'
  if (activeModule.value === 'auth_settings') return '注册与登录'
  if (activeModule.value === 'provider_settings') return '接口设置'
  if (activeModule.value === 'model_settings') return '模型与定价'
  if (activeModule.value === 'integration_settings') return '邮件与支付'
  if (activeModule.value === 'site_settings') return '首页设置'
  if (activeModule.value === 'payment_orders') return '支付订单'
  if (activeModule.value === 'credit_transactions') return '钻石流水'
  if (activeModule.value === 'audit_logs') return '操作审计'
  if (activeModule.value === 'licenses') return '兑换码管理'
  if (activeModule.value === 'notifications') return '站内通知'
  if (activeModule.value === 'api_logs') return 'API 调用日志'
  if (activeModule.value === 'admin_accounts') return '管理员账号'
  if (activeModule.value === 'security') return '管理员安全'
  if (activeModule.value === 'alerts') return '监控与告警'
  if (activeModule.value === 'backups') return '数据备份'
  if (activeModule.value === 'task_health') return '任务与客服'
  if (activeModule.value === 'data_export') return '数据导出'
  return '灵感内容审核'
})

const moduleSubTitle = computed(() => {
  if (activeModule.value === 'dashboard') return '用户、任务与支付收入概览'
  if (activeModule.value === 'content_management') return '编辑公开内容信息并管理上下架状态'
  if (activeModule.value === 'user_list') return '账号、状态与权限管理模块'
  if (activeModule.value === 'generation_list') return '任务、产物和状态追踪模块'
  if (activeModule.value === 'auth_settings') return '注册开关、登录方式与邀请奖励'
  if (activeModule.value === 'provider_settings') return 'AI 服务商与模型接口配置'
  if (activeModule.value === 'model_settings') return 'Sub2API 模型用途、启停与钻石价格'
  if (activeModule.value === 'integration_settings') return 'SMTP、OAuth 与支付商户配置'
  if (activeModule.value === 'site_settings') return '首页 SEO 与页脚内容配置'
  if (activeModule.value === 'payment_orders') return '支付状态、套餐金额与用户交易记录'
  if (activeModule.value === 'credit_transactions') return '用户钻石余额的增减记录与业务来源'
  if (activeModule.value === 'audit_logs') return '管理员关键操作与变更记录'
  if (activeModule.value === 'licenses') return '批量生成、启停和兑换码状态管理'
  if (activeModule.value === 'notifications') return '向单个用户或全体用户发送站内消息'
  if (activeModule.value === 'api_logs') return '接口调用状态、耗时与失败排查'
  if (activeModule.value === 'admin_accounts') return '后台登录账号、角色与会话管理'
  if (activeModule.value === 'security') return '管理员登录记录与活动会话'
  if (activeModule.value === 'alerts') return '系统指标阈值与告警事件'
  if (activeModule.value === 'backups') return '数据库备份记录与下载'
  if (activeModule.value === 'task_health') return '卡住任务处置与客服备注'
  if (activeModule.value === 'data_export') return '导出用户、订单、流水和任务数据'
  return '发布内容审核、筛选与处理'
})

const isVideoPost = (item) => item?.type === 'video' || !!item?.video_url

const statusText = (status) => {
  if (status === 'approved') return '已通过'
  if (status === 'rejected') return '已驳回'
  return '待审核'
}

const statusColor = (status) => {
  if (status === 'approved') return 'success'
  if (status === 'rejected') return 'error'
  return 'processing'
}

const formatTime = (timestamp) => {
  if (!timestamp) return '-'
  return new Date(timestamp).toLocaleString('zh-CN', { hour12: false })
}

const extractError = (error, fallback) => error?.response?.data?.error || fallback
const isAuthError = (error) => [401, 403, 503].includes(error?.response?.status)

const clearTableState = () => {
  items.value = []
  total.value = 0
  page.value = 1
}

const logout = (withNotice = true) => {
  if (adminToken.value) logoutAdmin().catch(() => {})
  saveAdminToken('')
  adminToken.value = ''
  loginTokenInput.value = ''
  clearTableState()
  currentAdmin.value = null
  if (withNotice) message.info('已退出登录')
}

const verifyToken = async () => {
  const { data } = await axios.get('/api/admin/auth/me', { headers: { 'X-Admin-Token': adminToken.value } })
  currentAdmin.value = data.admin || null
  await listAdminInspirations({
    limit: 1,
    offset: 0,
    review_status: 'all'
  })
}

const authenticate = async () => {
  if (loginUsername.value.trim() && loginPassword.value) {
    authLoading.value = true
    try {
      const data = await loginAdmin(loginUsername.value.trim(), loginPassword.value)
      adminToken.value = data.token
      loginTokenInput.value = data.token
      loginPassword.value = ''
      await verifyToken()
      message.success('登录成功')
      if (activeModule.value === 'inspiration_review') await fetchList(true)
    } catch (error) {
      saveAdminToken('')
      adminToken.value = ''
      message.error(extractError(error, '账号或密码错误'))
    } finally {
      authLoading.value = false
    }
    return
  }
  const token = loginTokenInput.value.trim()
  if (!token) {
    message.warning('请输入管理端 Token')
    return
  }

  authLoading.value = true
  saveAdminToken(token)
  adminToken.value = getStoredAdminToken()
  try {
    await verifyToken()
    message.success('登录成功')
    if (activeModule.value === 'inspiration_review') {
      await fetchList(true)
    }
  } catch (error) {
    logout(false)
    message.error(extractError(error, 'Token 无效或服务不可用'))
  } finally {
    authLoading.value = false
  }
}

const fetchList = async (resetPage = false) => {
  if (!hasAdminToken.value) {
    clearTableState()
    return
  }
  if (resetPage) page.value = 1

  loading.value = true
  try {
    const offset = (page.value - 1) * pageSize.value
    const data = await listAdminInspirations({
      limit: pageSize.value,
      offset,
      review_status: reviewStatus.value,
      visibility: activeModule.value === 'content_management' ? visibility.value : 'published',
      user_id: userID.value.trim(),
      q: keyword.value.trim(),
      start_date: startDate.value,
      end_date: endDate.value
    })
    items.value = data.items || []
    total.value = data.total || 0
  } catch (error) {
    if (isAuthError(error)) {
      logout(false)
      message.error('登录已失效，请重新输入 Token')
      return
    }
    clearTableState()
    message.error(extractError(error, '加载审核列表失败'))
  } finally {
    loading.value = false
  }
}

const onSearch = async () => {
  await fetchList(true)
}

const onReset = async () => {
  reviewStatus.value = activeModule.value === 'content_management' ? 'approved' : 'pending'
  userID.value = ''
  keyword.value = ''
  startDate.value = ''
  endDate.value = ''
  visibility.value = 'all'
  await fetchList(true)
}

const onPageChange = async (nextPage) => {
  page.value = nextPage
  await fetchList(false)
}

const onModuleSelect = async ({ key }) => {
  activeModule.value = String(key)
  if (activeModule.value === 'content_management') reviewStatus.value = 'approved'
  if (activeModule.value === 'inspiration_review') reviewStatus.value = 'pending'
  if (['inspiration_review', 'content_management'].includes(activeModule.value) && hasAdminToken.value) {
    await fetchList(true)
  }
}

const refreshCurrent = async () => {
  if (['inspiration_review', 'content_management'].includes(activeModule.value)) await fetchList(false)
}

const openContentEditor = (item) => {
  editingContent.value = item
  contentForm.value = {
    title: item.title || '',
    description: item.description || '',
    status: item.status || 'published'
  }
  contentEditorOpen.value = true
}

const saveContent = async () => {
  if (!editingContent.value) return
  contentEditorSaving.value = true
  try {
    await updateInspirationContent(editingContent.value.id, contentForm.value)
    contentEditorOpen.value = false
    await fetchList(false)
    message.success('内容已更新')
  } catch (error) {
    if (isAuthError(error)) {
      logout(false)
      message.error('登录已失效，请重新输入 Token')
      return
    }
    message.error(extractError(error, '更新内容失败'))
  } finally {
    contentEditorSaving.value = false
  }
}

const toggleVisibility = async (item) => {
  const status = item.status === 'hidden' ? 'published' : 'hidden'
  try {
    await updateInspirationContent(item.id, {
      title: item.title,
      description: item.description || '',
      status
    })
    await fetchList(false)
    message.success(status === 'published' ? '内容已恢复展示' : '内容已下架')
  } catch (error) {
    if (isAuthError(error)) {
      logout(false)
      message.error('登录已失效，请重新输入 Token')
      return
    }
    message.error(extractError(error, '更新上下架状态失败'))
  }
}

const doReview = async (item, action) => {
  if (!item?.id) return

  let note = ''
  if (action === 'reject') {
    const value = window.prompt('请输入驳回原因（可选）', '')
    if (value === null) return
    note = value.trim()
  }

  activePostID.value = item.id
  try {
    const data = await reviewInspiration(item.id, { action, note })
    const next = data?.item
    if (next) {
      const index = items.value.findIndex((row) => row.id === next.id)
      if (index >= 0) items.value[index] = next
    }
    message.success(action === 'approve' ? '审核通过' : '已驳回')
  } catch (error) {
    if (isAuthError(error)) {
      logout(false)
      message.error('登录已失效，请重新输入 Token')
      return
    }
    message.error(extractError(error, '提交审核失败'))
  } finally {
    activePostID.value = 0
  }
}

const columns = [
  { title: 'ID', dataIndex: 'id', width: 90 },
  { title: '封面', dataIndex: 'cover', width: 120 },
  { title: '标题', dataIndex: 'title' },
  { title: '作者', dataIndex: 'author', width: 180 },
  { title: '状态', dataIndex: 'review_status', width: 120 },
  { title: '发布时间', dataIndex: 'published_at', width: 190 },
  { title: '操作', dataIndex: 'actions', width: 230 }
]

onMounted(async () => {
  if (hasAdminToken.value) {
    loginTokenInput.value = adminToken.value
    try {
      await verifyToken()
      if (activeModule.value === 'inspiration_review') await fetchList(true)
    } catch {
      logout(false)
    }
  }
})
</script>

<template>
  <div v-if="!hasAdminToken" class="login-shell">
    <div class="login-grid">
      <section class="intro-panel">
        <span class="intro-badge">ADMIN PANEL</span>
        <h1>NanoBanana 管理端</h1>
        <p>统一管理用户、生成任务、支付、内容审核与系统配置。</p>
        <ul>
          <li>灵感内容审核</li>
          <li>账号、权限与运营数据</li>
          <li>接口、支付与首页配置</li>
        </ul>
      </section>

      <a-card class="login-card" :bordered="false">
        <div class="login-head">
          <span class="logo-mark">NB</span>
          <div>
            <h2>管理端登录</h2>
            <p>使用管理员账号登录管理后台</p>
          </div>
        </div>
        <a-alert type="info" show-icon message="仅授权管理员可访问此后台" class="login-alert" />
        <a-input v-model:value="loginUsername" size="large" placeholder="管理员账号" @press-enter="authenticate" />
        <a-input-password
          v-model:value="loginPassword"
          size="large"
          :prefix="h(LockOutlined)"
          placeholder="管理员密码"
          @press-enter="authenticate"
        />
        <a-button type="primary" size="large" block :loading="authLoading" @click="authenticate">账号登录</a-button>
        <a-divider>已有管理会话</a-divider>
        <a-input-password
          v-model:value="loginTokenInput"
          size="large"
          :prefix="h(LockOutlined)"
          placeholder="管理会话 Token"
          @press-enter="authenticate"
        />
        <a-button size="large" block :loading="authLoading" @click="authenticate">使用会话 Token 登录</a-button>
      </a-card>
    </div>
  </div>

  <a-layout v-else class="admin-layout">
    <a-layout-sider :width="232" theme="dark" class="admin-sider">
      <div class="sider-logo">
        <span class="logo-mark">NB</span>
        <div class="logo-text">
          <strong>NanoBanana</strong>
          <span>Admin Workspace</span>
        </div>
      </div>
      <a-menu
        theme="dark"
        mode="inline"
        :items="moduleMenuItems"
        :selected-keys="[activeModule]"
        @select="onModuleSelect"
      />
    </a-layout-sider>

    <a-layout>
      <a-layout-header class="admin-header">
        <div class="header-left">
          <h2>{{ moduleTitle }}</h2>
          <span>{{ moduleSubTitle }}</span>
        </div>
        <div class="header-right">
          <a-button :icon="h(ReloadOutlined)" @click="refreshCurrent" />
          <a-tag color="blue">{{ adminRoleLabel }}</a-tag>
          <a-button @click="logout">退出登录</a-button>
        </div>
      </a-layout-header>

      <a-layout-content class="admin-content">
        <AdminDashboardPage v-if="activeModule === 'dashboard'" :token="adminToken" />
        <AdminSettingsPage
          v-if="['provider_settings', 'site_settings', 'auth_settings', 'integration_settings'].includes(activeModule)"
          :token="adminToken"
          :active-tab="activeModule === 'site_settings' ? 'site' : activeModule === 'auth_settings' ? 'auth' : activeModule === 'integration_settings' ? 'integrations' : 'providers'"
        />
        <AdminModelsPage v-if="activeModule === 'model_settings'" :token="adminToken" />
        <AdminUsersPage v-if="activeModule === 'user_list'" :token="adminToken" />
        <AdminOperationsPage v-if="['generation_list', 'payment_orders', 'credit_transactions', 'audit_logs'].includes(activeModule)" :token="adminToken" :module-key="activeModule" />
        <AdminManagementPage v-if="['licenses', 'notifications', 'api_logs'].includes(activeModule)" :token="adminToken" :module-key="activeModule" />
        <AdminAccountsPage v-if="activeModule === 'admin_accounts' && currentAdmin?.role === 'owner'" :token="adminToken" />
        <AdminQualityPage v-if="['security', 'alerts', 'backups', 'task_health', 'data_export'].includes(activeModule)" :token="adminToken" :module-key="activeModule" />
        <template v-if="['inspiration_review', 'content_management'].includes(activeModule)">
          <a-row :gutter="16" class="mb16">
            <a-col :xs="24" :sm="12" :md="6">
              <a-card class="stat-card" size="small">
                <span class="stat-label">总条数</span>
                <a-statistic :value="total" />
              </a-card>
            </a-col>
            <a-col :xs="24" :sm="12" :md="6">
              <a-card class="stat-card" size="small">
                <span class="stat-label">当前页待审核</span>
                <a-statistic :value="pendingCountInPage" />
              </a-card>
            </a-col>
            <a-col :xs="24" :sm="12" :md="6">
              <a-card class="stat-card" size="small">
                <span class="stat-label">当前页已通过</span>
                <a-statistic :value="approvedCountInPage" />
              </a-card>
            </a-col>
            <a-col :xs="24" :sm="12" :md="6">
              <a-card class="stat-card" size="small">
                <span class="stat-label">当前页已驳回</span>
                <a-statistic :value="rejectedCountInPage" />
              </a-card>
            </a-col>
          </a-row>

          <a-card class="mb16 filter-card">
            <a-form layout="inline">
              <a-form-item label="审核状态">
                <a-select v-model:value="reviewStatus" style="width: 130px" :options="reviewStatusOptions" />
              </a-form-item>
              <a-form-item v-if="activeModule === 'content_management'" label="展示状态">
                <a-select
                  v-model:value="visibility"
                  style="width: 130px"
                  :options="[
                    { label: '全部', value: 'all' },
                    { label: '已上架', value: 'published' },
                    { label: '已下架', value: 'hidden' }
                  ]"
                />
              </a-form-item>
              <a-form-item label="用户 ID">
                <a-input v-model:value="userID" allow-clear style="width: 140px" />
              </a-form-item>
              <a-form-item label="关键词">
                <a-input v-model:value="keyword" allow-clear style="width: 260px" placeholder="标题/提示词/share id" />
              </a-form-item>
              <a-form-item label="开始">
                <input v-model="startDate" type="date" class="native-date" />
              </a-form-item>
              <a-form-item label="结束">
                <input v-model="endDate" type="date" class="native-date" />
              </a-form-item>
              <a-form-item>
                <a-button type="primary" :disabled="loading" @click="onSearch">查询</a-button>
              </a-form-item>
              <a-form-item>
                <a-button :disabled="loading" @click="onReset">重置</a-button>
              </a-form-item>
            </a-form>
          </a-card>

          <a-card class="table-card">
            <a-table
              :columns="columns"
              :data-source="items"
              :loading="loading"
              :pagination="false"
              :row-key="(record) => record.id"
              size="middle"
              :scroll="{ x: 1000 }"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.dataIndex === 'cover'">
                  <div class="cover-box">
                    <video
                      v-if="isVideoPost(record) && record.video_url"
                      :src="record.video_url"
                      :poster="record.cover_url"
                      muted
                      playsinline
                      preload="metadata"
                    />
                    <img v-else :src="record.cover_url || record.images?.[0]" alt="cover" loading="lazy" />
                  </div>
                </template>
                <template v-else-if="column.dataIndex === 'title'">
                  <div class="title-cell">
                    <strong>{{ record.title || '未命名内容' }}</strong>
                    <span class="muted">share: {{ record.share_id }}</span>
                  </div>
                </template>
                <template v-else-if="column.dataIndex === 'author'">
                  <div class="title-cell">
                    <span>{{ record.author?.nickname || '-' }}</span>
                    <span class="muted">UID: {{ record.author?.user_id || '-' }}</span>
                  </div>
                </template>
                <template v-else-if="column.dataIndex === 'review_status'">
                  <div class="status-cell">
                    <a-tag :color="statusColor(record.review_status)">{{ statusText(record.review_status) }}</a-tag>
                    <a-tag v-if="activeModule === 'content_management'" :color="record.status === 'hidden' ? 'default' : 'success'">
                      {{ record.status === 'hidden' ? '已下架' : '已上架' }}
                    </a-tag>
                  </div>
                </template>
                <template v-else-if="column.dataIndex === 'published_at'">
                  {{ formatTime(record.published_at) }}
                </template>
                <template v-else-if="column.dataIndex === 'actions'">
                  <div class="action-cell">
                    <template v-if="activeModule === 'content_management'">
                      <a-button type="primary" size="small" @click="openContentEditor(record)">编辑</a-button>
                      <a-button size="small" @click="toggleVisibility(record)">
                        {{ record.status === 'hidden' ? '恢复' : '下架' }}
                      </a-button>
                    </template>
                    <template v-else>
                    <a-button
                      type="primary"
                      size="small"
                      :disabled="record.review_status === 'approved'"
                      :loading="activePostID === record.id"
                      @click="doReview(record, 'approve')"
                    >
                      通过
                    </a-button>
                    <a-button
                      type="primary"
                      danger
                      ghost
                      size="small"
                      :disabled="record.review_status === 'rejected'"
                      :loading="activePostID === record.id"
                      @click="doReview(record, 'reject')"
                    >
                      驳回
                    </a-button>
                    </template>
                  </div>
                </template>
              </template>
            </a-table>
            <div class="table-pagination">
              <a-pagination
                :current="page"
                :page-size="pageSize"
                :total="total"
                :show-size-changer="false"
                @change="onPageChange"
              />
            </div>
          </a-card>
        </template>

        <a-modal
          v-model:open="contentEditorOpen"
          title="编辑运营内容"
          ok-text="保存"
          cancel-text="取消"
          :confirm-loading="contentEditorSaving"
          @ok="saveContent"
        >
          <a-form layout="vertical">
            <a-form-item label="标题">
              <a-input v-model:value="contentForm.title" :maxlength="200" show-count />
            </a-form-item>
            <a-form-item label="描述">
              <a-textarea v-model:value="contentForm.description" :maxlength="1000" :rows="5" show-count />
            </a-form-item>
            <a-form-item label="展示状态" required>
              <a-radio-group v-model:value="contentForm.status">
                <a-radio value="published">上架</a-radio>
                <a-radio value="hidden">下架</a-radio>
              </a-radio-group>
            </a-form-item>
          </a-form>
        </a-modal>

      </a-layout-content>
    </a-layout>
  </a-layout>
</template>

<style scoped>
.login-shell {
  min-height: 100vh;
  padding: 24px;
  display: flex;
  align-items: center;
  justify-content: center;
  background:
    radial-gradient(circle at 10% 15%, rgba(22, 119, 255, 0.18), transparent 36%),
    radial-gradient(circle at 84% 5%, rgba(0, 21, 41, 0.16), transparent 42%),
    #f3f6fb;
}

.login-grid {
  width: 100%;
  max-width: 1080px;
  display: grid;
  grid-template-columns: 1.1fr 1fr;
  gap: 18px;
}

.intro-panel {
  border-radius: 16px;
  padding: 34px;
  color: #fff;
  background:
    radial-gradient(circle at 20% 20%, rgba(126, 194, 255, 0.3), transparent 40%),
    linear-gradient(150deg, #0a315f 0%, #0b3a73 50%, #1b4f9d 100%);
  box-shadow: 0 16px 40px rgba(16, 58, 110, 0.25);
}

.intro-badge {
  font-size: 11px;
  letter-spacing: 0.12em;
  opacity: 0.78;
}

.intro-panel h1 {
  margin: 14px 0 10px;
  font-size: 36px;
  line-height: 1.15;
}

.intro-panel p {
  margin: 0;
  font-size: 15px;
  color: rgba(255, 255, 255, 0.86);
}

.intro-panel ul {
  margin: 22px 0 0;
  padding-left: 18px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.login-card {
  border-radius: 16px;
  box-shadow: 0 12px 36px rgba(0, 0, 0, 0.08);
}

.login-head {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 12px;
}

.login-head h2 {
  margin: 0;
  font-size: 22px;
}

.login-head p {
  margin: 2px 0 0;
  color: rgba(0, 0, 0, 0.45);
  font-size: 13px;
}

.login-alert {
  margin-bottom: 12px;
}

.admin-layout {
  min-height: 100vh;
  background: #f3f5f9;
}

.admin-sider {
  box-shadow: 2px 0 10px rgba(0, 21, 41, 0.35);
}

.sider-logo {
  height: 64px;
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 0 16px;
}

.logo-mark {
  width: 30px;
  height: 30px;
  border-radius: 7px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-weight: 700;
  color: #001529;
  background: linear-gradient(135deg, #8fccff, #ffffff);
}

.logo-text {
  display: flex;
  flex-direction: column;
  color: #fff;
  line-height: 1.1;
}

.logo-text strong {
  font-size: 13px;
}

.logo-text span {
  font-size: 12px;
  color: rgba(255, 255, 255, 0.72);
}

.admin-header {
  height: 64px;
  padding: 0 20px;
  background: #fff;
  border-bottom: 1px solid #e9edf3;
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.header-left {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.header-left h2 {
  margin: 0;
  font-size: 18px;
  font-weight: 600;
  color: rgba(0, 0, 0, 0.88);
}

.header-left span {
  color: rgba(0, 0, 0, 0.45);
  font-size: 12px;
}

.header-right {
  display: flex;
  align-items: center;
  gap: 8px;
}

.admin-content {
  padding: 16px;
}

.mb16 {
  margin-bottom: 16px;
}

.stat-card {
  border: 1px solid #eef2f8;
}

.stat-label {
  display: block;
  color: rgba(0, 0, 0, 0.45);
  font-size: 12px;
  margin-bottom: 4px;
}

.filter-card,
.table-card {
  border: 1px solid #edf1f7;
}

.cover-box {
  width: 72px;
  height: 72px;
  border-radius: 8px;
  overflow: hidden;
  background: #f5f5f5;
  border: 1px solid #f0f0f0;
}

.cover-box img,
.cover-box video {
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.title-cell {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.title-cell strong {
  color: rgba(0, 0, 0, 0.88);
}

.muted {
  color: rgba(0, 0, 0, 0.45);
  font-size: 12px;
}

.action-cell {
  display: flex;
  gap: 8px;
}

.status-cell {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.table-pagination {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}

.native-date {
  width: 138px;
  height: 32px;
  border: 1px solid #d9d9d9;
  border-radius: 6px;
  padding: 0 10px;
  background: #fff;
}

:deep(.ant-table-tbody > tr:hover > td) {
  background: #f7faff !important;
}

@media (max-width: 1200px) {
  .login-grid {
    grid-template-columns: 1fr;
  }

  .intro-panel {
    min-height: 220px;
  }
}

@media (max-width: 900px) {
  .admin-header {
    padding: 0 12px;
  }

  .header-right {
    gap: 6px;
  }

  .admin-content {
    padding: 12px;
  }
}

@media (max-width: 640px) {
  .login-shell {
    padding: 12px;
  }

  .intro-panel {
    padding: 20px;
  }

  .intro-panel h1 {
    font-size: 28px;
  }
}
</style>
