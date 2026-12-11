<template>
  <Form @submit="handleSignUp">
    <fieldset class="uk-fieldset">
      <legend class="uk-legend">{{ t('auth.signUpTitle') }}</legend>

      <div class="uk-margin">
        <label class="uk-form-label" for="email">{{ t('fields.emailAddress') }}</label>
        <Field v-model="signUpForm.email" name="email" class="uk-input" type="text" rules="required|email"
               :label="t('fields.email')"/>
        <ErrorMessage class="field-error-message" name="email"/>
      </div>
      <div class="uk-margin">
        <label class="uk-form-label" for="domain">{{ t('auth.domainPrefix') }}<code>{{ externalURL }}/@{{ signUpForm.domain }}</code>{{ t('auth.domainSuffix') }}</label>
        <Field v-model="signUpForm.domain" name="domain" class="uk-input" type="text"
               rules="required|alpha_dash|min:3|max:20" :label="t('fields.domain')"/>
        <ErrorMessage class="field-error-message" name="domain"/>
      </div>
      <div class="uk-margin">
        <label class="uk-form-label" for="name">{{ t('fields.name') }}</label>
        <Field v-model="signUpForm.name" name="name" class="uk-input" type="text" rules="required|max:20" :label="t('fields.name')"/>
        <ErrorMessage class="field-error-message" name="name"/>
      </div>
      <div class="uk-margin">
        <label class="uk-form-label" for="password">{{ t('fields.password') }}</label>
        <Field v-model="signUpForm.password" type="password" name="password" class="uk-input"
               rules="required|min:8|max:30" :label="t('fields.password')"/>
        <ErrorMessage class="field-error-message" name="password"/>
      </div>
      <div class="uk-margin">
        <label class="uk-form-label" for="repeatPassword">{{ t('fields.repeatPassword') }}</label>
        <Field v-model="signUpForm.repeatPassword" type="password" name="repeatPassword" class="uk-input"
               rules="required|confirmed:@password" :label="t('fields.repeatPassword')"/>
        <ErrorMessage class="field-error-message" name="repeatPassword"/>
      </div>

      <div class="uk-margin">
        <button type="submit" class="uk-button uk-button-primary" :disabled="isLoading || !captchaReady">
          {{ isLoading ? t('auth.signingUp') : (captchaReady ? t('auth.signUpButton') : t('common.loading')) }}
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
import type {SignUp} from "@/api/api.ts";
import {ToastError, ToastSuccess} from "@/utils/notify.ts";
import {useRouter} from "vue-router";
import {externalURL} from "@/utils/config.ts";
import Captcha from "@/components/Captcha.vue";

const {t} = useI18n()
const router = useRouter()

const captchaRef = ref<InstanceType<typeof Captcha> | null>(null)
const captchaReady = computed(() => captchaRef.value?.ready ?? false)

const isLoading = ref<boolean>(false)
const signUpForm = ref<SignUp>({
  email: '',
  domain: '',
  name: '',
  password: '',
  repeatPassword: '',
  captcha: '',
})

const handleSignUp = async () => {
  if (isLoading.value || !captchaReady.value) return
  if (!captchaRef.value) {
    ToastError(t('captcha.loadFailedRefresh'))
    return
  }

  isLoading.value = true
  try {
    try {
      signUpForm.value.captcha = await captchaRef.value.acquire('sign_up')
    } catch {
      ToastError(t('captcha.incomplete'))
      return
    }
    if (!signUpForm.value.captcha.trim()) {
      ToastError(t('captcha.acquireFailed'))
      return
    }
    const {data} = await api.auth.signUp(signUpForm.value)
    ToastSuccess(data)
    await router.push({name: 'sign-in'})
  } catch {
    // API errors are displayed by the interceptor.
  } finally {
    isLoading.value = false
  }
}
</script>

<style scoped>

</style>
