<template>
  <UkTabs v-model="currentTab" :tabs="TABS" class="question-tabs">
    <template #received>
      <Skeleton :count="3" :loading="received.isInitLoading"></Skeleton>
      <div v-if="!received.isInitLoading">
        <a
            v-for="(question, index) in received.questions"
            :key="question.id"
            :href="router.resolve({name: 'question', params: {domain: authStore.profile.domain, questionID: question.id}}).href"
            @click.prevent="handleViewReceived(question)"
        >
          <div>
            <hr v-if="index > 0">
            <span v-if="!question.isAnswered" class="uk-label uk-float-right uk-margin-small-right">{{ t('mine.unanswered') }}</span>
            <span v-if="question.isPrivate" class="uk-label uk-label-warning uk-float-right uk-margin-small-right">{{ t('mine.privateBadge') }}</span>
            <div class="uk-text-left uk-text-small uk-text-muted">{{ humanizeDate(question.createdAt) }}</div>
            <p class="uk-text-small uk-text-break">{{ question.content }}</p>
          </div>
        </a>
      </div>

      <div>
        <button
            v-if="received.hasMore"
            type="button"
            class="uk-button uk-button-default uk-width-1-1 uk-margin-small-bottom"
            :disabled="received.isLoading"
            @click="fetchReceivedQuestions"
        >
          <span v-if="!received.isLoading">{{ t('common.loadMore') }}</span>
          <span v-else>{{ t('common.loading') }}</span>
        </button>
        <div v-else class="uk-text-meta uk-text-center">
          <hr>
          {{ t('common.noMoreQuestions') }}
          <br><br>
        </div>
      </div>
    </template>

    <template #sent>
      <Skeleton :count="3" :loading="sent.isInitLoading"></Skeleton>
      <div v-if="!sent.isInitLoading">
        <a
            v-for="(question, index) in sent.questions"
            :key="question.id"
            :href="sentQuestionHref(question)"
            @click.prevent="handleViewSent(question)"
        >
          <div>
            <hr v-if="index > 0">
            <span v-if="!question.isAnswered" class="uk-label uk-float-right uk-margin-small-right">{{ t('mine.unanswered') }}</span>
            <span v-if="question.isPrivate" class="uk-label uk-label-warning uk-float-right uk-margin-small-right">{{ t('mine.privateBadge') }}</span>
            <div class="uk-text-left uk-text-small uk-text-muted">
              {{ humanizeDate(question.createdAt) }} · @{{ question.targetDomain || t('mine.expiredBox') }}
            </div>
            <p class="uk-text-small uk-text-break">{{ question.content }}</p>
          </div>
        </a>
      </div>

      <div>
        <button
            v-if="sent.hasMore"
            type="button"
            class="uk-button uk-button-default uk-width-1-1 uk-margin-small-bottom"
            :disabled="sent.isLoading"
            @click="fetchSentQuestions"
        >
          <span v-if="!sent.isLoading">{{ t('common.loadMore') }}</span>
          <span v-else>{{ t('common.loading') }}</span>
        </button>
        <div v-else class="uk-text-meta uk-text-center">
          <hr>
          {{ t('common.noMoreQuestions') }}
          <br><br>
        </div>
      </div>
    </template>
  </UkTabs>
</template>

<script setup lang="ts">
import {computed, reactive, ref, onMounted} from "vue";
import {useI18n} from "vue-i18n";
import {api} from "@/api/client.ts";
import type {MineQuestionsItem, MineSentQuestionsItem} from "@/api/api.ts";
import {useRouter} from "vue-router";
import {humanizeDate} from "@/utils/humanize.ts";
import {useAuthStore} from "@/store";
import {Skeleton} from "vue-loading-skeleton";
import UkTabs from "@/components/UkTabs.vue";

const {t} = useI18n()
const router = useRouter()
const authStore = useAuthStore()

const PAGE_SIZE = 20
const receivedTotal = ref<number>(0)
const sentTotal = ref<number>(0)
const TABS = computed(() => [
  {name: 'received', label: t('mine.receivedTab', {count: receivedTotal.value})},
  {name: 'sent', label: t('mine.sentTab', {count: sentTotal.value})},
])

const currentTab = ref<string>('received')

interface ListState<T> {
  isInitLoading: boolean;
  isLoading: boolean;
  hasMore: boolean;
  cursor: string;
  questions: T[];
}

const received = reactive<ListState<MineQuestionsItem>>({
  isInitLoading: true,
  isLoading: false,
  hasMore: true,
  cursor: '',
  questions: [],
})

const sent = reactive<ListState<MineSentQuestionsItem>>({
  isInitLoading: true,
  isLoading: false,
  hasMore: true,
  cursor: '',
  questions: [],
})

const fetchReceivedQuestions = () => {
  received.isLoading = true
  api.mine.listMineQuestions({cursor: received.cursor, pageSize: PAGE_SIZE})
      .then(({data: res}) => {
        receivedTotal.value = res.total
        received.questions = received.questions.concat(res.questions)
        received.cursor = res.cursor
        if (res.questions.length < PAGE_SIZE) {
          received.hasMore = false
        }
      })
      .finally(() => {
        received.isLoading = false
        received.isInitLoading = false
      })
}

const fetchSentQuestions = () => {
  sent.isLoading = true
  api.mine.listMineSentQuestions({cursor: sent.cursor, pageSize: PAGE_SIZE})
      .then(({data: res}) => {
        sentTotal.value = res.total
        sent.questions = sent.questions.concat(res.questions)
        sent.cursor = res.cursor
        if (res.questions.length < PAGE_SIZE) {
          sent.hasMore = false
        }
      })
      .finally(() => {
        sent.isLoading = false
        sent.isInitLoading = false
      })
}

const handleViewReceived = (question: MineQuestionsItem) => {
  router.push({
    name: 'question',
    params: {
      domain: authStore.profile.domain,
      questionID: question.id
    }
  })
}

const sentQuestionHref = (question: MineSentQuestionsItem) => {
  if (!question.targetDomain) {
    return '#'
  }

  return router.resolve({
    name: 'question',
    params: {
      domain: question.targetDomain,
      questionID: question.id,
    }
  }).href
}

const handleViewSent = (question: MineSentQuestionsItem) => {
  if (!question.targetDomain) {
    return
  }

  router.push({
    name: 'question',
    params: {
      domain: question.targetDomain,
      questionID: question.id,
    }
  })
}

onMounted(() => {
  fetchReceivedQuestions()
  fetchSentQuestions()
})
</script>

<style scoped>
.question-tabs :deep(.uk-tab-panel) {
  animation: none;
}
</style>
