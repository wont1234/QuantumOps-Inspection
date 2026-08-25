import type { Plugin, PluginMenuConfig, PluginRouteConfig } from '../types'
import { pluginManager } from '../manager'

/**
 * ScriptStore 脚本库插件
 * 提供Python脚本上传、在线编辑、页面执行和历史记录功能
 */
class ScriptStorePlugin implements Plugin {
  name = 'script-store'
  description = '脚本库插件，支持Python脚本上传/编写、在线执行和发布为平台功能'
  version = '1.0.0'
  author = 'J'

  async install() {}
  async uninstall() {}

  getMenus(): PluginMenuConfig[] {
    const parentPath = '/script-store'
    return [
      {
        name: '脚本库',
        path: parentPath,
        icon: 'Cpu',
        sort: 95,
        hidden: false,
        parentPath: '',
      },
      {
        name: '脚本管理',
        path: '/script-store/scripts',
        icon: 'Document',
        sort: 1,
        hidden: false,
        parentPath,
      },
      {
        name: '定时调度',
        path: '/script-store/schedules',
        icon: 'Timer',
        sort: 2,
        hidden: false,
        parentPath,
      },
      {
        name: '执行历史',
        path: '/script-store/history',
        icon: 'Notebook',
        sort: 3,
        hidden: false,
        parentPath,
      },
    ]
  }

  getRoutes(): PluginRouteConfig[] {
    return [
      {
        path: '/script-store',
        name: 'ScriptStore',
        component: () => import('@/views/script-store/Index.vue'),
        meta: { title: '脚本库' },
        children: [
          {
            path: 'scripts',
            name: 'ScriptStoreList',
            component: () => import('@/views/script-store/ScriptList.vue'),
            meta: { title: '脚本管理' },
          },
          {
            path: 'scripts/new',
            name: 'ScriptStoreNew',
            component: () => import('@/views/script-store/ScriptEditor.vue'),
            meta: { title: '新建脚本' },
          },
          {
            path: 'scripts/:id/edit',
            name: 'ScriptStoreEdit',
            component: () => import('@/views/script-store/ScriptEditor.vue'),
            meta: { title: '编辑脚本' },
          },
          {
            path: 'scripts/:id/run',
            name: 'ScriptStoreRun',
            component: () => import('@/views/script-store/ScriptRunner.vue'),
            meta: { title: '执行脚本' },
          },
          {
            path: 'schedules',
            name: 'ScriptStoreSchedules',
            component: () => import('@/views/script-store/ScheduleList.vue'),
            meta: { title: '定时调度' },
          },
          {
            path: 'history',
            name: 'ScriptStoreHistory',
            component: () => import('@/views/script-store/RunHistory.vue'),
            meta: { title: '执行历史' },
          },
        ],
      },
    ]
  }
}

// 注册插件
pluginManager.register(new ScriptStorePlugin())