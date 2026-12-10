<template>
  <div ref="rootRef" class="language-switch">
    <a
        href="#"
        role="button"
        class="language-switch-trigger"
        :title="triggerTitle"
        :aria-label="triggerTitle"
        aria-haspopup="menu"
        :aria-expanded="open"
        @click.prevent="toggle"
    >
      <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor"
           stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <circle cx="12" cy="12" r="9"/>
        <path d="M3 12h18"/>
        <path d="M12 3a14.5 14.5 0 0 1 0 18"/>
        <path d="M12 3a14.5 14.5 0 0 0 0 18"/>
      </svg>
    </a>
    <div v-if="open" class="uk-dropdown uk-open language-switch-menu" role="menu">
      <ul class="uk-nav uk-dropdown-nav">
        <li
            v-for="option in LOCALE_OPTIONS"
            :key="option.value"
            :class="{ 'uk-active': option.value === activeLocale }"
        >
          <a
              href="#"
              role="menuitemradio"
              :aria-checked="option.value === activeLocale"
              @click.prevent="select(option.value)"
          >
            <span>{{ option.label }}</span>
            <span v-if="option.value === activeLocale" class="language-check" aria-hidden="true">✓</span>
          </a>
        </li>
      </ul>
    </div>
  </div>
</template>

<script setup lang="ts">
import {computed, onMounted, onUnmounted, ref} from 'vue'
import {useI18n} from 'vue-i18n'
import {type AppLocale, LOCALE_OPTIONS} from '@/i18n'
import {setLocalePreference} from '@/utils/locale.ts'

const {locale, t} = useI18n()
const open = ref(false)
const rootRef = ref<HTMLElement | null>(null)

const activeLocale = computed(() => locale.value as AppLocale)
const activeLabel = computed(() => LOCALE_OPTIONS.find(o => o.value === activeLocale.value)?.label ?? '')
const triggerTitle = computed(() => `${t('common.switchLanguage')}: ${activeLabel.value}`)

const toggle = () => {
  open.value = !open.value
}

const select = async (next: AppLocale) => {
  open.value = false
  if (next === activeLocale.value) return
  await setLocalePreference(next)
}

const handleDocumentClick = (event: MouseEvent) => {
  if (!open.value) return
  if (rootRef.value && !rootRef.value.contains(event.target as Node)) {
    open.value = false
  }
}

const handleKeydown = (event: KeyboardEvent) => {
  if (event.key === 'Escape' && open.value) {
    open.value = false
  }
}

onMounted(() => {
  document.addEventListener('click', handleDocumentClick)
  document.addEventListener('keydown', handleKeydown)
})

onUnmounted(() => {
  document.removeEventListener('click', handleDocumentClick)
  document.removeEventListener('keydown', handleKeydown)
})
</script>

<style scoped>
.language-switch {
  position: relative;
  display: inline-flex;
  align-items: center;
}

.language-switch-trigger {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 80px;
  padding: 0 15px;
  color: #999;
  text-decoration: none;
}

.language-switch-trigger:hover {
  color: #666;
}

.language-switch-menu {
  position: absolute;
  top: calc(100% - 12px);
  right: 0;
  min-width: 140px;
  padding: 10px 14px;
  z-index: 1020;
}

.language-switch-menu a {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  white-space: nowrap;
}

.language-check {
  font-size: 0.85em;
}

@media (max-width: 767px) {
  .language-switch-trigger {
    padding: 0 6px;
  }
}
</style>
