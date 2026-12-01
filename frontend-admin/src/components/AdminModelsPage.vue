<script setup>
import { h, onMounted, ref } from 'vue'
import axios from 'axios'
import message from 'ant-design-vue/es/message'
import { ReloadOutlined, SaveOutlined } from '@ant-design/icons-vue'

const props = defineProps({ token: { type: String, required: true } })
const models = ref([])
const loading = ref(false)
const saving = ref(false)
const syncing = ref(false)
const headers = () => ({ 'X-Admin-Token': props.token })

const toEditable = (model) => ({
  ...model,
  modalities: Array.isArray(model.modalities) ? [...model.modalities] : ['chat'],
  imagePrices: {
    '1K': model.image_prices?.['1K'] ?? null,
    '2K': model.image_prices?.['2K'] ?? null,
    '4K': model.image_prices?.['4K'] ?? null,
  },
  extraImagePrices: Object.entries(model.image_prices || {})
    .filter(([size]) => !['1K', '2K', '4K'].includes(size))
    .map(([size, credits]) => `${size}=${credits}`).join(', ')
})

async function loadModels() {
  loading.value = true
  try {
    const { data } = await axios.get('/api/admin/models', { headers: headers() })
    models.value = (data.models || []).map(toEditable)
  } catch (error) {
    message.error(error.response?.data?.error || '加载模型清单失败')
  } finally {
    loading.value = false
  }
}

async function syncModels() {
  syncing.value = true
  try {
    const { data } = await axios.post('/api/admin/models/sync', {}, { headers: headers() })
    models.value = (data.models || []).map(toEditable)
    message.success(`已同步 ${models.value.length} 个模型`)
  } catch (error) {
    message.error(error.response?.data?.error || '同步 Sub2API 模型失败')
  } finally {
    syncing.value = false
  }
}

function parseExtraImagePrices(value) {
  const prices = {}
  for (const entry of value.split(',').map((item) => item.trim()).filter(Boolean)) {
    const [size, rawCredits] = entry.split('=').map((item) => item.trim())
    const credits = Number(rawCredits)
    if (!size || !Number.isInteger(credits) || credits <= 0) throw new Error('图片价格格式应为 1K=10, 2K=20')
    prices[size] = credits
  }
  return prices
}

async function saveModels() {
  saving.value = true
  try {
    const payload = models.value.map(({ imagePrices, extraImagePrices, ...model }) => ({
      ...model,
      customer_modalities: model.enabled ? model.modalities : [],
      image_prices: model.modalities.includes('image') ? {
        ...parseExtraImagePrices(extraImagePrices || ''),
        ...Object.fromEntries(['1K', '2K', '4K']
          .filter((size) => Number.isInteger(Number(imagePrices?.[size])) && Number(imagePrices[size]) > 0)
          .map((size) => [size, Number(imagePrices[size])]))
      } : {},
      video_credits_per_second: model.modalities.includes('video') ? Number(model.video_credits_per_second || 0) : 0,
      chat_input_credits_per_1k: Number(model.chat_input_credits_per_1k || 0),
      chat_output_credits_per_1k: Number(model.chat_output_credits_per_1k || 0)
    }))
    await axios.put('/api/admin/models', { models: payload }, { headers: headers() })
    message.success('模型与价格已保存')
    await loadModels()
  } catch (error) {
    message.error(error.message || error.response?.data?.error || '保存模型配置失败')
  } finally {
    saving.value = false
  }
}

const modalityOptions = [
  { label: '对话', value: 'chat' },
  { label: '图片', value: 'image' },
  { label: '视频', value: 'video' }
]

onMounted(loadModels)
</script>

<template>
  <div class="models-page">
    <a-alert
      class="models-note"
      type="info"
      show-icon
      message="Sub2API 模型与计费"
      description="模型列表通过 Sub2API 的 /v1/models 同步。同步后请按实际能力勾选用途，并设置本站扣除的钻石价格。"
    />
    <div class="models-toolbar">
      <span>共 {{ models.length }} 个模型</span>
      <div class="toolbar-actions">
        <a-button :icon="h(ReloadOutlined)" :loading="syncing" @click="syncModels">同步模型</a-button>
        <a-button type="primary" :icon="h(SaveOutlined)" :loading="saving" @click="saveModels">保存更改</a-button>
      </div>
    </div>
    <a-spin :spinning="loading">
      <a-empty v-if="!loading && models.length === 0" description="暂无模型，请先同步 Sub2API 模型" />
      <div v-else class="model-list">
        <a-card v-for="model in models" :key="model.id" size="small" class="model-row">
          <div class="model-heading">
            <div class="model-identity">
              <a-input v-model:value="model.name" aria-label="模型显示名称" />
              <code>{{ model.id }}</code>
            </div>
            <a-switch v-model:checked="model.enabled" checked-children="启用" un-checked-children="停用" />
          </div>
          <a-form layout="vertical">
            <a-form-item label="模型用途">
              <a-checkbox-group v-model:value="model.modalities" :options="modalityOptions" />
            </a-form-item>
            <a-row :gutter="16">
              <a-col v-if="model.modalities.includes('chat')" :xs="24" :md="12">
                <a-form-item label="对话输入价格（钻石 / 1K tokens）">
                  <a-input-number v-model:value="model.chat_input_credits_per_1k" :min="0" :max="100000000" class="full-width" />
                </a-form-item>
                <a-form-item label="对话输出价格（钻石 / 1K tokens）">
                  <a-input-number v-model:value="model.chat_output_credits_per_1k" :min="0" :max="100000000" class="full-width" />
                </a-form-item>
              </a-col>
              <a-col v-if="model.modalities.includes('image')" :xs="24" :md="12">
                <a-form-item label="图片单张价格（钻石）">
                  <a-row :gutter="8">
                    <a-col v-for="size in ['1K', '2K', '4K']" :key="size" :span="8">
                      <div class="image-price-field">
                        <span>{{ size }}</span>
                        <a-input-number v-model:value="model.imagePrices[size]" :min="0" :max="100000000" placeholder="钻石" class="full-width" />
                      </div>
                    </a-col>
                  </a-row>
                  <a-input v-model:value="model.extraImagePrices" style="margin-top: 8px" placeholder="其他尺寸（可选），例如 0.5K=3" />
                </a-form-item>
              </a-col>
              <a-col v-if="model.modalities.includes('video')" :xs="24" :md="12">
                <a-form-item label="视频价格（钻石 / 秒）">
                  <a-input-number v-model:value="model.video_credits_per_second" :min="1" :max="10000000" class="full-width" />
                </a-form-item>
              </a-col>
            </a-row>
          </a-form>
        </a-card>
      </div>
    </a-spin>
  </div>
</template>

<style scoped>
.models-note { margin-bottom: 16px; }
.models-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 12px; color: rgba(0, 0, 0, 0.65); }
.toolbar-actions { display: flex; gap: 8px; }
.model-list { display: grid; gap: 10px; }
.model-row { border: 1px solid #edf1f7; }
.model-heading { display: flex; align-items: flex-start; justify-content: space-between; gap: 16px; margin-bottom: 12px; }
.model-identity { display: grid; gap: 6px; min-width: 0; flex: 1; }
.model-identity code { overflow-wrap: anywhere; color: rgba(0, 0, 0, 0.55); }
.full-width { width: 100%; }
.image-price-field { display: grid; gap: 4px; }
@media (max-width: 640px) { .models-toolbar { align-items: flex-start; flex-direction: column; } }
</style>
