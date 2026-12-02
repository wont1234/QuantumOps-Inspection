<template>
  <div class="min-h-screen w-full flex flex-col lg:flex-row bg-white text-slate-900">
    <!-- Left Showcase Panel (Light Architectural SaaS Canvas) -->
    <section class="relative hidden lg:flex lg:w-[54%] flex-col justify-between p-10 xl:p-14 bg-slate-50 border-r border-slate-200/90 overflow-hidden">
      <!-- Subtle architectural dot-grid & soft ambient radial glow -->
      <div
        class="pointer-events-none absolute inset-0 opacity-70"
        style="
          background-image: radial-gradient(#CBD5E1 1px, transparent 1px);
          background-size: 24px 24px;
        "
      />
      <div
        class="pointer-events-none absolute -top-32 -left-24 w-[480px] h-[480px] rounded-full blur-3xl"
        style="background: radial-gradient(circle, rgba(37, 99, 235, 0.12) 0%, transparent 70%);"
      />
      <div
        class="pointer-events-none absolute -bottom-24 right-0 w-[420px] h-[420px] rounded-full blur-3xl"
        style="background: radial-gradient(circle, rgba(79, 70, 229, 0.09) 0%, transparent 70%);"
      />

      <!-- Top Brand Header -->
      <div class="relative z-10 flex items-center justify-between gap-4">
        <BrandLogo size="lg" show-subtitle />
        <UiBadge variant="primary" dot pulse>Enterprise Cloud Ops</UiBadge>
      </div>

      <!-- Center Hero & Feature Cards -->
      <div class="relative z-10 max-w-xl my-auto py-8">
        <div class="inline-flex items-center gap-2 px-3 py-1 rounded-full bg-white border border-slate-200/90 shadow-xs text-xs font-medium text-slate-600 mb-5">
          <ShieldCheck class="w-3.5 h-3.5 text-blue-600" />
          <span>统一可观测 · 多集群编排 · 零信任堡垒审计</span>
        </div>

        <h1 class="text-[34px] xl:text-[38px] font-bold tracking-tight text-slate-900 leading-[1.2] m-0">
          面向现代运维团队的
          <span class="text-blue-600">云原生基础设施</span>
          控制台
        </h1>

        <p class="mt-4 text-[15px] text-slate-600 leading-relaxed mb-8">
          将主机资产、Kubernetes 多集群巡检、实时指标告警与日志检索收敛到同一套轻量直观的工作台，让每一次排障都清晰可控。
        </p>

        <div class="grid gap-3.5">
          <div class="flex items-start gap-3.5 p-4 rounded-xl bg-white/95 border border-slate-200/90 shadow-[0_1px_3px_rgba(15,23,42,0.04)]">
            <div class="w-9 h-9 rounded-lg bg-blue-50 border border-blue-100 text-blue-600 flex items-center justify-center shrink-0">
              <Server class="w-4.5 h-4.5" />
            </div>
            <div class="flex-1 min-w-0">
              <div class="flex items-center justify-between gap-2">
                <span class="text-sm font-semibold text-slate-900">主机资产与 Web 终端审计</span>
                <span class="text-[11px] font-mono text-emerald-700 bg-emerald-50 border border-emerald-200/70 px-2 py-0.5 rounded-full">
                  SSH / Asciinema
                </span>
              </div>
              <p class="text-xs text-slate-500 mt-1 mb-0">
                集中纳管多云主机与凭据权限，完整录屏与操作留痕保障生产合规。
              </p>
            </div>
          </div>

          <div class="flex items-start gap-3.5 p-4 rounded-xl bg-white/95 border border-slate-200/90 shadow-[0_1px_3px_rgba(15,23,42,0.04)]">
            <div class="w-9 h-9 rounded-lg bg-indigo-50 border border-indigo-100 text-indigo-600 flex items-center justify-center shrink-0">
              <Boxes class="w-4.5 h-4.5" />
            </div>
            <div class="flex-1 min-w-0">
              <div class="flex items-center justify-between gap-2">
                <span class="text-sm font-semibold text-slate-900">Kubernetes 多集群深度巡检</span>
                <span class="text-[11px] font-mono text-indigo-700 bg-indigo-50 border border-indigo-200/70 px-2 py-0.5 rounded-full">
                  K8s Inspection
                </span>
              </div>
              <p class="text-xs text-slate-500 mt-1 mb-0">
                一站式洞察节点负载、工作负载诊断与配置合规状态，一键生成巡检报告。
              </p>
            </div>
          </div>

          <div class="flex items-start gap-3.5 p-4 rounded-xl bg-white/95 border border-slate-200/90 shadow-[0_1px_3px_rgba(15,23,42,0.04)]">
            <div class="w-9 h-9 rounded-lg bg-sky-50 border border-sky-100 text-sky-600 flex items-center justify-center shrink-0">
              <Activity class="w-4.5 h-4.5" />
            </div>
            <div class="flex-1 min-w-0">
              <div class="flex items-center justify-between gap-2">
                <span class="text-sm font-semibold text-slate-900">可观测告警与日志中心</span>
                <span class="text-[11px] font-mono text-sky-700 bg-sky-50 border border-sky-200/70 px-2 py-0.5 rounded-full">
                  Alert & Logs
                </span>
              </div>
              <p class="text-xs text-slate-500 mt-1 mb-0">
                联动故障中心、拨测巡检与高吞吐日志检索，缩短故障定位时间。
              </p>
            </div>
          </div>
        </div>
      </div>

      <!-- Bottom Security Footer -->
      <div class="relative z-10 flex items-center justify-between text-xs text-slate-500 pt-4 border-t border-slate-200/70">
        <span>支持 LDAP 域认证 · OAuth2 SSO · MFA 两步验证</span>
        <span class="font-mono text-slate-400">ARM64 / x86_64 Ready</span>
      </div>
    </section>

    <!-- Right Auth Form Panel -->
    <section class="flex-1 flex flex-col justify-center items-center px-6 py-10 sm:px-10 bg-white">
      <div class="w-full max-w-[400px]">
        <!-- Mobile Brand Header -->
        <div class="lg:hidden mb-8 flex items-center justify-between">
          <BrandLogo size="md" show-subtitle />
        </div>

        <div class="mb-7">
          <h2 class="text-2xl font-bold tracking-tight text-slate-900 m-0">
            欢迎回来
          </h2>
          <p class="text-sm text-slate-500 mt-1.5 mb-0">
            登录您的 {{ systemStore.displayName }} 工作台账号以继续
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
            <div class="flex items-stretch gap-2.5 w-full">
              <el-input
                v-model="loginForm.captchaCode"
                placeholder="请输入验证码"
                :prefix-icon="Key"
                class="flex-1"
                @keyup.enter="handleLogin"
              />
              <button
                type="button"
                class="w-[126px] h-[40px] shrink-0 rounded-lg border border-slate-200 bg-slate-50 hover:border-slate-300 overflow-hidden flex items-center justify-center cursor-pointer transition-colors p-0"
                title="点击刷新验证码"
                @click="refreshCaptcha"
              >
                <img v-if="captchaImage" :src="captchaImage" alt="验证码" class="w-full h-full object-cover" />
                <span v-else class="text-xs text-slate-400">加载中...</span>
              </button>
            </div>
          </el-form-item>

          <!-- LDAP Notice -->
          <div
            v-if="ldapEnabled"
            class="mb-4 flex items-center gap-2 rounded-lg border border-blue-100 bg-blue-50/80 px-3 py-2 text-xs text-blue-700"
          >
            <el-icon class="shrink-0"><Connection /></el-icon>
            <span>已启用 LDAP 认证，支持使用企业域账号直接登录</span>
          </div>

          <div class="flex items-center justify-between mb-5">
            <el-checkbox v-model="loginForm.remember">记住登录名</el-checkbox>
            <span class="text-xs text-slate-400">安全加密会话</span>
          </div>

          <el-form-item class="mb-0">
            <el-button
              type="primary"
              :loading="loading"
              class="w-full h-11 text-[14.5px] font-semibold rounded-lg"
              @click="handleLogin"
            >
              登录控制台
            </el-button>
          </el-form-item>
        </el-form>

        <p class="mt-8 text-center text-xs text-slate-400">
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
import { Activity, Boxes, Server, ShieldCheck } from 'lucide-vue-next'
import BrandLogo from '@/components/brand/BrandLogo.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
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
  color: #334155;
  font-size: 13px;
  font-weight: 600;
  margin-bottom: 6px;
  line-height: 1.4;
}

.stratos-login-form :deep(.el-form-item) {
  margin-bottom: 18px;
}

.stratos-login-form :deep(.el-input__wrapper) {
  height: 42px;
  padding: 0 12px;
}
</style>
