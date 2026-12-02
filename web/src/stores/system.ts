import { defineStore } from 'pinia'
import { getPublicConfig, getBasicConfig } from '@/api/system'
import { BRAND, resolveBrandDescription, resolveBrandName } from '@/config/brand'

interface SystemState {
  systemName: string
  systemLogo: string
  systemDescription: string
  loaded: boolean
}

export const useSystemStore = defineStore('system', {
  state: (): SystemState => ({
    systemName: BRAND.name,
    systemLogo: '',
    systemDescription: BRAND.cnName,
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

    // 更新页面标题和favicon
    updatePageMeta() {
      const name = this.displayName
      const desc = this.displayDescription
      document.title = desc ? `${name} · ${desc}` : name

      if (this.systemLogo) {
        const link = document.querySelector("link[rel*='icon']") as HTMLLinkElement
        if (link) {
          link.href = this.systemLogo
        } else {
          const newLink = document.createElement('link')
          newLink.rel = 'icon'
          newLink.href = this.systemLogo
          document.head.appendChild(newLink)
        }
      }
    }
  }
})
