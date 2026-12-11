<template>
  <div class="uk-card uk-card-default uk-card-body">
    <h1 class="uk-heading-small">NekoBox</h1>
    <p>{{ t('home.tagline') }}</p>
    <br>
    <hr>

    <Skeleton :count="3" :loading="isLogLoading">
      <div>
        <p class=uk-article-meta>{{ t('home.changeLogMeta', {date: humanizeDate(log.date)}) }}</p>
        <span class=uk-text-small v-html="log.content"></span>
      </div>
      <p class="uk-text-right uk-text-small">
        <a class="uk-link-text"
           :href="router.resolve({name: 'change-logs'}).href"
           @click.prevent="handleViewChangeLogs">{{ t('home.viewMore') }}</a>
      </p>
    </Skeleton>
  </div>
</template>

<script setup lang="ts">
import {ref, onMounted} from "vue";
import {useI18n} from "vue-i18n";
import {useRouter} from "vue-router";
import {type ChangeLogItem, getChangeLogs} from "@/utils/feeds.ts";
import {humanizeDate} from "@/utils/humanize.ts";
import {Skeleton} from 'vue-loading-skeleton';

const {t} = useI18n()
const router = useRouter()
const isLogLoading = ref<boolean>(true)
const log = ref<ChangeLogItem>({
  date: '',
  content: ''
})
const handleViewChangeLogs = () => {
  router.push({name: 'change-logs'})
}

onMounted(() => {
  getChangeLogs().then(res => {
    log.value = res.data[0]
  }).finally(() => {
    isLogLoading.value = false
  })
})
</script>

<style scoped>

</style>