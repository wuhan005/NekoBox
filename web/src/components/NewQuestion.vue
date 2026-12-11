<template>
  <div v-if="!canPostQuestion">
    <div uk-alert class="uk-text-center">
      <p>{{ t('question.registerOnlyNotice') }}</p>
    </div>
    <div class="uk-margin uk-text-center">
      <RouterLink class="uk-button uk-button-primary" :to="{name: 'sign-in', query: {to: route.fullPath}}">{{ t('question.goToSignIn') }}</RouterLink>
    </div>
  </div>

  <div v-else class="uk-margin">
    <div v-if="successMessageVisible" class="uk-alert uk-alert-success">
      <button type="button" class="uk-alert-close" uk-close :aria-label="t('common.closeAlert')" @click="successMessageVisible = false"></button>
      <p v-html="successMessage"></p>
    </div>

    <Form @submit="handleSubmit">
      <div class="uk-margin uk-text-center">
      <textarea v-model="postQuestionForm.content"
                name="content" class="uk-textarea" rows="5" :placeholder="t('question.placeholder')"
                maxlength="1000"></textarea>

        <div class="upload-toolbar">
          <div class="uk-form-custom">
            <a href="#" class="uk-icon-link" uk-icon="image" style="margin-left: 10px"></a>
            <span style="font-size: 12px; margin-left: 5px">
            {{ postQuestionForm.images.length === 0 ? t('common.addImage') : postQuestionForm.images[0].name }}
          </span>
            <input ref="imageUploader" name="images" type="file" accept="image/*" @change="handleSelectImage">
          </div>
          <button v-if="postQuestionForm.images.length > 0" type="button" class="uk-icon-link" uk-icon="close"
                  style="margin-left: 10px;" @click="handleRemoveSelectedImage"></button>
        </div>
      </div>

      <div class="uk-margin uk-grid-small">
        <label class="uk-text-small">
          <input v-model="postQuestionForm.isPrivate" name="private" type="checkbox" class="uk-checkbox"/> {{ t('question.keepPrivate') }}
        </label>
        <label class="uk-text-small">
          <input v-model="receiveReplyViaEmail" type="checkbox" class="uk-checkbox"/> {{ t('question.receiveReplyEmail') }}
        </label>
        <div v-show="receiveReplyViaEmail">
          <label>
            <label
                class="uk-form-label">{{ t('question.receiveReplyEmailLabel') }}</label>
            <input v-model="postQuestionForm.receiveReplyEmail" name="receiveReplyEmail" class="uk-input" type="text"
                   :placeholder="t('fields.emailAddress')"/>
          </label>
        </div>
        <br>
      </div>

      <div class="uk-margin uk-text-center">
        <button type="submit" class="uk-button uk-button-primary" :disabled="isLoading || !captchaReady">
          {{ isLoading ? t('question.sending') : (captchaReady ? t('question.sendButton') : t('common.loading')) }}
        </button>
      </div>
    </Form>

    <Captcha ref="captchaRef"/>
  </div>
</template>

<script setup lang="ts">
import {ref, computed, defineProps} from "vue";
import {useI18n} from "vue-i18n";
import {useAppStore, useAuthStore} from "@/store";
import {api} from "@/api/client.ts";
import {Form} from "vee-validate";
import {ToastError} from "@/utils/notify.ts";
import {useRoute} from "vue-router";
import Captcha from "@/components/Captcha.vue";

const {t} = useI18n()
const route = useRoute();

const authStore = useAuthStore()
const appStore = useAppStore()

const captchaRef = ref<InstanceType<typeof Captcha> | null>(null)
const captchaReady = computed(() => captchaRef.value?.ready ?? false)

const canPostQuestion = computed(() => {
  return props.harassmentSetting !== 'register_only' || authStore.isSignedIn
})

const props = defineProps({
  harassmentSetting: {
    type: String,
    required: true
  },
  pageProfileDomain: {
    type: String,
    required: true
  }
})

interface PostQuestionForm {
  content: string;
  receiveReplyEmail: string;
  images: File[];
  isPrivate: boolean;
}

const receiveReplyViaEmail = ref<boolean>(false)
const postQuestionForm = ref<PostQuestionForm>({
  content: '',
  receiveReplyEmail: '',
  images: [],
  isPrivate: false,
})

const isLoading = ref<boolean>(false)
const successMessageVisible = ref<boolean>(false)
const successMessage = ref<string>('')

const handleSubmit = async () => {
  if (isLoading.value || !captchaReady.value) return
  if (!captchaRef.value) {
    ToastError(t('captcha.loadFailedRefresh'))
    return
  }

  isLoading.value = true
  try {
    let captcha: string
    try {
      captcha = await captchaRef.value.acquire('post_question')
    } catch {
      ToastError(t('captcha.incomplete'))
      return
    }
    if (!captcha.trim()) {
      ToastError(t('captcha.acquireFailed'))
      return
    }
    const {content, receiveReplyEmail, images, isPrivate} = postQuestionForm.value
    const {data} = await api.users.postQuestion(props.pageProfileDomain, {
      content,
      receiveReplyEmail: receiveReplyViaEmail.value ? receiveReplyEmail : '',
      isPrivate,
      captcha,
      'images[]': images[0],
    })
    appStore.invalidateQuestions()
    successMessage.value = data
    successMessageVisible.value = true
    if (imageUploader.value) imageUploader.value.value = ''
    receiveReplyViaEmail.value = false
    postQuestionForm.value = {content: '', receiveReplyEmail: '', images: [], isPrivate: false}
  } catch {
    // API errors are displayed by the interceptor; retain the draft for retry.
  } finally {
    isLoading.value = false
  }
}

const imageUploader = ref<HTMLInputElement | null>(null)
const handleSelectImage = (event: Event) => {
  const target = event.target as HTMLInputElement
  if (target.files && target.files.length > 0) {
    postQuestionForm.value.images = Array.from(target.files)
  } else {
    postQuestionForm.value.images = []
  }
}

const handleRemoveSelectedImage = () => {
  if (imageUploader.value) {
    imageUploader.value.value = ''
  }
  postQuestionForm.value.images = []
}
</script>

<style scoped>

</style>
