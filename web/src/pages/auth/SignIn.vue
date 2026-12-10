<template>
  <Form @submit="handleSignIn">
    <fieldset class="uk-fieldset">
      <legend class="uk-legend">{{ t('auth.signInTitle') }}</legend>

      <div class="uk-margin">
        <label class="uk-form-label" for="name">{{ t('fields.email') }}</label>
        <Field v-model="signInForm.email" name="email" class="uk-input" type="text" rules="required|email"
               :label="t('fields.email')"/>
        <ErrorMessage class="field-error-message" name="email"/>
      </div>
      <div class="uk-margin">
        <label class="uk-form-label" for="password">{{ t('fields.password') }}</label>
        <Field v-model="signInForm.password" type="password" name="password" class="uk-input" rules="required"
               :label="t('fields.password')"/>
        <ErrorMessage class="field-error-message" name="password"/>
      </div>

      <div class="uk-margin">
        <button type="submit" class="uk-button uk-button-primary" :disabled="isLoading || !captchaReady">
          {{ isLoading ? t('auth.signingIn') : (captchaReady ? t('auth.signInButton') : t('common.loading')) }}
        </button>
        <button type="button" class="uk-button uk-button-default" @click="handleForgotPassword">
          {{ t('auth.forgotPasswordButton') }}
        </button>
      </div>
    </fieldset>
  </Form>

  <Captcha ref="captchaRef"/>
</template>

<script setup lang="ts">
import {computed, ref} from 'vue'
import {useI18n} from 'vue-i18n'
import {Form, Field, ErrorMessage} from 'vee-validate';
import {api} from "@/api/client.ts";
import type {SignIn} from "@/api/api.ts";
import {useRoute, useRouter} from "vue-router";
import {applySavedLocale} from "@/utils/locale.ts";
import {ToastError, ToastSuccess} from "@/utils/notify.ts";
import {useAuthStore} from "@/store";
import Captcha from "@/components/Captcha.vue";

const {t} = useI18n()
const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()

const captchaRef = ref<InstanceType<typeof Captcha> | null>(null)
const captchaReady = computed(() => captchaRef.value?.ready ?? false)

const isLoading = ref<boolean>(false)
const signInForm = ref<SignIn>({
  email: '',
  password: '',
  captcha: '',
})

const handleSignIn = async () => {
  if (isLoading.value || !captchaReady.value) return
  if (!captchaRef.value) {
    ToastError(t('captcha.loadFailedRefresh'))
    return
  }

  isLoading.value = true
  try {
    try {
      signInForm.value.captcha = await captchaRef.value.acquire('sign_in')
    } catch {
      ToastError(t('captcha.incomplete'))
      return
    }
    if (!signInForm.value.captcha.trim()) {
      ToastError(t('captcha.acquireFailed'))
      return
    }
    const {data: res} = await api.auth.signIn(signInForm.value)
    try {
      await applySavedLocale(res.profile.language)
    } catch {
      // Continue signing in with the current language if the saved locale bundle fails to download.
    }
    ToastSuccess(t('auth.signInSuccess'))
    authStore.signIn(res.profile, res.sessionID)
    const target = typeof route.query.to === 'string' ? route.query.to : ''
    try {
      await router.push(target || {name: 'profile', params: {domain: res.profile.domain}})
    } catch {
      await router.push({name: 'profile', params: {domain: res.profile.domain}})
    }
  } catch {
    // API errors are displayed by the interceptor.
  } finally {
    isLoading.value = false
  }
}

const handleForgotPassword = () => {
  router.push({name: 'forgot-password'})
}
</script>

<style scoped>

</style>
