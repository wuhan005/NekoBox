<template>
  <div class="upload-toolbar uk-flex-wrap uk-text-small">
    <label class="uk-form-custom">
      <span uk-icon="image"></span>
      {{ t('common.addImage') }}
      <span v-if="limit > 1">({{ images.length }}/{{ limit }})</span>
      <input name="images" type="file" accept="image/*" :multiple="limit > 1" :disabled="disabled" @change="select">
    </label>
    <span v-for="(file, index) in images" :key="index" class="attachment">
      <span class="uk-text-truncate" :title="file.name">{{ file.name }}</span>
      <button type="button" class="uk-icon-link uk-flex-none" uk-icon="close" :disabled="disabled"
              :aria-label="t('common.removeImage', {name: file.name})"
              @click="images = images.filter((_, i) => i !== index)"></button>
    </span>
    <span v-if="replacing && images.length" class="uk-text-meta">{{ t('question.replaceImages') }}</span>
  </div>
</template>

<script setup lang="ts">
import {useI18n} from 'vue-i18n'
import {ToastError} from '@/utils/notify.ts'

const {t} = useI18n()
const images = defineModel<File[]>({required: true})
const {limit = 1, replacing = false, disabled = false} = defineProps<{
  limit?: number
  replacing?: boolean
  disabled?: boolean
}>()

function select(event: Event) {
  const input = event.target as HTMLInputElement
  const selected = Array.from(input.files ?? [])
  input.value = ''
  if (!selected.length) return
  const next = limit > 1 ? [...images.value, ...selected] : selected
  if (next.length > limit) {
    ToastError(t('common.tooManyImages', {limit}))
    return
  }
  if (selected.some(file => file.size > 5 * 1024 * 1024)) {
    ToastError(t('common.imageTooLarge'))
    return
  }
  images.value = next
}
</script>

<style scoped>
.upload-toolbar {
  padding-inline: 10px;
  box-sizing: border-box;
  gap: 6px 12px;
}

.attachment {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  max-width: 100%;
}
</style>
