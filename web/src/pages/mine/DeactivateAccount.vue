<template>
  <fieldset class="uk-fieldset">
    <legend class="uk-legend">{{ t('settings.deactivate.title') }}</legend>
    <div class="uk-margin">
      {{ t('settings.deactivate.desc') }}<b>{{ t('settings.deactivate.warning') }}</b>
      <br>
      <br>
      <button type="button" class="uk-button uk-button-danger" @click="handleDeactivateAccount">{{ t('settings.deactivate.confirmButton') }}</button>
      <button type="button" class="uk-button uk-button-default" @click="handleBack">{{ t('common.back') }}</button>
    </div>
  </fieldset>
</template>

<script setup lang="ts">
import {useI18n} from "vue-i18n";
import {useRouter} from "vue-router";
import {api} from "@/api/client.ts";
import {ToastSuccess} from "@/utils/notify.ts";
import {useAuthStore} from "@/store";

const {t} = useI18n()
const authStore = useAuthStore()
const router = useRouter()

const handleDeactivateAccount = () => {
  api.mine.deactivateAccount().then(res => {
    ToastSuccess(res.data)
    authStore.signOut()
    router.push({name: 'home'})
  })
}

const handleBack = () => {
  router.go(-1)
}
</script>

<style scoped>

</style>