<template>
  <article class="uk-card uk-card-default uk-card-body uk-text-break legal-document">
    <div v-if="notice" class="uk-alert uk-alert-primary uk-text-small" role="note">
      <p>{{ notice }}</p>
    </div>
    <p v-if="loading" class="uk-text-muted" role="status">{{ t('common.loading') }}</p>
    <div v-else v-html="html"></div>
  </article>
</template>

<script setup lang="ts">
import {computed, ref, watchEffect} from 'vue'
import {useI18n} from 'vue-i18n'
import type {AppLocale} from '@/i18n'
import zhTerms from '@/content/zh-CN/terms.md'
import zhPrivacy from '@/content/zh-CN/privacy.md'
import zhDeactivationTerms from '@/content/zh-CN/deactivate-account-terms.md'

type LegalPage = 'terms' | 'privacy' | 'deactivationTerms'

const zhDocuments: Record<LegalPage, string> = {
  terms: zhTerms,
  privacy: zhPrivacy,
  deactivationTerms: zhDeactivationTerms,
}

const documentLoaders: Record<Exclude<AppLocale, 'zh-CN'>, Record<LegalPage, () => Promise<{default: string}>>> = {
  en: {
    terms: () => import('@/content/en/terms.md'),
    privacy: () => import('@/content/en/privacy.md'),
    deactivationTerms: () => import('@/content/en/deactivate-account-terms.md'),
  },
  ja: {
    terms: () => import('@/content/ja/terms.md'),
    privacy: () => import('@/content/ja/privacy.md'),
    deactivationTerms: () => import('@/content/ja/deactivate-account-terms.md'),
  },
  ko: {
    terms: () => import('@/content/ko/terms.md'),
    privacy: () => import('@/content/ko/privacy.md'),
    deactivationTerms: () => import('@/content/ko/deactivate-account-terms.md'),
  },
}

const props = defineProps<{page: LegalPage}>()
const {locale, t} = useI18n()

const html = ref<string>('')
const loading = ref<boolean>(false)
const fallbackToChinese = ref<boolean>(false)
const notice = computed(() => {
  if (loading.value) return ''
  return fallbackToChinese.value ? t('legal.fallbackNotice') : t('legal.nonChineseNotice')
})
let loadSeq = 0

watchEffect(() => {
  const currentLang = locale.value as AppLocale
  const page = props.page
  const seq = ++loadSeq
  if (currentLang === 'zh-CN' || !(currentLang in documentLoaders)) {
    html.value = zhDocuments[page]
    fallbackToChinese.value = false
    loading.value = false
    return
  }
  loading.value = true
  html.value = ''
  fallbackToChinese.value = false
  const loader = documentLoaders[currentLang][page]
  void loader()
      .then((mod) => {
        if (seq !== loadSeq) return
        html.value = mod.default
        fallbackToChinese.value = false
        loading.value = false
      })
      .catch(() => {
        if (seq !== loadSeq) return
        html.value = zhDocuments[page]
        fallbackToChinese.value = true
        loading.value = false
      })
})
</script>

<style scoped>
.legal-document {
  font-size: 0.9375rem;
  line-height: 1.75;
}

.legal-document :deep(:is(h1, h2, h3, h4, h5, h6)) {
  font-size: 1rem;
  font-weight: 600;
  line-height: 1.4;
  margin-bottom: 0.75rem;
}

.legal-document :deep(h1) {
  font-size: 1.25rem;
}

.legal-document :deep(h1:first-child) {
  font-size: 1.625rem;
}

.legal-document :deep(h2) {
  font-size: 1.125rem;
}

.legal-document :deep(h1 + h2) {
  margin-top: 0.75rem;
}

@media (max-width: 639px) {
  .legal-document {
    padding: 1.25rem;
  }
}
</style>
