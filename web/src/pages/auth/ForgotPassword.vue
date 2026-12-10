<template>
  <Form @submit="handleForgotPassword">
    <fieldset class="uk-fieldset">
      <legend class="uk-legend">{{ t('auth.forgotPasswordTitle') }}</legend>
      <div class="uk-margin">
        <label class="uk-form-label" for="email">{{ t('fields.emailAddress') }}</label>
        <Field v-model="forgotPasswordForm.email" name="email" class="uk-input" type="text" rules="required|email"
               :label="t('fields.email')"/>
        <ErrorMessage class="field-error-message" name="email"/>
      </div>
      <div class="uk-margin">
        <button type="submit" class="uk-button uk-button-primary" :disabled="isLoading || !captchaReady">
          {{ isLoading ? t('common.submitting') : (captchaReady ? t('auth.recoverPasswordSubmit') : t('common.loading')) }}
        </button>
      </div>
    </fieldset>
  </Form>

  <Captcha ref="captchaRef"/>
</template>

<script setup lang="ts">
import {computed, ref} from 'vue'
import {useI18n} from 'vue-i18n'
import {Form, Field, ErrorMessage} from "vee-validate";
import {api} from "@/api/client.ts";
import type {ForgotPassword} from "@/api/api.ts";
import {useRouter} from "vue-router";
import {ToastError, ToastSuccess} from "@/utils/notify.ts";
import Captcha from "@/components/Captcha.vue";

const {t} = useI18n()
const router = useRouter()

const captchaRef = ref<InstanceType<typeof Captcha> | null>(null)
const captchaReady = computed(() => captchaRef.value?.ready ?? false)

const isLoading = ref<boolean>(false);
const forgotPasswordForm = ref<ForgotPassword>({
  email: '',
  captcha: '',
})

const handleForgotPassword = async () => {
  if (isLoading.value || !captchaReady.value) return
  if (!captchaRef.value) {
    ToastError(t('captcha.loadFailedRefresh'))
    return
  }

  isLoading.value = true
  try {
    try {
      forgotPasswordForm.value.captcha = await captchaRef.value.acquire('forgot_password')
    } catch {
      ToastError(t('captcha.incomplete'))
      return
    }
    if (!forgotPasswordForm.value.captcha.trim()) {
      ToastError(t('captcha.acquireFailed'))
      return
    }
    const {data} = await api.auth.forgotPassword(forgotPasswordForm.value)
    ToastSuccess(data)
    await router.push({name: 'home'})
  } catch {
    // API errors are displayed by the interceptor.
  } finally {
    isLoading.value = false
  }
}
</script>

<style scoped>

</style>
