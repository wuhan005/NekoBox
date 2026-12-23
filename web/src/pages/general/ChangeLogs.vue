<template>
  <div class="uk-card uk-card-default uk-card-body">
    <h2>{{ t('changeLogs.title') }}</h2>
    <div>
      <p>{{ t('changeLogs.subtitle') }}</p>
    </div>
    <dl v-if="!isLoading" class="uk-description-list uk-description-list-divider">
      <div v-for="(item, index) in logs" v-bind:key="index">
        <hr>
        <dt>{{ humanizeDate(item.publishedAt) }}</dt>
        <br>
        <dd class="uk-text-small" v-html="renderMarkdown(item.content)"></dd>
      </div>
    </dl>
    <div v-else>
      <hr/>
      <span>{{ t('common.loading') }}</span>
    </div>
  </div>
</template>

<script setup lang="ts">
import {ref, onMounted} from "vue";
import {useI18n} from "vue-i18n";
import {humanizeDate} from "@/utils/humanize.ts";
import {renderMarkdown} from "@/utils/markdown.ts";
import {type ChangeLogItem, getChangeLogs} from "@/utils/feeds.ts";

const {t} = useI18n()
const isLoading = ref<boolean>(true)
const logs = ref<ChangeLogItem[]>([])

onMounted(() => {
  getChangeLogs().then(res => {
    logs.value = res
  }).finally(() => {
    isLoading.value = false
  })
})
</script>

<style scoped>

</style>