<template>
  <div ref="rootRef" class="uk-select-wrapper" :class="widthClass">
    <button
        ref="triggerRef"
        :id="id"
        type="button"
        class="uk-input uk-select-trigger"
        :class="{ 'uk-select-trigger-open': open }"
        :disabled="disabled"
        role="combobox"
        aria-haspopup="listbox"
        :aria-expanded="open"
        :aria-controls="listboxId"
        :aria-activedescendant="open && activeIndex >= 0 ? optionId(activeIndex) : undefined"
        @click="toggle"
        @keydown="handleKeydown"
    >
      <span class="uk-select-value">{{ selectedLabel }}</span>
      <svg
          width="14"
          height="14"
          viewBox="0 0 20 20"
          fill="none"
          stroke="currentColor"
          stroke-width="1.8"
          stroke-linecap="round"
          stroke-linejoin="round"
          class="uk-select-chevron"
          :class="{ 'uk-select-chevron-open': open }"
          aria-hidden="true"
      >
        <path d="M5 7.5l5 5 5-5"/>
      </svg>
    </button>

    <div
        v-if="open"
        :id="listboxId"
        class="uk-dropdown uk-open uk-select-menu"
        role="listbox"
    >
      <ul class="uk-nav uk-select-options">
        <li
            v-for="(option, index) in options"
            :key="option.value"
            :id="optionId(index)"
            role="option"
            :aria-selected="option.value === modelValue"
            class="uk-select-option"
            :class="{
              'uk-active': option.value === modelValue,
              'uk-select-option-focused': index === activeIndex,
            }"
            @mouseenter="activeIndex = index"
            @mousedown.prevent
            @click="select(option.value)"
        >
          <span class="uk-select-option-label">{{ option.label }}</span>
          <svg
              v-if="option.value === modelValue"
              class="uk-select-check"
              width="14"
              height="14"
              viewBox="0 0 20 20"
              fill="none"
              stroke="currentColor"
              stroke-width="2.2"
              stroke-linecap="round"
              stroke-linejoin="round"
              aria-hidden="true"
          >
            <path d="M4 10.5l4 4 8-9"/>
          </svg>
        </li>
      </ul>
    </div>
  </div>
</template>

<script setup lang="ts">
import {computed, nextTick, onMounted, onUnmounted, ref, useId, watch} from 'vue'

export interface UkSelectOption {
  value: string
  label: string
}

const props = withDefaults(defineProps<{
  id?: string
  modelValue: string
  options: UkSelectOption[]
  disabled?: boolean
  widthClass?: string
}>(), {
  id: undefined,
  disabled: false,
  widthClass: 'uk-form-width-medium',
})

const emit = defineEmits<{
  'update:modelValue': [value: string]
  change: [value: string]
}>()

const uid = useId()
const listboxId = `uk-select-listbox-${uid}`
const optionId = (index: number) => `uk-select-option-${uid}-${index}`

const open = ref(false)
const activeIndex = ref(-1)
const rootRef = ref<HTMLElement | null>(null)
const triggerRef = ref<HTMLButtonElement | null>(null)

const selectedIndex = computed(() => props.options.findIndex(o => o.value === props.modelValue))
const selectedLabel = computed(() => props.options[selectedIndex.value]?.label ?? '')

watch(() => props.disabled, (disabled) => {
  if (disabled) open.value = false
})

const openMenu = () => {
  if (props.disabled || props.options.length === 0) return
  open.value = true
  activeIndex.value = selectedIndex.value >= 0 ? selectedIndex.value : 0
}

const closeMenu = (restoreFocus = false) => {
  open.value = false
  activeIndex.value = -1
  if (restoreFocus) {
    void nextTick(() => triggerRef.value?.focus())
  }
}

const toggle = () => {
  if (props.disabled) return
  if (open.value) {
    closeMenu()
  } else {
    openMenu()
  }
}

const select = (value: string) => {
  closeMenu(true)
  emit('update:modelValue', value)
  emit('change', value)
}

const handleKeydown = (event: KeyboardEvent) => {
  if (props.disabled) return

  if (!open.value) {
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault()
      openMenu()
    }
    return
  }

  switch (event.key) {
    case 'ArrowDown':
      event.preventDefault()
      activeIndex.value = (activeIndex.value + 1) % props.options.length
      break
    case 'ArrowUp':
      event.preventDefault()
      activeIndex.value = (activeIndex.value - 1 + props.options.length) % props.options.length
      break
    case 'Home':
      event.preventDefault()
      activeIndex.value = 0
      break
    case 'End':
      event.preventDefault()
      activeIndex.value = props.options.length - 1
      break
    case 'Enter':
    case ' ':
      event.preventDefault()
      if (activeIndex.value >= 0 && activeIndex.value < props.options.length) {
        select(props.options[activeIndex.value].value)
      }
      break
    case 'Escape':
      event.preventDefault()
      event.stopPropagation()
      closeMenu(true)
      break
    case 'Tab':
      closeMenu()
      break
  }
}

const handleDocumentClick = (event: MouseEvent) => {
  if (!open.value) return
  const target = event.target as Node | null
  if (!target) return
  if (rootRef.value?.contains(target)) return
  if (props.id && target instanceof Element && target.closest(`label[for="${CSS.escape(props.id)}"]`)) {
    return
  }
  closeMenu()
}

onMounted(() => {
  document.addEventListener('click', handleDocumentClick)
})

onUnmounted(() => {
  document.removeEventListener('click', handleDocumentClick)
})
</script>

<style scoped>
.uk-select-wrapper {
  position: relative;
  display: inline-block;
  max-width: 100%;
}

.uk-select-trigger {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  width: 100%;
  padding: 0 10px;
  text-align: left;
  cursor: pointer;
  transition: border-color 0.15s ease, background-color 0.15s ease;
}

.uk-select-trigger:hover:not(:disabled) {
  border-color: #cccccc;
}

.uk-select-trigger:disabled {
  cursor: not-allowed;
}

.uk-select-trigger-open {
  border-color: #1e87f0;
}

.uk-select-value {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.uk-select-chevron {
  flex-shrink: 0;
  opacity: 0.65;
  transition: transform 0.15s ease;
}

.uk-select-chevron-open {
  transform: rotate(180deg);
}

.uk-select-menu {
  position: absolute;
  top: calc(100% + 4px);
  left: 0;
  width: 100%;
  min-width: 100%;
  box-sizing: border-box;
  padding: 6px;
  border: 1px solid #e5e5e5;
  box-shadow: 0 6px 18px rgba(0, 0, 0, 0.08);
  z-index: 1020;
  animation: uk-select-fade 0.12s ease-out;
}

.uk-select-options {
  margin: 0;
  padding: 0;
  list-style: none;
}

.uk-select-option {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 7px 10px;
  font-size: 0.9375rem;
  line-height: 1.4;
  color: #333333;
  cursor: pointer;
  user-select: none;
  transition: background-color 0.12s ease, color 0.12s ease;
}

.uk-select-option-focused {
  background-color: rgba(30, 135, 240, 0.08);
}

.uk-select-option.uk-active {
  color: #1e87f0;
  font-weight: 500;
}

.uk-select-option-label {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.uk-select-check {
  flex-shrink: 0;
}

@keyframes uk-select-fade {
  from {
    opacity: 0;
    transform: translateY(-4px);
  }
  to {
    opacity: 1;
    transform: translateY(0);
  }
}
</style>
