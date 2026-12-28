import type { RouteRecordRaw } from 'vue-router'

export interface PluginMenuConfig {
  name: string
  path: string
  icon: string
  sort: number
  hidden: boolean
  parentPath: string
  permission?: string
}

export type PluginRouteConfig = RouteRecordRaw & { name: string }

export interface Plugin {
  name: string
  description: string
  version: string
  author: string
  install: () => void | Promise<void>
  uninstall: () => void | Promise<void>
  getMenus?: () => PluginMenuConfig[]
  getRoutes?: () => PluginRouteConfig[]
}

export interface PluginInfo {
  name: string
  description: string
  version: string
  author: string
  enabled?: boolean
}
