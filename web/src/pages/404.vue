<template>
  <div class="uk-section uk-flex uk-flex-center uk-flex-middle">
    <div class="uk-container uk-container-small uk-text-center">
      <h1 class="error-code uk-margin-remove">404</h1>

      <h2 class="uk-margin-small">{{ t('notFound.title') }}</h2>

      <div class="uk-margin-large">
        <button @click="handleBack" type="button" href="/"
                class="uk-button uk-button-primary uk-button-large uk-margin-small">
          {{ t('notFound.backHome') }}
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import {useI18n} from "vue-i18n";
import {useRouter} from "vue-router";

const {t} = useI18n()
const router = useRouter()
const handleBack = () => {
  router.push({name: 'home'})
}
</script>

<style scoped>
.error-code {
  font-size: 8rem;
  font-weight: 200;
  line-height: 1;
}

@media (max-width: 640px) {
  .error-code {
    font-size: 5rem;
  }
}
</style>