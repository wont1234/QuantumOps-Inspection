<template>
  <div class="min-h-[calc(100vh-120px)] flex items-center justify-center p-6">
    <div class="w-full max-w-[460px] rounded-2xl border border-slate-200/90 bg-white p-8 shadow-[0_10px_30px_rgba(15,23,42,0.06)] text-center">
      <div class="mx-auto w-14 h-14 rounded-2xl bg-amber-50 border border-amber-200/80 text-amber-600 flex items-center justify-center mb-5">
        <ShieldAlert class="w-7 h-7" />
      </div>

      <h1 class="text-xl font-bold text-slate-900 m-0">暂无访问权限</h1>
      <p class="mt-2 text-sm text-slate-500 leading-relaxed mb-6">
        您的账号尚未被分配任何菜单权限，请联系系统管理员为您分配相应的角色和权限。
      </p>

      <div class="flex items-center gap-3.5 rounded-xl border border-slate-200/80 bg-slate-50/80 p-3.5 text-left mb-5">
        <el-avatar :size="44" :src="avatarUrl" class="shrink-0 bg-blue-600 text-white font-semibold">
          <el-icon><UserFilled /></el-icon>
        </el-avatar>
        <div class="min-w-0 flex-1">
          <div class="text-sm font-semibold text-slate-900 truncate">
            {{ userStore.userInfo?.realName || userStore.userInfo?.username || '未知用户' }}
          </div>
          <div class="text-xs text-slate-500 truncate mt-0.5">
            {{ userRoleName }}
          </div>
        </div>
      </div>

      <div class="rounded-xl border border-slate-100 bg-slate-50/50 px-4 py-3 text-left space-y-2 mb-6">
        <div class="flex items-center gap-2 text-xs text-slate-600">
          <Info class="w-3.5 h-3.5 text-blue-600 shrink-0" />
          <span>如需获取权限，请联系平台管理员分配角色</span>
        </div>
        <div class="flex items-center gap-2 text-xs text-slate-600">
          <RefreshCw class="w-3.5 h-3.5 text-slate-400 shrink-0" />
          <span>权限更新后可点击下方按钮刷新菜单状态</span>
        </div>
      </div>

      <div class="grid grid-cols-2 gap-3">
        <el-button size="large" class="w-full" @click="handleRefresh">
          刷新页面
        </el-button>
        <el-button type="primary" size="large" class="w-full" @click="handleLogout">
          退出登录
        </el-button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { useUserStore } from '@/stores/user'
import { UserFilled } from '@element-plus/icons-vue'
import { Info, RefreshCw, ShieldAlert } from 'lucide-vue-next'

const router = useRouter()
const userStore = useUserStore()

const avatarUrl = computed(() => {
  const avatar = userStore.userInfo?.avatar || ''
  if (!avatar) return ''
  if (avatar.startsWith('data:')) return avatar
  return avatar.startsWith('http') ? avatar : `/api${avatar}`
})

const userRoleName = computed(() => {
  const roles = userStore.userInfo?.roles || []
  if (roles.length === 0) return '暂无角色'
  return roles.map((r: any) => r.name).join(', ')
})

const handleLogout = async () => {
  await userStore.logout()
  if (!userStore.isLogin) await router.replace('/login')
}

const handleRefresh = () => {
  window.location.reload()
}
</script>
