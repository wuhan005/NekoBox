<template>
  <footer class="uk-margin-top uk-margin-medium-bottom uk-text-muted uk-text-small">
    <nav :aria-label="t('footer.navigationLabel')">
      <RouterLink :to="{name: 'pixel'}">{{ t('footer.pixel') }}</RouterLink> |
      <a href="https://github.com/wuhan005/NekoBox" target="_blank">GitHub</a> |
      <a href="https://support.qq.com/products/293656" target="_blank">{{ t('footer.feedback') }}</a> |
      <RouterLink :to="{name: 'sponsor'}">{{ t('footer.sponsor') }}</RouterLink>
    </nav>
    <div class="footer-details uk-text-right">
      <p class="uk-margin-remove">Made with ❤️ by E99p1ant. {{ globalConfig?.icp }}</p>
      <nav class="uk-link-text footer-meta-nav" :aria-label="t('footer.legalLabel')">
        <RouterLink :to="{name: 'terms'}">{{ t('footer.terms') }}</RouterLink>
        <span aria-hidden="true">|</span>
        <RouterLink :to="{name: 'privacy'}">{{ t('footer.privacy') }}</RouterLink>
        <span aria-hidden="true">|</span>
        <LanguageSwitch/>
      </nav>
    </div>
  </footer>
</template>

<script setup lang="ts">
import {useI18n} from "vue-i18n";
import LanguageSwitch from "@/components/LanguageSwitch.vue";
import {globalConfig} from "@/utils/config.ts";

const {t} = useI18n()
</script>

<style scoped>
footer {
  display: flex;
  flex-wrap: wrap;
  gap: 0.25rem 1rem;
}

.footer-details {
  margin-inline-start: auto;
}

.footer-meta-nav {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 0.35rem;
}
</style>
