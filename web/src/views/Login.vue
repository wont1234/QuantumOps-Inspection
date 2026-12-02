<template>
  <div class="relative min-h-screen w-full flex flex-col lg:flex-row bg-slate-50 text-slate-900 overflow-hidden">
    <!-- Left Showcase Panel (Light Architectural SaaS Canvas + 3D Particle Space) -->
    <section class="relative hidden lg:flex lg:w-[54%] flex-col p-10 xl:p-14 border-r border-slate-200/90 overflow-hidden">
      <K8sSpatialCanvas mode="login" :particle-count="700" />
      <div
        class="absolute inset-0 z-[1] pointer-events-none"
        style="background: linear-gradient(90deg, rgba(248,250,252,.94) 0%, rgba(248,250,252,.72) 42%, rgba(248,250,252,0) 72%)"
      />

      <!-- Top Brand Header -->
      <div class="relative z-10 flex items-center">
        <BrandLogo size="lg" show-subtitle />
      </div>

      <!-- Center Hero & Compact Chips (positioned slightly upward, leaving bottom-right open for 3D geometry) -->
      <div class="relative z-10 max-w-xl my-auto pb-[12vh]">
        <h1 class="text-[34px] xl:text-[38px] font-bold tracking-tight text-slate-900 leading-[1.2] m-0">
          <span class="block whitespace-nowrap">面向现代运维团队的</span>
          <span class="block whitespace-nowrap"><span class="text-blue-600">云原生基础设施</span>控制台</span>
        </h1>

        <p class="mt-4 text-[15px] text-slate-600 leading-relaxed mb-6 max-w-md">
          主机、Kubernetes、告警与日志，收敛到同一个工作台。
        </p>

        <div class="flex flex-wrap gap-2">
          <span class="inline-flex items-center gap-1.5 bg-white/80 border border-slate-200 rounded-full px-3 py-1 text-xs text-slate-600">
            <Server class="w-3.5 h-3.5 text-blue-600 shrink-0" />
            <span>主机与终端审计</span>
          </span>
          <span class="inline-flex items-center gap-1.5 bg-white/80 border border-slate-200 rounded-full px-3 py-1 text-xs text-slate-600">
            <Boxes class="w-3.5 h-3.5 text-indigo-600 shrink-0" />
            <span>K8s 多集群巡检</span>
          </span>
          <span class="inline-flex items-center gap-1.5 bg-white/80 border border-slate-200 rounded-full px-3 py-1 text-xs text-slate-600">
            <Activity class="w-3.5 h-3.5 text-sky-600 shrink-0" />
            <span>告警与日志</span>
          </span>
        </div>
      </div>
    </section>

    <!-- Right Auth Form Panel (Glassmorphic Card) -->
    <section class="relative flex-1 flex flex-col justify-center items-center px-6 py-10 sm:px-10 bg-white lg:bg-slate-50/40">
      <div class="mat-glass w-full max-w-[420px] rounded-2xl p-7 sm:p-8 shadow-[var(--shadow-lg)]">
        <!-- Mobile Brand Header -->
        <div class="lg:hidden mb-8 flex items-center justify-between">
          <BrandLogo size="md" show-subtitle />
        </div>

        <div class="mb-7">
          <h2 class="text-2xl font-bold tracking-tight text-slate-900 m-0">
            欢迎回来
          </h2>
          <p class="text-sm text-slate-500 mt-1.5 mb-0">
            使用工作台账号登录
          </p>
        </div>

        <el-form
          ref="formRef"
          :model="loginForm"
          :rules="rules"
          label-position="top"
          hide-required-asterisk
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
                <span v-else-if="captchaError" class="text-xs text-rose-500">点击重试</span>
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

          <div class="flex items-center mb-5">
            <el-checkbox v-model="loginForm.remember">记住登录名</el-checkbox>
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

        <p class="lg:hidden mt-8 text-center text-xs text-slate-400">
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
import { Activity, Boxes, Server } from 'lucide-vue-next'
import BrandLogo from '@/components/brand/BrandLogo.vue'
import K8sSpatialCanvas from '@/components/three/K8sSpatialCanvas.vue'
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
const captchaError = ref(false)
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

  captchaError.value = false
  try {
    captchaImage.value = ''
    const res: any = await request.get('/api/v1/captcha')
    captchaImage.value = res.image
    captchaId.value = res.captchaId
    loginForm.captchaId = res.captchaId
  } catch {
    captchaError.value = true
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
