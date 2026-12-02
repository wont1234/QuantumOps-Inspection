<template>
  <div class="relative min-h-screen flex items-center justify-center bg-slate-50 px-4 py-10 overflow-hidden">
    <div
      class="pointer-events-none absolute inset-0 opacity-70"
      style="
        background-image: radial-gradient(#CBD5E1 1px, transparent 1px);
        background-size: 24px 24px;
      "
    />
    <div class="relative z-10 w-full max-w-[420px] rounded-2xl border border-slate-200/90 bg-white p-8 shadow-[0_12px_36px_rgba(15,23,42,0.08)]">
      <div class="flex justify-center mb-6">
        <BrandLogo size="md" />
      </div>

      <div class="text-center mb-6">
        <div class="mx-auto w-12 h-12 rounded-2xl bg-blue-50 border border-blue-100 text-blue-600 flex items-center justify-center mb-4">
          <KeyRound class="w-5 h-5" />
        </div>
        <h2 class="text-xl font-bold text-slate-900 m-0">两步安全验证</h2>
        <p class="text-sm text-slate-500 mt-1.5 mb-0">请输入认证器应用中的 6 位动态验证码</p>
      </div>

      <el-form ref="formRef" :model="form" :rules="rules" class="space-y-4" @submit.prevent="handleVerify">
        <el-form-item prop="code">
          <el-input
            v-model="form.code"
            placeholder="请输入 6 位验证码"
            maxlength="6"
            size="large"
            class="code-input"
            @keyup.enter="handleVerify"
          >
            <template #prefix>
              <el-icon><Lock /></el-icon>
            </template>
          </el-input>
        </el-form-item>

        <el-form-item class="mb-2">
          <el-checkbox v-model="form.rememberDevice">
            记住此设备，下次登录免二次验证
          </el-checkbox>
        </el-form-item>

        <el-form-item class="mb-0">
          <el-button
            type="primary"
            :loading="loading"
            class="w-full h-11 text-[14.5px] font-semibold rounded-lg"
            @click="handleVerify"
          >
            验证并进入控制台
          </el-button>
        </el-form-item>
      </el-form>

      <div class="mt-6 pt-5 border-t border-slate-100 text-center">
        <p class="text-xs text-slate-400 m-0 mb-2">没有验证器设备？请联系管理员重置 MFA</p>
        <router-link to="/login" class="text-xs font-semibold text-blue-600 hover:text-blue-700 transition-colors">
          返回登录页
        </router-link>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref, onMounted } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { ElMessage, type FormInstance } from 'element-plus'
import { Lock } from '@element-plus/icons-vue'
import { KeyRound } from 'lucide-vue-next'
import BrandLogo from '@/components/brand/BrandLogo.vue'
import { useUserStore } from '@/stores/user'
import { mfaLogin } from '@/api/mfa'

const router = useRouter()
const route = useRoute()
const userStore = useUserStore()
const formRef = ref<FormInstance>()
const loading = ref(false)
const mfaToken = ref('')

const form = reactive({
  code: '',
  rememberDevice: false
})

const rules = {
  code: [
    { required: true, message: '请输入验证码', trigger: 'blur' },
    { len: 6, message: '验证码必须是6位', trigger: 'blur' }
  ]
}

const handleVerify = async () => {
  if (!formRef.value) return

  try {
    await formRef.value.validate()
  } catch {
    return
  }

  if (!mfaToken.value) {
    ElMessage.error('MFA Token缺失，请重新登录')
    router.replace('/login')
    return
  }

  loading.value = true
  try {
    const res = await mfaLogin({
      mfaToken: mfaToken.value,
      code: form.code,
      rememberDevice: form.rememberDevice
    })

    userStore.setToken(res.token)
    if (res.user) {
      userStore.setUserInfo(res.user)
    }

    sessionStorage.removeItem('mfaToken')

    const { updateMFACache } = await import('@/router')
    updateMFACache(true)

    ElMessage.success('登录成功')

    const redirectUrl = route.query.redirect as string
    if (redirectUrl) {
      if (redirectUrl.startsWith('http://') || redirectUrl.startsWith('https://')) {
        window.location.href = redirectUrl
      } else {
        await router.replace(redirectUrl)
      }
    } else {
      await router.replace('/')
    }
  } catch (error: any) {
    const message = error?.response?.data?.message || error?.message || '验证失败'
    ElMessage.error(message)
    form.code = ''
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  const token = sessionStorage.getItem('mfaToken') || (route.query.mfaToken as string)
  if (!token) {
    ElMessage.warning('请先登录后再进行MFA验证')
    router.replace('/login')
    return
  }
  mfaToken.value = token
})
</script>

<style scoped>
.code-input :deep(.el-input__wrapper) {
  height: 46px;
  padding: 0 14px;
}

.code-input :deep(.el-input__inner) {
  text-align: center;
  font-size: 18px;
  font-weight: 600;
  letter-spacing: 6px;
  font-variant-numeric: tabular-nums;
}
</style>
