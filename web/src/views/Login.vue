<template>
  <div class="min-h-screen w-full flex flex-col lg:flex-row bg-white text-zinc-900">
    <!-- Left Engineering Specification Panel (NO 3D, NO glassmorphism, NO colorful gradients) -->
    <section class="relative hidden lg:flex lg:w-[54%] flex-col justify-between p-10 xl:p-14 bg-[#F4F4F5] border-r border-zinc-200 overflow-hidden">
      <!-- Subtle 24px engineering grid -->
      <div
        class="pointer-events-none absolute inset-0 opacity-60"
        style="
          background-image:
            linear-gradient(to right, rgba(161, 161, 170, 0.16) 1px, transparent 1px),
            linear-gradient(to bottom, rgba(161, 161, 170, 0.16) 1px, transparent 1px);
          background-size: 24px 24px;
        "
      />

      <!-- Top Brand Header -->
      <div class="relative z-10 flex items-center justify-between gap-4">
        <BrandLogo size="lg" show-subtitle />
        <span class="font-mono text-[11px] font-medium text-zinc-600 bg-white border border-zinc-200 px-2.5 py-1 rounded-[6px]">
          Ops Workbench v2.2
        </span>
      </div>

      <!-- Center Headline + Authentic IDE Workbench Wireframe Preview -->
      <div class="relative z-10 max-w-xl my-auto py-6 space-y-6">
        <div>
          <h1 class="text-[28px] xl:text-[32px] font-semibold tracking-tight text-zinc-900 leading-[1.25] m-0">
            像使用桌面 IDE 一样<br />洞察与编排云原生基础设施
          </h1>
          <p class="mt-3 text-[13.5px] text-zinc-600 leading-relaxed mb-0">
            将 Kubernetes 多集群资源树、Pod 并排诊断、实时事件流与主机堡垒审计整合进低噪高密度的浅色工程工作台。
          </p>
        </div>

        <!-- Static Engineering IDE Schematic Card -->
        <div class="rounded-[6px] border border-zinc-200 bg-white shadow-[var(--shadow-sm)] overflow-hidden">
          <!-- Window Top Strip -->
          <div class="h-8 px-3 border-b border-zinc-200 bg-[#FAFAFA] flex items-center justify-between text-[11px] text-zinc-500">
            <div class="flex items-center gap-1.5">
              <span class="w-2 h-2 rounded-full bg-zinc-300" />
              <span class="w-2 h-2 rounded-full bg-zinc-300" />
              <span class="w-2 h-2 rounded-full bg-zinc-300" />
              <span class="ml-2 font-mono text-zinc-700 font-medium">stratos-workbench · prod-cn-east-1</span>
            </div>
            <span class="font-mono text-[10.5px] px-1.5 py-0.5 rounded-[4px] border border-zinc-200 bg-white text-zinc-600">
              ⌘K
            </span>
          </div>

          <!-- Mini 5-Pane Layout Preview -->
          <div class="grid grid-cols-12 h-[220px] text-[11px]">
            <!-- Activity Bar -->
            <div class="col-span-1 bg-[#F4F4F5] border-r border-zinc-200 flex flex-col items-center py-2.5 gap-2.5">
              <div class="w-5 h-5 rounded-[4px] bg-zinc-900 text-white flex items-center justify-center">
                <LayoutGrid class="w-3 h-3" />
              </div>
              <FolderTree class="w-3.5 h-3.5 text-zinc-500" />
              <ScrollText class="w-3.5 h-3.5 text-zinc-500" />
              <Terminal class="w-3.5 h-3.5 text-zinc-500" />
              <Activity class="w-3.5 h-3.5 text-zinc-500" />
            </div>

            <!-- Resource Tree -->
            <div class="col-span-3 bg-[#FAFAFA] border-r border-zinc-200 p-2.5 space-y-1.5 font-mono">
              <div class="text-[10px] font-semibold uppercase tracking-wider text-zinc-400">Resources</div>
              <div class="px-1.5 py-1 rounded-[4px] bg-zinc-200/80 text-zinc-900 font-semibold border-l-2 border-zinc-900 truncate">
                prod-cn-east
              </div>
              <div class="pl-2 space-y-1 text-zinc-600">
                <div class="flex items-center gap-1.5 truncate">
                  <span class="w-1.5 h-1.5 rounded-full bg-emerald-500 shrink-0" />
                  <span class="truncate">api-gateway-7f8d</span>
                </div>
                <div class="flex items-center gap-1.5 truncate">
                  <span class="w-1.5 h-1.5 rounded-full bg-amber-500 shrink-0" />
                  <span class="truncate">ingress-nginx-2k</span>
                </div>
                <div class="flex items-center gap-1.5 truncate">
                  <span class="w-1.5 h-1.5 rounded-full bg-rose-500 shrink-0" />
                  <span class="truncate">worker-billing-9a</span>
                </div>
              </div>
            </div>

            <!-- Center Workspace + Bottom Panel -->
            <div class="col-span-5 bg-white border-r border-zinc-200 flex flex-col">
              <div class="h-7 border-b border-zinc-200 bg-[#FAFAFA] flex items-center px-2 gap-2 text-[10.5px]">
                <span class="px-2 py-0.5 bg-white border-b-2 border-zinc-900 font-semibold text-zinc-900">
                  Pod 概览
                </span>
                <span class="text-zinc-500">Logs</span>
                <span class="text-zinc-500">YAML</span>
              </div>
              <div class="flex-1 p-2.5 font-mono text-[10.5px] text-zinc-600 space-y-1">
                <div class="text-zinc-900 font-semibold">api-gateway-7f8d9b-x4m2</div>
                <div class="tabular-nums text-zinc-500">IP: 10.244.3.18 · Node: k8s-node-04</div>
                <div class="pt-1 flex items-center gap-1.5">
                  <span class="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-[4px] bg-emerald-50 text-emerald-700 border border-emerald-200">
                    <span class="w-1.5 h-1.5 rounded-full bg-emerald-500" />Running
                  </span>
                  <span class="tabular-nums text-zinc-500">CPU 142m / 500m</span>
                </div>
              </div>
              <div class="h-14 border-t border-zinc-200 bg-[#FAFAFA] px-2.5 py-1.5 font-mono text-[10px] text-zinc-500 space-y-0.5">
                <div class="text-zinc-800 font-semibold">Events (2) · Problems (1)</div>
                <div class="truncate">14:22:08 Normal · Pulled container image</div>
              </div>
            </div>

            <!-- Right Inspector -->
            <div class="col-span-3 bg-[#FAFAFA] p-2.5 space-y-1.5 font-mono">
              <div class="text-[10px] font-semibold uppercase tracking-wider text-zinc-400">Inspector</div>
              <div class="text-zinc-900 font-semibold truncate">Pod 属性</div>
              <div class="flex justify-between text-[10px] text-zinc-500">
                <span>QoS</span>
                <span class="text-zinc-800">Burstable</span>
              </div>
              <div class="flex justify-between text-[10px] text-zinc-500 tabular-nums">
                <span>Restarts</span>
                <span class="text-zinc-800">0</span>
              </div>
              <div class="pt-1 flex gap-1">
                <span class="px-1.5 py-0.5 rounded-[4px] border border-zinc-200 bg-white text-[10px] text-zinc-700">Logs</span>
                <span class="px-1.5 py-0.5 rounded-[4px] border border-zinc-200 bg-white text-[10px] text-zinc-700">Exec</span>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- Bottom Monospace Meta -->
      <div class="relative z-10 flex items-center justify-between text-xs text-zinc-500 pt-4 border-t border-zinc-200 font-mono">
        <span>LDAP · OAuth2 SSO · MFA 两步验证</span>
        <span class="text-zinc-400">Linux ARM64 / x86_64 Offline</span>
      </div>
    </section>

    <!-- Right Solid White Auth Surface -->
    <section class="flex-1 flex flex-col justify-center items-center px-6 py-10 sm:px-10 bg-white">
      <div class="w-full max-w-[380px]">
        <!-- Mobile Brand Header -->
        <div class="lg:hidden mb-8 flex items-center justify-between">
          <BrandLogo size="md" show-subtitle />
        </div>

        <div class="mb-6">
          <h2 class="text-xl font-semibold tracking-tight text-zinc-900 m-0">
            登录工作台
          </h2>
          <p class="text-xs text-zinc-500 mt-1.5 mb-0">
            输入您的 {{ systemStore.displayName }} 工程账号凭证以继续
          </p>
        </div>

        <el-form
          ref="formRef"
          :model="loginForm"
          :rules="rules"
          label-position="top"
          class="stratos-login-form"
          size="large"
          @submit.prevent="handleLogin"
        >
          <el-form-item label="用户名" prop="username">
            <el-input
              v-model="loginForm.username"
              placeholder="请输入用户名或邮箱"
              :prefix-icon="User"
              autocomplete="username"
            />
          </el-form-item>

          <el-form-item label="密码" prop="password">
            <el-input
              v-model="loginForm.password"
              type="password"
              placeholder="请输入登录密码"
              show-password
              :prefix-icon="Lock"
              autocomplete="current-password"
              @keyup.enter="handleLogin"
            />
          </el-form-item>

          <el-form-item v-if="captchaEnabled" label="图形验证码" prop="captchaCode">
            <div class="flex items-stretch gap-2 w-full">
              <el-input
                v-model="loginForm.captchaCode"
                placeholder="请输入验证码"
                :prefix-icon="Key"
                class="flex-1"
                @keyup.enter="handleLogin"
              />
              <button
                type="button"
                class="w-[120px] h-[40px] shrink-0 rounded-[6px] border border-zinc-200 bg-zinc-50 hover:border-zinc-300 overflow-hidden flex items-center justify-center cursor-pointer transition-colors p-0"
                title="点击刷新验证码"
                @click="refreshCaptcha"
              >
                <img v-if="captchaImage" :src="captchaImage" alt="验证码" class="w-full h-full object-cover" />
                <span v-else class="text-xs text-zinc-400">加载中...</span>
              </button>
            </div>
          </el-form-item>

          <div
            v-if="ldapEnabled"
            class="mb-4 flex items-center gap-2 rounded-[6px] border border-zinc-200 bg-zinc-50 px-3 py-2 text-xs text-zinc-700"
          >
            <el-icon class="shrink-0"><Connection /></el-icon>
            <span>已启用 LDAP 认证，支持使用企业域账号登录</span>
          </div>

          <div class="flex items-center justify-between mb-5">
            <el-checkbox v-model="loginForm.remember">记住登录名</el-checkbox>
            <span class="font-mono text-[11px] text-zinc-400">TLS / RBAC</span>
          </div>

          <el-form-item class="mb-0">
            <el-button
              type="primary"
              :loading="loading"
              class="w-full h-10 text-[13.5px] font-semibold rounded-[6px]"
              @click="handleLogin"
            >
              登录控制台
            </el-button>
          </el-form-item>
        </el-form>

        <p class="mt-8 text-center text-xs text-zinc-400 font-mono">
          {{ systemStore.displayName }} · {{ systemStore.displayDescription }}
        </p>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref, onMounted, computed } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { ElMessage, type FormInstance } from 'element-plus'
import { User, Lock, Key, Connection } from '@element-plus/icons-vue'
import { Activity, FolderTree, LayoutGrid, ScrollText, Terminal } from 'lucide-vue-next'
import BrandLogo from '@/components/brand/BrandLogo.vue'
import { useUserStore } from '@/stores/user'
import { useSystemStore } from '@/stores/system'
import request from '@/utils/request'
import { getPublicConfig } from '@/api/system'
import { getUserMenu } from '@/api/menu'
import { getMenuCacheUsername, writeUserMenuCache } from '@/utils/menu-cache'

const router = useRouter()
const route = useRoute()
const userStore = useUserStore()
const systemStore = useSystemStore()
const formRef = ref<FormInstance>()
const loading = ref(false)
const captchaImage = ref('')
const captchaId = ref('')
const captchaEnabled = ref(true)
const ldapEnabled = ref(false)

const loginForm = reactive({
  username: '',
  password: '',
  captchaCode: '',
  captchaId: '',
  remember: false
})

const rules = computed(() => ({
  username: [{ required: true, message: '请输入用户名', trigger: 'blur' }],
  password: [{ required: true, message: '请输入密码', trigger: 'blur' }],
  captchaCode: captchaEnabled.value
    ? [{ required: true, message: '请输入验证码', trigger: 'blur' }]
    : []
}))

const loadPublicConfig = async () => {
  try {
    const res = await getPublicConfig()
    if (res) {
      captchaEnabled.value = res.enableCaptcha !== false
      ldapEnabled.value = res.ldapEnabled === true
      systemStore.updateConfig({
        systemName: res.systemName,
        systemLogo: res.systemLogo,
        systemDescription: res.systemDescription
      })
    }
  } catch (error) {
    console.error('加载公开配置失败', error)
    captchaEnabled.value = true
  }
}

const refreshCaptcha = async () => {
  if (!captchaEnabled.value) return

  try {
    captchaImage.value = ''
    const res: any = await request.get('/api/v1/captcha')
    captchaImage.value = res.image
    captchaId.value = res.captchaId
    loginForm.captchaId = res.captchaId
  } catch (error) {
    ElMessage.error('获取验证码失败')
  }
}

const warmUserMenuCache = async () => {
  try {
    const menus = await getUserMenu()
    if (Array.isArray(menus) && menus.length > 0) {
      writeUserMenuCache(getMenuCacheUsername(userStore.userInfo), menus)
    }
  } catch {
    // 菜单预热失败不影响登录
  }
}

const handleLogin = async () => {
  if (!formRef.value) return

  await formRef.value.validate(async (valid) => {
    if (valid) {
      loading.value = true
      try {
        const res = await userStore.login({
          username: loginForm.username,
          password: loginForm.password,
          captchaId: loginForm.captchaId,
          captchaCode: loginForm.captchaCode
        })

        if (res.requireMfa) {
          sessionStorage.setItem('mfaToken', res.mfaToken)
          await router.push({
            path: '/mfa/verify',
            query: {
              redirect: route.query.redirect as string
            }
          })
          return
        }

        if (res.requireSetup) {
          localStorage.setItem('mfa_setup_required', 'true')
          ElMessage.warning('系统已开启强制MFA，请先设置两步验证')
          await router.push('/mfa-settings')
          return
        }

        if (loginForm.remember) {
          localStorage.setItem('rememberedUsername', loginForm.username)
        } else {
          localStorage.removeItem('rememberedUsername')
        }

        ElMessage.success('登录成功')
        await warmUserMenuCache()

        const redirectUrl = route.query.redirect as string
        if (redirectUrl) {
          if (redirectUrl.startsWith('http://') || redirectUrl.startsWith('https://')) {
            window.location.href = redirectUrl
          } else {
            await router.push(redirectUrl)
          }
        } else {
          await router.push('/')
        }
      } catch (error: any) {
        let errorMessage = '登录失败'
        if (error) {
          if (error.message && typeof error.message === 'string' && error.message !== '400') {
            errorMessage = error.message
          } else if (error.response && error.response.data && error.response.data.message) {
            errorMessage = error.response.data.message
          } else if (error.response && error.response.data && error.response.data.data) {
            errorMessage = error.response.data.data
          }
        }

        ElMessage.error(errorMessage)
        refreshCaptcha()
        loginForm.captchaCode = ''
      } finally {
        loading.value = false
      }
    }
  })
}

onMounted(async () => {
  const rememberedUsername = localStorage.getItem('rememberedUsername')
  if (rememberedUsername) {
    loginForm.username = rememberedUsername
    loginForm.remember = true
  }
  await loadPublicConfig()
  if (captchaEnabled.value) {
    refreshCaptcha()
  }
})
</script>

<style scoped>
.stratos-login-form :deep(.el-form-item__label) {
  color: #27272A;
  font-size: 12.5px;
  font-weight: 600;
  margin-bottom: 5px;
  line-height: 1.4;
}

.stratos-login-form :deep(.el-form-item) {
  margin-bottom: 16px;
}

.stratos-login-form :deep(.el-input__wrapper) {
  height: 40px;
  padding: 0 12px;
}
</style>
