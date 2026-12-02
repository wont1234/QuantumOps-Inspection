import { defineStore } from 'pinia'
import { getPublicConfig, getBasicConfig } from '@/api/system'
import { BRAND, BRAND_FAVICON, resolveBrandDescription, resolveBrandName } from '@/config/brand'

interface SystemState {
  systemName: string
  systemLogo: string
  systemDescription: string
  pageTitle: string
  loaded: boolean
}

export const useSystemStore = defineStore('system', {
  state: (): SystemState => ({
    systemName: BRAND.name,
    systemLogo: '',
    systemDescription: BRAND.cnName,
    pageTitle: '',
    loaded: false
  }),

  getters: {
    displayName: (state) => resolveBrandName(state.systemName),
    displayDescription: (state) => resolveBrandDescription(state.systemDescription)
  },

  actions: {
    // 加载公开配置（无需认证）
    async loadPublicConfig() {
      try {
        const res = await getPublicConfig()
        if (res) {
          this.systemName = resolveBrandName(res.systemName)
          this.systemLogo = res.systemLogo || ''
          this.systemDescription = resolveBrandDescription(res.systemDescription)
          this.loaded = true
          this.updatePageMeta()
        }
      } catch (error) {
        console.error('加载系统配置失败', error)
      }
    },

    // 加载完整配置（需要认证）
    async loadFullConfig() {
      try {
        const res = await getBasicConfig()
        if (res) {
          this.systemName = resolveBrandName(res.systemName)
          this.systemLogo = res.systemLogo || ''
          this.systemDescription = resolveBrandDescription(res.systemDescription)
          this.loaded = true
          this.updatePageMeta()
        }
      } catch (error) {
        console.error('加载系统配置失败', error)
      }
    },

    // 更新配置（保存后调用）
    updateConfig(config: { systemName?: string; systemLogo?: string; systemDescription?: string }) {
      if (config.systemName !== undefined) {
        this.systemName = resolveBrandName(config.systemName)
      }
      if (config.systemLogo !== undefined) {
        this.systemLogo = config.systemLogo
      }
      if (config.systemDescription !== undefined) {
        this.systemDescription = resolveBrandDescription(config.systemDescription)
      }
      this.updatePageMeta()
    },

    setPageTitle(title?: string) {
      this.pageTitle = (title || '').trim()
      this.updatePageMeta()
    },

    // 更新页面标题和favicon
    updatePageMeta() {
      const name = this.displayName
      const desc = this.displayDescription
      document.title = this.pageTitle
        ? `${this.pageTitle} · ${name}`
        : (desc ? `${name} · ${desc}` : name)

      const href = this.systemLogo || BRAND_FAVICON
      const link = document.querySelector("link[rel*='icon']") as HTMLLinkElement | null
      if (link) {
        if (link.getAttribute('href') !== href) {
          link.href = href
        }
        if (!this.systemLogo) {
          link.type = 'image/svg+xml'
        } else {
          link.removeAttribute('type')
        }
      } else {
        const newLink = document.createElement('link')
        newLink.rel = 'icon'
        if (!this.systemLogo) {
          newLink.type = 'image/svg+xml'
        }
        newLink.href = href
        document.head.appendChild(newLink)
      }
    }
  }
})
