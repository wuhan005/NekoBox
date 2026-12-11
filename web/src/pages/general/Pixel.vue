<template>
  <div class="uk-container uk-container-large">
    <div class="uk-padding uk-padding-remove-vertical uk-margin-small-left uk-margin-small-right">
      <NekoPixelApp class="pixel-board" :editable="authStore.isSignedIn"/>
    </div>
  </div>

  <div class="uk-alert-warning uk-text-small" uk-alert>
    <p>{{ t('pixel.notice') }}</p>
  </div>
</template>

<script setup lang="ts">
import {onUnmounted, watchEffect} from 'vue'
import {useI18n} from 'vue-i18n'
import {NekoPixelApp, setAuthToken, setBaseURL} from '@e99p1ant/neko-pixel-umd/neko-pixel-app.es.js'
import '@e99p1ant/neko-pixel-umd/style.css'
import {useAuthStore} from '@/store'

const {t} = useI18n()
const authStore = useAuthStore()
const apiOrigin = new URL(import.meta.env.VITE_BASE_URL || '/api', window.location.origin).origin
setBaseURL(`${apiOrigin}/service/pixel`)

watchEffect(() => setAuthToken(authStore.isSignedIn ? authStore.sessionID : ''))
onUnmounted(() => setAuthToken(''))
</script>

<style scoped>
.pixel-board :deep(.painting-canvas) {
  width: 100%;
  height: auto;
  image-rendering: pixelated;
}

.pixel-board :deep(.toolbar),
.pixel-board :deep(.color-picker) {
  flex-wrap: wrap;
}

.pixel-board :deep(.palette-panel) {
  flex: 1 1 20rem;
  width: auto;
  min-width: 0;
}

.pixel-board :deep(.paint .uk-button) {
  white-space: nowrap;
}
</style>
