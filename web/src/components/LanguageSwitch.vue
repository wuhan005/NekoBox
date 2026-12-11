<template>
  <span ref="rootRef" class="language-switch">
    <button
        ref="triggerRef"
        type="button"
        class="language-switch-trigger"
        :title="triggerTitle"
        :aria-label="triggerTitle"
        aria-haspopup="menu"
        :aria-expanded="open"
        @click="toggle"
    >
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor"
           stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <circle cx="12" cy="12" r="9"/>
        <path d="M3 12h18"/>
        <path d="M12 3a14.5 14.5 0 0 1 0 18"/>
        <path d="M12 3a14.5 14.5 0 0 0 0 18"/>
      </svg>
      <span>{{ activeLabel }}</span>
      <svg width="12" height="12" viewBox="0 0 20 20" fill="none" stroke="currentColor"
           stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"
           class="language-chevron" :class="{ 'language-chevron-open': open }" aria-hidden="true">
        <path d="M6 12l4-4 4 4"/>
      </svg>
    </button>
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
  </span>
</template>

<script setup lang="ts">
import {computed, nextTick, onMounted, onUnmounted, ref} from 'vue'
import {useI18n} from 'vue-i18n'
import {type AppLocale, LOCALE_OPTIONS} from '@/i18n'
import {languageSaveFailed, retrySaveLocale, setLocalePreference} from '@/utils/locale.ts'

const {locale, t} = useI18n()
const open = ref(false)
const rootRef = ref<HTMLElement | null>(null)
const triggerRef = ref<HTMLButtonElement | null>(null)

const activeLocale = computed(() => locale.value as AppLocale)
const activeLabel = computed(() => LOCALE_OPTIONS.find(o => o.value === activeLocale.value)?.label ?? '')
const triggerTitle = computed(() => `${t('common.switchLanguage')}: ${activeLabel.value}`)

const toggle = () => {
  open.value = !open.value
}

const closeAndFocusTrigger = () => {
  open.value = false
  void nextTick(() => triggerRef.value?.focus())
}

const select = async (next: AppLocale) => {
  closeAndFocusTrigger()
  try {
    if (next === activeLocale.value) {
      if (languageSaveFailed.value) {
        await retrySaveLocale({notify: false})
      }
      return
    }
    await setLocalePreference(next)
  } catch {
    // Keep the current language active if the locale bundle fails to download.
  }
}

const handleDocumentClick = (event: MouseEvent) => {
  if (!open.value) return
  if (rootRef.value && !rootRef.value.contains(event.target as Node)) {
    open.value = false
  }
}

const handleKeydown = (event: KeyboardEvent) => {
  if (event.key === 'Escape' && open.value) {
    closeAndFocusTrigger()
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
  gap: 4px;
  padding: 0;
  border: none;
  background: none;
  font: inherit;
  line-height: inherit;
  color: inherit;
  cursor: pointer;
}

.language-switch-trigger:hover {
  text-decoration: underline;
}

.language-chevron {
  transition: transform 0.15s ease;
}

.language-chevron-open {
  transform: rotate(180deg);
}

.language-switch-menu {
  position: absolute;
  bottom: calc(100% + 6px);
  right: 0;
  min-width: 140px;
  padding: 10px 14px;
  text-align: left;
  z-index: 1020;
}

.language-switch-menu a {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  white-space: nowrap;
  text-decoration: none;
}

.language-switch-menu a:hover {
  text-decoration: none;
}

.language-check {
  font-size: 0.85em;
}
</style>
