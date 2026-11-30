import { reactive } from 'vue'
import axios from 'axios'

export const siteSettings = reactive({
  title: '',
  description: '',
  keywords: '',
  author: '',
  og_image: '',
  footer_html: '',
  footer_links: [],
  linuxdo_oauth_enabled: false,
  wechat_oauth_enabled: false
})

function setMeta(selector, attribute, value) {
  if (!value) return
  const element = document.querySelector(selector)
  if (element) element.setAttribute(attribute, value)
}

export async function fetchSiteSettings() {
  try {
    const { data } = await axios.get('/api/site-settings')
    Object.assign(siteSettings, data)
    if (data.title) document.title = data.title
    setMeta('meta[name="title"]', 'content', data.title)
    setMeta('meta[name="description"]', 'content', data.description)
    setMeta('meta[name="keywords"]', 'content', data.keywords)
    setMeta('meta[name="author"]', 'content', data.author)
    setMeta('meta[property="og:title"]', 'content', data.title)
    setMeta('meta[property="og:description"]', 'content', data.description)
    setMeta('meta[property="og:image"]', 'content', data.og_image)
    setMeta('meta[name="twitter:title"]', 'content', data.title)
    setMeta('meta[name="twitter:description"]', 'content', data.description)
    setMeta('meta[name="twitter:image"]', 'content', data.og_image)
  } catch (error) {
    console.warn('Failed to load site settings', error)
  }
}
