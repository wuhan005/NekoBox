<template>
  <template v-if="profile">
    <ProfileCard
        :name="profile.name"
        :intro="profile.intro"
        :avatar="profile.avatar"
        :background="profile.background"
        :show-pass-badge="profile.features?.avatar_badge === true"
    />

    <div>
      <div class="uk-card uk-card-default uk-card-small uk-card-body">
        <div style="display: flex;align-items: center;justify-content: space-between;">
          <div style="width: 36px"></div>
          <p class="uk-text-center uk-text-small">{{ t('profile.anonymousHint') }}</p>
          <a href="#qrcode-modal" class="uk-icon-button" uk-icon="social" uk-toggle></a>
        </div>

        <ShareQRCode :name="profile.name" :avatar="profile.avatar"
                     :qrcode="externalURL + router.resolve({name: 'profile', params: {domain: profile.domain}}).href"/>

        <NewQuestion
            :page-profile-domain="profile.domain"
            :image-limit="profile.viewerImageLimit"
            :harassment-setting="profile.harassmentSetting"
        />

        <hr class="uk-divider-icon">
        <PageQuestions
            :page-profile-name="profile.name"
            :page-profile-domain="profile.domain"
        />
      </div>
    </div>
  </template>
  <Skeleton v-else-if="isLoading" :count="8"/>
  <div v-else class="uk-alert uk-alert-danger" role="alert">
    {{ t('profile.loadFailed') }}
    <button type="button" class="uk-button uk-button-default" @click="fetchProfile">{{ t('profile.reloadButton') }}</button>
  </div>
</template>

<script setup lang="ts">
import {ref, onMounted, onUnmounted, watchEffect} from "vue";
import {useI18n} from "vue-i18n";
import {api} from "@/api/client.ts";
import type {UserProfile} from "@/api/api.ts";
import {useRoute, useRouter} from "vue-router";
import {externalURL} from "@/utils/config.ts";
import PageQuestions from "@/components/PageQuestions.vue";
import NewQuestion from "@/components/NewQuestion.vue";
import ShareQRCode from "@/components/ShareQRCode.vue";
import ProfileCard from "@/components/ProfileCard.vue";
import {Skeleton} from 'vue-loading-skeleton';

const {t} = useI18n()
const route = useRoute()
const router = useRouter()
const domain = route.params.domain as string

const isLoading = ref<boolean>(true)
const profile = ref<UserProfile | null>(null)
let isUnmounted = false
onUnmounted(() => { isUnmounted = true })
const isCurrentProfile = () => route.name === 'profile' && route.params.domain === domain

watchEffect(() => {
  if (isCurrentProfile() && profile.value) {
    document.title = `${profile.value.name} - NekoBox`
  }
})

const fetchProfile = () => {
  isLoading.value = true
  return api.users.getUserProfile(domain)
      .then(res => {
        if (isUnmounted) return
        profile.value = res.data
      })
      .catch(err => {
        if (isUnmounted) return
        const statusCode = err.response?.status
        if (statusCode === 404 && isCurrentProfile()) {
          router.push({name: 'home'})
        }
      })
      .finally(() => {
        isLoading.value = false
      })
}
onMounted(fetchProfile)
</script>

<style scoped>

</style>
