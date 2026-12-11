<template>
  <div>
    <div class="uk-card uk-card-default">
      <div class="uk-card-header">
        <div class="uk-text-left uk-text-small uk-text-muted">
          <Skeleton :loading="!question.createdAt" width="20%">{{ humanizeDate(question.createdAt) }}</Skeleton>
        </div>
        <h4 class="uk-text-center uk-margin-top uk-margin-bottom uk-text-break pre-wrap">
          <Skeleton>{{ question.content }}</Skeleton>
        </h4>
        <ul v-if="question.questionImageURLs.length > 0" class="uk-thumbnav" uk-margin>
          <li v-for="(imageURL, index) in question.questionImageURLs" v-bind:key="index" uk-lightbox>
            <a :href="imageURL">
              <img class="uk-border-rounded uk-object-fill" :src="imageURL" width="100" height="100"/>
            </a>
          </li>
        </ul>
      </div>

      <div v-if="question.answer" class="uk-card-body">
        <p class="uk-text-small uk-text-break pre-wrap">
          <Skeleton>{{ question.answer }}</Skeleton>
        </p>
        <ul v-if="question.answerImageURLs.length > 0" class="uk-thumbnav" uk-margin>
          <li v-for="(imageURL, index) in question.answerImageURLs" v-bind:key="index" uk-lightbox>
            <a :href="imageURL">
              <img class="uk-border-rounded uk-object-fill" :src="imageURL" width="100" height="100"/>
            </a>
          </li>
        </ul>
        <p v-if="profile" class="uk-text-small uk-text-right uk-text-muted">{{ t('question.answerFrom', {name: profile.name}) }}</p>
      </div>

      <div class="uk-card-footer">
        <div v-if="question.isOwner">
          <div class="uk-float-right">
            <button type="button" class="uk-button uk-button-default uk-button-small"
                    :disabled="isSettingVisible || isSubmitting" @click="handleSetVisible">
              {{ question.isPrivate ? t('question.setPublic') : t('question.setPrivate') }}
            </button>
          </div>

          <a class="uk-button uk-button-danger uk-button-small" href="#">{{ t('question.deleteButton') }}</a>
          <div class="uk-dropbar uk-card-default" uk-drop="mode: click">
            <h3 class="uk-card-title">{{ t('question.dangerTitle') }}</h3>
            <p>{{ t('question.deleteConfirmLine1') }}<br/>{{ t('question.deleteConfirmLine2') }}</p>
            <button type="button" class="uk-button uk-button-danger" @click="handleDelete">{{ t('question.confirmDelete') }}</button>
          </div>

          <h5 class="uk-text-center">{{ t('question.answerHeading') }}</h5>
          <Form @submit="handleAnswer">
            <div class="uk-margin uk-text-center">
              <textarea v-model="answerQuestionForm.answer"
                        name="answer" class="uk-textarea" rows="5" maxlength="1000"
                        :placeholder="t('question.answerPlaceholder')">
              </textarea>

              <div class="upload-toolbar">
                <div class="uk-form-custom">
                  <a href="#" class="uk-icon-link" uk-icon="image" style="margin-left: 10px"></a>
                  <span style="font-size: 12px; margin-left: 5px">
                      {{ answerQuestionForm.images.length === 0 ? t('common.addImage') : answerQuestionForm.images[0].name }}
                    </span>
                  <input ref="imageUploader" name="images" type="file" accept="image/*" @change="handleSelectImage">
                </div>
                <button v-if="answerQuestionForm.images.length > 0" type="button" class="uk-icon-link" uk-icon="close"
                        style="margin-left: 10px;" @click="handleRemoveSelectedImage"></button>
              </div>
            </div>

            <div v-if="question.hasReplyEmail" class="uk-alert-warning uk-text-small" uk-alert>
              <p>{{ t('question.replyEmailNotice') }}</p>
            </div>

            <div class="uk-margin uk-text-center">
              <button type="submit" class="uk-button uk-button-primary" :disabled="isSubmitting || isSettingVisible">
                <span v-if="isSubmitting">{{ t('common.submitting') }}</span>
                <span v-else>{{ question.answer ? t('question.updateAnswer') : t('question.publishAnswer') }}</span>
              </button>
            </div>
          </Form>
        </div>

        <div v-else-if="!isLoading && question.id && profile">
          <h5 class="uk-text-center">{{ t('question.askMoreHeading') }}</h5>
          <NewQuestion
              :page-profile-domain="profile.domain"
              :harassment-setting="profile.harassmentSetting"
          />
        </div>
        <Skeleton v-else-if="isLoading || isInitalLoading" :count="3"></Skeleton>

        <div v-if="!isLoading && !question.id" class="uk-alert uk-alert-danger" role="alert">
          {{ t('question.loadQuestionFailed') }}
          <button type="button" class="uk-button uk-button-default" @click="fetchQuestion">{{ t('question.reloadQuestion') }}</button>
        </div>
        <div v-if="!isInitalLoading && !profile" class="uk-alert uk-alert-danger" role="alert">
          {{ t('question.loadOwnerFailed') }}
          <button type="button" class="uk-button uk-button-default" @click="fetchProfile">{{ t('question.reloadOwner') }}</button>
        </div>

        <hr class="uk-divider-icon">
        <Skeleton v-if="isInitalLoading" :count="5"/>
        <PageQuestions
            v-else-if="profile"
            :page-profile-name="profile.name"
            :page-profile-domain="profile.domain"
        />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import {ref, onMounted, onUnmounted, watch} from "vue";
import {useI18n} from "vue-i18n";
import PageQuestions from "@/components/PageQuestions.vue";
import {api} from "@/api/client.ts";
import type {PageQuestion, UserProfile} from "@/api/api.ts";
import {useRoute, useRouter} from "vue-router";
import {useAppStore} from "@/store";
import {humanizeDate} from "@/utils/humanize.ts";
import NewQuestion from "@/components/NewQuestion.vue";
import {ToastSuccess} from "@/utils/notify.ts";
import {Form} from "vee-validate";
import {Skeleton} from "vue-loading-skeleton";

const {t} = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const domain = ref<string>(route.params.domain as string || '')
const questionID = ref<string>(route.params.questionID as string || '')
const questionToken = ref<string>(route.query.t as string || '')

const isLoading = ref<boolean>(true)
const profile = ref<UserProfile | null>(null)
const EMPTY_QUESTION: PageQuestion = {
  id: 0,
  isOwner: false,
  createdAt: '',
  answeredAt: '',
  content: '',
  answer: '',
  questionImageURLs: [],
  answerImageURLs: [],
  isPrivate: false,
  hasReplyEmail: false,
}
const question = ref<PageQuestion>(EMPTY_QUESTION)
let questionRequest = 0
let isUnmounted = false
onUnmounted(() => { isUnmounted = true })

interface AnswerQuestionForm {
  answer: string;
  images: File[];
}

const isSubmitting = ref<boolean>(false)
const isSettingVisible = ref<boolean>(false)
const answerQuestionForm = ref<AnswerQuestionForm>({
  answer: '',
  images: [],
})
const handleAnswer = () => {
  if (isSubmitting.value || isSettingVisible.value || isLoading.value || !question.value.isOwner) return
  const request = questionRequest
  const {answer, images} = answerQuestionForm.value
  isSubmitting.value = true
  api.mine.answerQuestion(Number(questionID.value), {answer, 'images[]': images[0]})
      .then(res => {
        appStore.invalidateAnsweredQuestions()
        if (isUnmounted || request !== questionRequest) return
        ToastSuccess(res.data)
        if (answerQuestionForm.value.images === images) handleRemoveSelectedImage()
        return fetchQuestion()
      })
      .catch(() => {}) // API errors are displayed by the interceptor.
      .finally(() => {
        isSubmitting.value = false
      })
}

const imageUploader = ref<HTMLInputElement | null>(null)
const handleSelectImage = (event: Event) => {
  const target = event.target as HTMLInputElement
  if (target.files && target.files.length > 0) {
    answerQuestionForm.value.images = Array.from(target.files)
  } else {
    answerQuestionForm.value.images = []
  }
}

const handleRemoveSelectedImage = () => {
  if (imageUploader.value) {
    imageUploader.value.value = ''
  }
  answerQuestionForm.value.images = []
}

const handleDelete = () => {
  api.mine.deleteQuestion(Number(questionID.value)).then(res => {
    appStore.invalidateAnsweredQuestions()
    ToastSuccess(res.data)
    router.push({
      name: 'profile',
      params: {
        domain: domain.value
      }
    })
  })
}

const handleSetVisible = () => {
  if (isSettingVisible.value || isSubmitting.value || isLoading.value || !question.value.isOwner) return
  const request = questionRequest
  const visible = question.value.isPrivate
  isSettingVisible.value = true
  api.mine.setQuestionVisible(Number(questionID.value), {visible}).then(res => {
    appStore.invalidateAnsweredQuestions()
    if (isUnmounted || request !== questionRequest) return
    question.value.isPrivate = !visible
    ToastSuccess(res.data)
  }).catch(() => {
    // API errors are displayed by the interceptor.
  }).finally(() => {
    isSettingVisible.value = false
  })
}

watch(() => [route.params, route.query], () => {
  domain.value = route.params.domain as string || ''
  questionID.value = route.params.questionID as string || ''
  questionToken.value = route.query.t as string || ''
  handleRemoveSelectedImage()
  fetchQuestion()
})

const fetchQuestion = () => {
  const request = ++questionRequest
  isLoading.value = true
  question.value = { ...EMPTY_QUESTION }

  return api.users.getUserQuestion(domain.value, Number(questionID.value), {t: questionToken.value})
      .then(({data: res}) => {
        if (isUnmounted || request !== questionRequest) return
        question.value = res
        answerQuestionForm.value.answer = res.answer || ''
      })
      .catch(err => {
        if (isUnmounted || request !== questionRequest) return
        const statusCode = err.response?.status
        if (statusCode === 404) {
          router.push({name: 'home'})
        }
      })
      .finally(() => {
        if (isUnmounted || request !== questionRequest) return
        isLoading.value = false
      })
}

const isInitalLoading = ref<boolean>(true)
const fetchProfile = () => {
  isInitalLoading.value = true
  return api.users.getUserProfile(domain.value)
      .then(res => {
        if (isUnmounted) return
        profile.value = res.data
      })
      .catch(err => {
        if (isUnmounted) return
        const statusCode = err.response?.status
        if (statusCode === 404) {
          router.push({name: 'home'})
        }
      })
      .finally(() => {
        if (isUnmounted) return
        isInitalLoading.value = false
      })
}
onMounted(() => {
  fetchProfile()
  fetchQuestion()
})
</script>

<style scoped>

</style>
