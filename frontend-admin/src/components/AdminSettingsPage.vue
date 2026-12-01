<script setup>
import { onMounted, reactive, ref } from 'vue'
import axios from 'axios'
import message from 'ant-design-vue/es/message'

const props = defineProps({
  token: { type: String, required: true },
  activeTab: { type: String, default: 'providers' }
})
const loading = ref(false)
const saving = ref(false)
const testing = ref('')
const syncingModels = ref(false)
const modelCatalog = ref([])
const enabledImageModels = ref([])
const enabledVideoModels = ref([])
const secretsSet = reactive({})
const clearKeys = reactive({ google: false, volcengine: false, deepseek: false, sub2api: false, sub2apiImage: false, sub2apiVideo: false, smtp: false, oauth: false, wechat: false, credit: false, rainbow: false })
const clearStorageSecret = ref(false)
const settings = reactive({
  registration_enabled: true, email_password_login_enabled: true, email_code_login_enabled: true,
  registration_gift_credits: 10, invitation_reward_credits: 10, invitation_reward_limit: 500,
  google_base_url: '', google_api_key: '', volcengine_base_url: '', volcengine_api_key: '',
  deepseek_base_url: '', deepseek_model: '', deepseek_api_key: '', prompt_optimize_credits: 1,
  sub2api_enabled: false, sub2api_base_url: '', sub2api_api_key: '', sub2api_image_model: '',
  sub2api_image_base_url: '', sub2api_image_api_key: '', sub2api_video_base_url: '', sub2api_video_api_key: '',
  sub2api_image_endpoint: '/v1/images/generations', sub2api_video_model: '',
  sub2api_video_endpoint: '/v1/videos', sub2api_video_status_endpoint: '/v1/videos/{id}',
  site_title: '', site_description: '', site_keywords: '', site_author: '', site_og_image: '',
  footer_html: '', footer_links_json: '[]',
  smtp_host: '', smtp_port: '587', smtp_user: '', smtp_password: '', smtp_from_email: '', smtp_from_name: '',
  linuxdo_oauth_enabled: false, linuxdo_client_id: '', linuxdo_client_secret: '', oauth_redirect_url: '',
  wechat_oauth_enabled: false, wechat_app_id: '', wechat_app_secret: '', wechat_oauth_redirect_url: '',
  linuxdo_credit_enabled: false, linuxdo_credit_pid: '', linuxdo_credit_key: '', linuxdo_credit_notify_url: '', linuxdo_credit_return_url: '',
  rainbow_epay_enabled: false, rainbow_epay_base_url: '', rainbow_epay_pid: '', rainbow_epay_key: '', rainbow_epay_notify_url: '', rainbow_epay_return_url: '', rainbow_epay_pay_type: 'alipay',
  payment_plans_json: '[]',
  image_pricing_json: '',
  oss_endpoint: '', oss_region: '', oss_bucket_name: '', oss_access_key_id: '', oss_access_key_secret: '', oss_public_domain: '',
})
const headers = () => ({ 'X-Admin-Token': props.token })

async function testIntegration(provider) {
  testing.value = provider
  try {
    const { data } = await axios.post('/api/admin/test-integration', { provider }, { headers: headers() })
    if (data.ok) message.success(data.message)
    else message.warning(data.message || '接口测试失败')
  } catch (error) {
    message.error(error.response?.data?.error || '接口测试失败')
  } finally { testing.value = '' }
}

async function loadSettings() {
  loading.value = true
  try {
    const { data } = await axios.get('/api/admin/settings', { headers: headers() })
    Object.assign(settings, data.settings || {})
    Object.assign(secretsSet, data.secrets_set || {})
  } catch (error) {
    message.error(error.response?.data?.error || '加载设置失败')
  } finally { loading.value = false }
}

async function loadModelCatalog() {
  try {
    const { data } = await axios.get('/api/admin/models', { headers: headers() })
    modelCatalog.value = data.models || []
    syncEnabledSelections()
  } catch (error) {
    message.error(error.response?.data?.error || '加载已同步模型失败')
  }
}

async function syncModelCatalog() {
  syncingModels.value = true
  try {
    const { data } = await axios.post('/api/admin/models/sync', {}, { headers: headers() })
    modelCatalog.value = data.models || []
    syncEnabledSelections()
    message.success(`已同步 ${modelCatalog.value.length} 个模型`)
  } catch (error) {
    message.error(error.response?.data?.error || '同步 Sub2API 模型失败')
  } finally {
    syncingModels.value = false
  }
}

function syncEnabledSelections() {
  enabledImageModels.value = modelCatalog.value.filter(model => model.modalities?.includes('image') && (model.customer_modalities?.length ? model.customer_modalities.includes('image') : model.enabled)).map(model => model.id)
  enabledVideoModels.value = modelCatalog.value.filter(model => model.modalities?.includes('video') && (model.customer_modalities?.length ? model.customer_modalities.includes('video') : model.enabled)).map(model => model.id)
}

function applyEnabledSelections() {
  const imageSet = new Set(enabledImageModels.value)
  const videoSet = new Set(enabledVideoModels.value)
  modelCatalog.value = modelCatalog.value.map(model => ({
    ...model,
    customer_modalities: [
      ...(model.modalities?.includes('image') && imageSet.has(model.id) ? ['image'] : []),
      ...(model.modalities?.includes('video') && videoSet.has(model.id) ? ['video'] : []),
      ...(model.modalities?.includes('chat') && model.customer_modalities?.includes('chat') ? ['chat'] : [])
    ],
    enabled: (model.modalities?.includes('image') && imageSet.has(model.id)) ||
      (model.modalities?.includes('video') && videoSet.has(model.id)) ||
      (model.modalities?.includes('chat') && model.customer_modalities?.includes('chat'))
  }))
}

async function saveSettings() {
  saving.value = true
  try {
    applyEnabledSelections()
    await axios.put('/api/admin/models', { models: modelCatalog.value }, { headers: headers() })
    const payload = { ...settings }
    payload.clear_google_key = clearKeys.google
    payload.clear_volcengine_key = clearKeys.volcengine
    payload.clear_deepseek_key = clearKeys.deepseek
    payload.clear_sub2api_key = clearKeys.sub2api
    payload.clear_sub2api_image_api_key = clearKeys.sub2apiImage
    payload.clear_sub2api_video_api_key = clearKeys.sub2apiVideo
    payload.clear_smtp_password = clearKeys.smtp
    payload.clear_linuxdo_client_secret = clearKeys.oauth
    payload.clear_wechat_app_secret = clearKeys.wechat
    payload.clear_linuxdo_credit_key = clearKeys.credit
    payload.clear_rainbow_epay_key = clearKeys.rainbow
    payload.clear_oss_access_key_secret = clearStorageSecret.value
    payload.footer_links_json = typeof payload.footer_links_json === 'string'
      ? payload.footer_links_json
      : JSON.stringify(payload.footer_links_json || [])
    await axios.put('/api/admin/settings', payload, { headers: headers() })
    settings.google_api_key = ''
    settings.volcengine_api_key = ''
    settings.deepseek_api_key = ''
    settings.sub2api_api_key = ''
    settings.sub2api_image_api_key = ''
    settings.sub2api_video_api_key = ''
    settings.smtp_password = ''
    settings.linuxdo_client_secret = ''
    settings.wechat_app_secret = ''
    settings.linuxdo_credit_key = ''
    settings.rainbow_epay_key = ''
    settings.oss_access_key_id = ''
    settings.oss_access_key_secret = ''
    clearStorageSecret.value = false
    Object.keys(clearKeys).forEach(key => { clearKeys[key] = false })
    message.success('设置已保存')
    await loadSettings()
  } catch (error) {
    message.error(error.response?.data?.error || '保存设置失败')
  } finally { saving.value = false }
}

onMounted(() => {
  loadSettings()
  loadModelCatalog()
})
</script>

<template>
  <div class="settings-page">
    <a-spin :spinning="loading">
      <a-tabs :active-key="props.activeTab">
        <a-tab-pane key="auth" tab="注册与登录">
          <a-form layout="vertical" class="settings-form site-form">
            <a-alert type="info" show-icon message="账号注册策略" description="关闭注册不会影响已有账号登录，也不会关闭密码找回。注册赠送和邀请奖励适用于后续新用户。" />
            <a-form-item label="开放新用户注册"><a-switch v-model:checked="settings.registration_enabled" /></a-form-item>
            <a-form-item label="允许邮箱密码登录"><a-switch v-model:checked="settings.email_password_login_enabled" /></a-form-item>
            <a-form-item label="允许邮箱验证码登录"><a-switch v-model:checked="settings.email_code_login_enabled" /></a-form-item>
            <a-form-item label="注册赠送钻石"><a-input-number v-model:value="settings.registration_gift_credits" :min="0" :max="1000000" /></a-form-item>
            <a-form-item label="每次邀请奖励钻石"><a-input-number v-model:value="settings.invitation_reward_credits" :min="0" :max="1000000" /></a-form-item>
            <a-form-item label="每位用户邀请奖励累计上限"><a-input-number v-model:value="settings.invitation_reward_limit" :min="0" :max="100000000" /></a-form-item>
            <a-button type="primary" :loading="saving" @click="saveSettings">保存账号设置</a-button>
          </a-form>
        </a-tab-pane>
        <a-tab-pane key="providers" tab="接口设置">
          <a-form layout="vertical" class="settings-form">
            <a-alert type="info" show-icon message="服务商配置" description="留空密钥会保留后台保存的密钥。清除后台密钥请勾选对应选项。若密钥还配置在环境变量中，清除后台密钥后仍会使用环境变量。修改后立即生效。" />
            <a-row :gutter="20">
              <a-col :xs="24" :xl="12"><h3>Google Gemini / Veo</h3>
                <a-form-item label="API Base URL"><a-input v-model:value="settings.google_base_url" placeholder="https://generativelanguage.googleapis.com/v1beta" /></a-form-item>
                <a-form-item label="API Key"><a-input-password v-model:value="settings.google_api_key" :placeholder="secretsSet.google_api_key ? '已配置，留空保持不变' : '填写 API Key'" /><a-checkbox v-if="secretsSet.google_api_key" v-model:checked="clearKeys.google">清除已保存密钥</a-checkbox></a-form-item>
                <a-button :loading="testing === 'google'" @click="testIntegration('google')">测试接口</a-button>
              </a-col>
              <a-col :xs="24" :xl="12"><h3>火山引擎图片 / 视频</h3>
                <a-form-item label="API Base URL"><a-input v-model:value="settings.volcengine_base_url" placeholder="https://ark.cn-beijing.volces.com/api/v3" /></a-form-item>
                <a-form-item label="API Key"><a-input-password v-model:value="settings.volcengine_api_key" :placeholder="secretsSet.volcengine_api_key ? '已配置，留空保持不变' : '填写 API Key'" /><a-checkbox v-if="secretsSet.volcengine_api_key" v-model:checked="clearKeys.volcengine">清除已保存密钥</a-checkbox></a-form-item>
                <a-button :loading="testing === 'volcengine'" @click="testIntegration('volcengine')">测试接口</a-button>
              </a-col>
              <a-col :xs="24" :xl="12"><h3>提示词优化</h3>
                <a-form-item label="API Base URL"><a-input v-model:value="settings.deepseek_base_url" placeholder="https://api.deepseek.com" /></a-form-item>
                <a-form-item label="模型"><a-input v-model:value="settings.deepseek_model" placeholder="deepseek-chat" /></a-form-item>
                <a-form-item label="API Key"><a-input-password v-model:value="settings.deepseek_api_key" :placeholder="secretsSet.deepseek_api_key ? '已配置，留空保持不变' : '填写 API Key'" /><a-checkbox v-if="secretsSet.deepseek_api_key" v-model:checked="clearKeys.deepseek">清除已保存密钥</a-checkbox></a-form-item>
                <a-button :loading="testing === 'deepseek'" @click="testIntegration('deepseek')">测试接口</a-button>
                <a-form-item label="每次提示词优化消耗钻石"><a-input-number v-model:value="settings.prompt_optimize_credits" :min="0" :max="10000" /></a-form-item>
              </a-col>
              <a-col :xs="24" :xl="12"><h3>Sub2API 中转</h3>
                <a-form-item label="启用 Sub2API"><a-switch v-model:checked="settings.sub2api_enabled" /></a-form-item>
                <a-alert type="info" show-icon message="图片和视频通道分别配置" description="图片请求只使用图片通道，视频创建和状态查询只使用视频通道。旧的共享 Base URL 和 API Key 仍可作为兼容回退。" />
                <a-form-item label="兼容共享 Base URL"><a-input v-model:value="settings.sub2api_base_url" placeholder="可选，仅用于兼容旧配置" /></a-form-item>
                <a-form-item label="兼容共享 API Key"><a-input-password v-model:value="settings.sub2api_api_key" :placeholder="secretsSet.sub2api_api_key ? '已配置，留空保持不变' : '可选，仅用于兼容旧配置'" /><a-checkbox v-if="secretsSet.sub2api_api_key" v-model:checked="clearKeys.sub2api">清除已保存密钥</a-checkbox></a-form-item>
                <a-form-item label="图片通道 Base URL"><a-input v-model:value="settings.sub2api_image_base_url" placeholder="https://图片中转站域名" /></a-form-item>
                <a-form-item label="图片通道 API Key"><a-input-password v-model:value="settings.sub2api_image_api_key" :placeholder="secretsSet.sub2api_image_api_key ? '已配置，留空保持不变' : '填写图片通道 API Key'" /><a-checkbox v-if="secretsSet.sub2api_image_api_key" v-model:checked="clearKeys.sub2apiImage">清除图片通道密钥</a-checkbox></a-form-item>
                <a-form-item label="图片模型">
                  <a-select v-model:value="settings.sub2api_image_model" allow-clear show-search option-filter-prop="label" placeholder="先同步模型，再选择图片模型">
                    <a-select-option v-for="model in modelCatalog.filter(item => item.modalities?.includes('image'))" :key="model.id" :value="model.id" :label="`${model.name} (${model.id})`">{{ model.name }} ({{ model.id }})</a-select-option>
                  </a-select>
                </a-form-item>
                <a-form-item label="允许客户使用的图片模型">
                  <a-checkbox-group v-model:value="enabledImageModels" class="model-checkboxes">
                    <a-checkbox v-for="model in modelCatalog.filter(item => item.modalities?.includes('image'))" :key="model.id" :value="model.id">{{ model.name }} ({{ model.id }})</a-checkbox>
                  </a-checkbox-group>
                </a-form-item>
                <a-form-item label="图片生成路径"><a-input v-model:value="settings.sub2api_image_endpoint" placeholder="/v1/images/generations" /></a-form-item>
                <a-form-item label="视频通道 Base URL"><a-input v-model:value="settings.sub2api_video_base_url" placeholder="https://视频中转站域名" /></a-form-item>
                <a-form-item label="视频通道 API Key"><a-input-password v-model:value="settings.sub2api_video_api_key" :placeholder="secretsSet.sub2api_video_api_key ? '已配置，留空保持不变' : '填写视频通道 API Key'" /><a-checkbox v-if="secretsSet.sub2api_video_api_key" v-model:checked="clearKeys.sub2apiVideo">清除视频通道密钥</a-checkbox></a-form-item>
                <a-form-item label="视频模型">
                  <a-select v-model:value="settings.sub2api_video_model" allow-clear show-search option-filter-prop="label" placeholder="先同步模型，再选择视频模型">
                    <a-select-option v-for="model in modelCatalog.filter(item => item.modalities?.includes('video'))" :key="model.id" :value="model.id" :label="`${model.name} (${model.id})`">{{ model.name }} ({{ model.id }})</a-select-option>
                  </a-select>
                </a-form-item>
                <a-form-item label="允许客户使用的视频模型">
                  <a-checkbox-group v-model:value="enabledVideoModels" class="model-checkboxes">
                    <a-checkbox v-for="model in modelCatalog.filter(item => item.modalities?.includes('video'))" :key="model.id" :value="model.id">{{ model.name }} ({{ model.id }})</a-checkbox>
                  </a-checkbox-group>
                </a-form-item>
                <a-form-item label="创建视频任务路径"><a-input v-model:value="settings.sub2api_video_endpoint" placeholder="/v1/videos" /></a-form-item>
                <a-form-item label="查询视频状态路径"><a-input v-model:value="settings.sub2api_video_status_endpoint" placeholder="/v1/videos/{id}" /></a-form-item>
                <a-space>
                  <a-button :loading="syncingModels" @click="syncModelCatalog">同步 Sub2API 模型</a-button>
                  <a-button :loading="testing === 'sub2api_image'" @click="testIntegration('sub2api_image')">测试图片通道</a-button>
                  <a-button :loading="testing === 'sub2api_video'" @click="testIntegration('sub2api_video')">测试视频通道</a-button>
                </a-space>
              </a-col>
              <a-col :xs="24" :xl="12"><h3>图片模型计费</h3>
                <a-alert type="info" show-icon message="图片模型按尺寸设置单张钻石价格" description="同步后到“模型与定价”启用图片模型并填写 1K、2K、4K 单价，保存后返回此处选择模型。前台会按选择的尺寸扣费。" />
              </a-col>
            </a-row>
            <a-button type="primary" :loading="saving" @click="saveSettings">保存接口设置</a-button>
          </a-form>
        </a-tab-pane>
        <a-tab-pane key="integrations" tab="邮件与支付">
          <a-form layout="vertical" class="settings-form">
            <a-alert type="info" show-icon message="运行时集成配置" description="保存后立即生效。密码和商户密钥不会回显，留空表示保留已保存值。" />
            <a-row :gutter="20">
              <a-col :xs="24" :xl="12"><h3>SMTP 邮件</h3>
                <a-form-item label="SMTP 主机"><a-input v-model:value="settings.smtp_host" placeholder="smtp.qq.com" /></a-form-item>
                <a-form-item label="SMTP 端口"><a-input v-model:value="settings.smtp_port" placeholder="587" /></a-form-item>
                <a-form-item label="SMTP 用户名"><a-input v-model:value="settings.smtp_user" /></a-form-item>
                <a-form-item label="SMTP 密码"><a-input-password v-model:value="settings.smtp_password" :placeholder="secretsSet.smtp_password ? '已配置，留空保持不变' : '填写 SMTP 密码'" /><a-checkbox v-if="secretsSet.smtp_password" v-model:checked="clearKeys.smtp">清除已保存密码</a-checkbox></a-form-item>
                <a-form-item label="发件人邮箱"><a-input v-model:value="settings.smtp_from_email" /></a-form-item>
                <a-form-item label="发件人名称"><a-input v-model:value="settings.smtp_from_name" /></a-form-item>
                <a-button :loading="testing === 'smtp'" @click="testIntegration('smtp')">测试 SMTP 连通性</a-button>
              </a-col>
              <a-col :xs="24" :xl="12"><h3>Linux.do 登录</h3>
                <a-form-item label="启用 OAuth 登录"><a-switch v-model:checked="settings.linuxdo_oauth_enabled" /></a-form-item>
                <a-form-item label="Client ID"><a-input v-model:value="settings.linuxdo_client_id" /></a-form-item>
                <a-form-item label="Client Secret"><a-input-password v-model:value="settings.linuxdo_client_secret" :placeholder="secretsSet.linuxdo_client_secret ? '已配置，留空保持不变' : '填写 Client Secret'" /><a-checkbox v-if="secretsSet.linuxdo_client_secret" v-model:checked="clearKeys.oauth">清除已保存密钥</a-checkbox></a-form-item>
                <a-form-item label="OAuth 回调地址"><a-input v-model:value="settings.oauth_redirect_url" placeholder="https://你的域名/oauth/callback" /></a-form-item>
              </a-col>
              <a-col :xs="24" :xl="12"><h3>微信网站扫码登录</h3>
                <a-alert type="info" show-icon message="微信开放平台网站应用" description="请填写网站应用的 AppID、AppSecret。授权回调地址应为 https://你的域名/oauth/callback?provider=wechat，并需在微信开放平台配置授权域名。" />
                <a-form-item label="启用微信登录"><a-switch v-model:checked="settings.wechat_oauth_enabled" /></a-form-item>
                <a-form-item label="AppID"><a-input v-model:value="settings.wechat_app_id" /></a-form-item>
                <a-form-item label="AppSecret"><a-input-password v-model:value="settings.wechat_app_secret" :placeholder="secretsSet.wechat_app_secret ? '已配置，留空保持不变' : '填写 AppSecret'" /><a-checkbox v-if="secretsSet.wechat_app_secret" v-model:checked="clearKeys.wechat">清除已保存密钥</a-checkbox></a-form-item>
                <a-form-item label="OAuth 回调地址"><a-input v-model:value="settings.wechat_oauth_redirect_url" placeholder="https://你的域名/oauth/callback" /></a-form-item>
              </a-col>
              <a-col :xs="24" :xl="12"><h3>彩虹易支付</h3>
                <a-alert type="info" show-icon message="支付回调地址" description="将异步通知地址填写为 https://你的域名/api/payment/notify/rainbow，支付方式可填 alipay、wxpay、qqpay 或服务商支持的值。" />
                <a-form-item label="启用支付"><a-switch v-model:checked="settings.rainbow_epay_enabled" /></a-form-item>
                <a-form-item label="网关 Base URL"><a-input v-model:value="settings.rainbow_epay_base_url" placeholder="https://pay.example.com" /></a-form-item>
                <a-form-item label="商户 PID"><a-input v-model:value="settings.rainbow_epay_pid" /></a-form-item>
                <a-form-item label="商户密钥"><a-input-password v-model:value="settings.rainbow_epay_key" :placeholder="secretsSet.rainbow_epay_key ? '已配置，留空保持不变' : '填写商户密钥'" /><a-checkbox v-if="secretsSet.rainbow_epay_key" v-model:checked="clearKeys.rainbow">清除已保存密钥</a-checkbox></a-form-item>
                <a-form-item label="支付方式"><a-input v-model:value="settings.rainbow_epay_pay_type" placeholder="alipay" /></a-form-item>
                <a-form-item label="异步通知地址"><a-input v-model:value="settings.rainbow_epay_notify_url" placeholder="https://你的域名/api/payment/notify/rainbow" /></a-form-item>
                <a-form-item label="支付返回地址"><a-input v-model:value="settings.rainbow_epay_return_url" placeholder="https://你的域名" /></a-form-item>
                <a-form-item label="支付套餐 JSON"><a-textarea v-model:value="settings.payment_plans_json" :rows="7" placeholder='[{"key":"starter","name":"入门版","amount":"12.90","diamonds":100,"recommended":false}]' /></a-form-item>
                <a-button :loading="testing === 'rainbow_epay'" @click="testIntegration('rainbow_epay')">测试网关连通性</a-button>
              </a-col>
              <a-col :xs="24" :xl="12"><h3>阿里云 OSS 存储</h3>
                <a-form-item label="Endpoint"><a-input v-model:value="settings.oss_endpoint" placeholder="oss-cn-hangzhou.aliyuncs.com" /></a-form-item>
                <a-form-item label="Region"><a-input v-model:value="settings.oss_region" placeholder="cn-hangzhou" /></a-form-item>
                <a-form-item label="Bucket"><a-input v-model:value="settings.oss_bucket_name" /></a-form-item>
                <a-form-item label="AccessKey ID"><a-input v-model:value="settings.oss_access_key_id" /></a-form-item>
                <a-form-item label="AccessKey Secret"><a-input-password v-model:value="settings.oss_access_key_secret" :placeholder="secretsSet.oss_access_key_secret ? '已配置，留空保持不变' : '填写 AccessKey Secret'" /><a-checkbox v-if="secretsSet.oss_access_key_secret" v-model:checked="clearStorageSecret">清除已保存密钥</a-checkbox></a-form-item>
                <a-form-item label="公开访问域名"><a-input v-model:value="settings.oss_public_domain" placeholder="https://cdn.example.com" /></a-form-item>
                <a-button :loading="testing === 'oss'" @click="testIntegration('oss')">测试 OSS 配置</a-button>
              </a-col>
            </a-row>
            <a-button type="primary" :loading="saving" @click="saveSettings">保存集成设置</a-button>
          </a-form>
        </a-tab-pane>
        <a-tab-pane key="site" tab="首页设置">
          <a-form layout="vertical" class="settings-form site-form">
            <a-alert type="info" show-icon message="搜索引擎与页脚内容" description="修改后前台刷新即可生效。页脚支持 HTML，请只填写可信内容。" />
            <a-form-item label="SEO 标题"><a-input v-model:value="settings.site_title" maxlength="200" /></a-form-item>
            <a-form-item label="SEO 描述"><a-textarea v-model:value="settings.site_description" :rows="3" maxlength="1000" /></a-form-item>
            <a-form-item label="SEO 关键词"><a-textarea v-model:value="settings.site_keywords" :rows="2" maxlength="1000" /></a-form-item>
            <a-form-item label="作者"><a-input v-model:value="settings.site_author" /></a-form-item>
            <a-form-item label="社交分享图片 URL"><a-input v-model:value="settings.site_og_image" /></a-form-item>
            <a-form-item label="页脚 HTML"><a-textarea v-model:value="settings.footer_html" :rows="5" /></a-form-item>
            <a-form-item label="页脚链接 JSON"><a-textarea v-model:value="settings.footer_links_json" :rows="5" placeholder='[{"label":"备案号","url":"https://..."}]' /></a-form-item>
            <a-button type="primary" :loading="saving" @click="saveSettings">保存首页设置</a-button>
          </a-form>
        </a-tab-pane>
      </a-tabs>
    </a-spin>
  </div>
</template>

<style scoped>
.settings-page { max-width: 1120px; }
.settings-form { padding: 12px 4px 24px; }
.settings-form h3 { margin: 16px 0; font-size: 16px; }
.site-form { max-width: 820px; }
.model-checkboxes { display: grid; gap: 8px; }
</style>
