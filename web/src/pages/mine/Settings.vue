<template>
  <UkTabs
      v-model="currentTab"
      :tabs="TABS"
      @change="handleChangeTab"
  >
    <template #profile>
      <p v-if="profileLoading" role="status">{{ t('settings.profile.loading') }}</p>
      <div v-else-if="!profileLoaded" role="alert">
        {{ t('settings.profile.loadFailed') }}
        <button type="button" class="uk-button uk-button-default" @click="fetchProfile">{{ t('common.reload') }}</button>
      </div>
      <Form v-else @submit="updateProfile">
        <div class="uk-margin">
          <label class="uk-form-label" for="email">{{ t('fields.email') }}</label>
          <input v-model="profile.email" id="email" class="uk-input" type="text" disabled/>
        </div>
        <div class="uk-margin">
          <label class="uk-form-label" for="name">{{ t('fields.name') }}</label>
          <Field v-model="updateProfileForm.name" id="name" name="name" class="uk-input" type="text" rules="required"
                 :label="t('fields.name')" :disabled="profileSaving"/>
          <ErrorMessage class="field-error-message" name="name"/>
        </div>
        <div class="uk-margin">
          <label class="uk-form-label" for="oldPassword">{{ t('fields.oldPassword') }}</label>
          <Field v-model="updateProfileForm.oldPassword" class="uk-input" id="oldPassword" name="oldPassword"
                 type="password" :disabled="profileSaving"
                 :placeholder="t('settings.profile.passwordPlaceholder')"/>
          <ErrorMessage class="field-error-message" name="oldPassword"/>
        </div>
        <div class="uk-margin">
          <label class="uk-form-label" for="newPassword">{{ t('fields.newPassword') }}</label>
          <Field v-model="updateProfileForm.newPassword" class="uk-input" id="newPassword" name="newPassword"
                 type="password" :disabled="profileSaving"
                 :placeholder="t('settings.profile.passwordPlaceholder')"/>
          <ErrorMessage class="field-error-message" name="newPassword"/>
        </div>

        <div class="uk-margin">
          <button type="submit" class="uk-button uk-button-primary" :disabled="profileSaving">{{ t('settings.profile.saveButton') }}</button>
          <button type="button" class="uk-button uk-button-danger" @click="handleSignOut">{{ t('settings.profile.signOutButton') }}</button>
        </div>
      </Form>
    </template>

    <template #box>
      <p v-if="boxSettingsFetching" role="status">{{ t('settings.box.loading') }}</p>
      <div v-else-if="!boxSettingsLoaded" role="alert">
        {{ t('settings.box.loadFailed') }}
        <button type="button" class="uk-button uk-button-default" @click="fetchBoxSettings">{{ t('common.reload') }}</button>
      </div>
      <Form v-else @submit="updateBoxSettings">
        <div class="uk-margin">
          <label class="uk-form-label" for="intro">{{ t('settings.box.introLabel') }}</label>
          <input v-model="updateMineBoxSettingsForm.intro" id="intro" name="intro" class="uk-input" type="text" :disabled="boxSettingsLoading">
        </div>
        <div class="uk-margin">
          <label class="uk-form-label" for="form-stacked-text">{{ t('settings.box.notifyLabel') }}</label>
          <br/>
          <label class="uk-text-small">
            <input v-model="notifyTypeEmail" name="notifyType" type="checkbox"
                   class="uk-checkbox" :disabled="boxSettingsLoading"/> {{ t('settings.box.notifyEmail') }}
          </label>
        </div>
        <div class="uk-margin">
          <label class="uk-form-label" for="form-stacked-text">{{ t('settings.box.avatarLabel') }}</label>
          <br/>
          <div uk-form-custom="target: true">
            <input ref="avatarImageUploader" name="avatar" type="file" accept="image/*"
                   @change="handleSelectAvatarImage" :disabled="boxSettingsLoading">
            <input class="uk-input uk-form-width-large" type="text" :placeholder="t('settings.box.avatarPlaceholder')" disabled>
          </div>
        </div>
        <div class="uk-margin">
          <label class="uk-form-label" for="form-stacked-text">{{ t('settings.box.backgroundLabel') }}</label>
          <br/>
          <div uk-form-custom="target: true">
            <input ref="backgroundImageUploader" name="avatar" type="file" accept="image/*"
                   @change="handleSelectBackgroundImage" :disabled="boxSettingsLoading">
            <input class="uk-input uk-form-width-large" type="text" :placeholder="t('settings.box.backgroundPlaceholder')" disabled>
          </div>
        </div>
        <div class="uk-margin">
          <button type="submit" class="uk-button uk-button-primary" :disabled="boxSettingsLoading">
            {{ boxSettingsLoading ? t('common.saving') : t('settings.box.saveButton') }}
          </button>
        </div>
      </Form>
    </template>

    <template #harassment>
      <p v-if="harassmentSettingsLoading" role="status">{{ t('settings.harassment.loading') }}</p>
      <div v-else-if="!harassmentSettingsLoaded" role="alert">
        {{ t('settings.harassment.loadFailed') }}
        <button type="button" class="uk-button uk-button-default" @click="fetchHarassmentSettings">{{ t('common.reload') }}</button>
      </div>
      <div v-else class="uk-margin">
        <Form @submit="updateHarassmentSettings">
          <div class="uk-margin">
            <label class="uk-form-label" for="form-stacked-text">{{ t('settings.harassment.limitLabel') }}</label>
            <br/>
            <label class="uk-text-small">
              <input v-model="harassmentSettingTypeRegisterOnly" name="notifyType" type="checkbox"
                     class="uk-checkbox" :disabled="harassmentSettingsSaving"/> {{ t('settings.harassment.registerOnly') }}
            </label>
          </div>
          <div class="uk-margin">
            <label class="uk-form-label">{{ t('settings.harassment.blockWordsPrefix') }}<code>,</code>{{ t('settings.harassment.blockWordsSuffix') }}</label>
            <input v-model="updateMineHarassmentSettingForm.blockWords" name="blockWords" class="uk-input" type="text" :disabled="harassmentSettingsSaving"/>
          </div>
          <div class="uk-margin">
            <button type="submit" class="uk-button uk-button-primary" :disabled="harassmentSettingsSaving">{{ t('settings.harassment.saveButton') }}</button>
          </div>
        </Form>
      </div>
    </template>

    <template #preferences>
      <div class="uk-margin">
        <label class="uk-form-label" for="settings-language">{{ t('settings.preferences.languageLabel') }}</label>
        <div class="uk-form-controls uk-margin-small-top">
          <select
              id="settings-language"
              name="language"
              class="uk-select uk-form-width-medium"
              :value="currentLanguage"
              :disabled="languageSaving"
              @change="handleLanguageChange"
          >
            <option v-for="option in LOCALE_OPTIONS" :key="option.value" :value="option.value">
              {{ option.label }}
            </option>
          </select>
        </div>
        <p class="uk-text-meta uk-margin-small-top">{{ t('settings.preferences.languageHint') }}</p>
        <div v-if="languageSaveFailed" class="uk-alert uk-alert-danger uk-text-small uk-margin-small-top" role="alert">
          {{ t('settings.preferences.languageSaveFailed') }}
          <button
              type="button"
              class="uk-button uk-button-default uk-button-small uk-margin-small-left"
              :disabled="languageSaving"
              @click="handleRetryLanguageSave"
          >
            {{ t('common.retry') }}
          </button>
        </div>
      </div>

      <div class="uk-margin">
        <label class="uk-form-label" for="settings-theme">{{ t('settings.preferences.themeLabel') }}</label>
        <div class="uk-form-controls uk-margin-small-top">
          <select
              id="settings-theme"
              name="theme"
              class="uk-select uk-form-width-medium"
              :value="currentThemePreference"
              @change="handleThemeChange"
          >
            <option v-for="option in THEME_PREFERENCES" :key="option" :value="option">
              {{ t(`theme.${option}`) }}
            </option>
          </select>
        </div>
        <p class="uk-text-meta uk-margin-small-top">{{ t('settings.preferences.themeHint') }}</p>
      </div>
    </template>

    <template #account>

      <dl class="uk-description-list uk-description-list-divider">
        <dt>
          <h2 class="uk-legend">{{ t('settings.account.exportTitle') }}</h2>
          <span class="uk-text-muted">{{ t('settings.account.exportDesc') }}</span>
          <br><br>
          <button class="uk-button uk-button-default" @click="handleExportData" :disabled="exportDataLoading">
            {{ exportDataLoading ? t('settings.account.exporting') : t('settings.account.exportButton') }}
          </button>
        </dt>
        <dt>
          <h2 class="uk-legend">{{ t('settings.account.deactivateTitle') }}</h2>
          <span class="uk-text-muted">{{ t('settings.account.deactivateDesc') }}<b>{{ t('settings.account.deactivateWarning') }}</b></span>
          <br><br>
          <button class="uk-button uk-button-danger" @click="handleDeactivateAccount">{{ t('settings.account.deactivateButton') }}</button>
        </dt>
      </dl>
    </template>
  </UkTabs>
</template>

<script setup lang="ts">
import {computed, ref, onMounted, onUnmounted} from "vue";
import {useI18n} from "vue-i18n";
import UkTabs from "@/components/UkTabs.vue";
import {api} from "@/api/client.ts";
import type {
  MineBoxSettings,
  MineProfile,
  UpdateHarassmentSettings,
  UpdateMineBoxSettingsPayload,
  UpdateProfile,
} from "@/api/api.ts";
import {Form, Field, ErrorMessage} from 'vee-validate';
import {type AppLocale, LOCALE_OPTIONS, parseLocale} from "@/i18n";
import {languageSaveFailed, retrySaveLocale, setLocalePreference} from "@/utils/locale.ts";
import {ToastSuccess} from "@/utils/notify.ts";
import {normalizeThemePreference, setThemePreference, THEME_PREFERENCES, type ThemePreference} from "@/utils/theme.ts";
import {useAppStore, useAuthStore} from "@/store";
import {useRouter} from "vue-router";
import {saveAs} from 'file-saver';

const {locale, t} = useI18n()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore();
let isUnmounted = false
onUnmounted(() => { isUnmounted = true })

const TABS = computed(() => [
  {name: 'profile', label: t('settings.tabs.profile')},
  {name: 'box', label: t('settings.tabs.box')},
  {name: 'harassment', label: t('settings.tabs.harassment')},
  {name: 'preferences', label: t('settings.tabs.preferences')},
  {name: 'account', label: t('settings.tabs.account')},
])
const currentTab = ref<string>('profile')
const handleChangeTab = (tab: string) => {
  currentTab.value = tab
}

// ===== PREFERENCES ===== //
const currentLanguage = computed(() => locale.value as AppLocale)
const languageSaving = ref<boolean>(false)
const handleLanguageChange = async (event: Event) => {
  const select = event.target as HTMLSelectElement
  const next = parseLocale(select.value)
  if (!next || languageSaving.value) return
  if (next === currentLanguage.value && !languageSaveFailed.value) return
  languageSaving.value = true
  try {
    await setLocalePreference(next, {notify: true})
  } catch {
    select.value = currentLanguage.value
  } finally {
    if (!isUnmounted) languageSaving.value = false
  }
}
const handleRetryLanguageSave = async () => {
  if (languageSaving.value) return
  languageSaving.value = true
  try {
    await retrySaveLocale({notify: true})
  } finally {
    if (!isUnmounted) languageSaving.value = false
  }
}

const currentThemePreference = computed(() => normalizeThemePreference(appStore.theme))
const handleThemeChange = (event: Event) => {
  const next = normalizeThemePreference((event.target as HTMLSelectElement).value) as ThemePreference
  setThemePreference(next)
}

// ===== PROFILE SETTINGS ===== //
const profile = ref<MineProfile>({
  name: '',
  email: '',
} as MineProfile)
const updateProfileForm = ref<UpdateProfile>({
  name: '',
  oldPassword: '',
  newPassword: '',
})
const profileLoading = ref<boolean>(true)
const profileLoaded = ref<boolean>(false)
const profileSaving = ref<boolean>(false)
const fetchProfile = () => {
  profileLoading.value = true
  profileLoaded.value = false
  return api.mine.getMineProfile().then(({data: res}) => {
    if (isUnmounted) return
    profile.value = res
    updateProfileForm.value.name = res.name
    authStore.setProfileName(res.name)
    profileLoaded.value = true
  }).catch(() => {
    // Keep the form unavailable until its existing settings can be read.
  }).finally(() => {
    profileLoading.value = false
  })
}
const updateProfile = () => {
  if (!profileLoaded.value || profileSaving.value) return
  profileSaving.value = true
  return api.mine.updateMineProfile(updateProfileForm.value).then(res => {
    if (isUnmounted) return
    ToastSuccess(res.data)
    updateProfileForm.value.oldPassword = ''
    updateProfileForm.value.newPassword = ''
    return fetchProfile()
  }).catch(() => {
    // Retain the user's input so a failed save can be retried.
  }).finally(() => {
    profileSaving.value = false
  })
}
const handleSignOut = () => {
  // The local state is cleared even if signing out on the server fails.
  return api.auth.signOut().catch(() => {
  }).finally(() => {
    authStore.signOut()
    ToastSuccess(t('settings.profile.signedOut'))
    router.push({
      name: 'home'
    })
  })
}

// ===== BOX SETTINGS ===== //
const boxSettings = ref<MineBoxSettings>({
  intro: '',
  notifyType: 'none',
  avatarURL: '',
  backgroundURL: '',
} as MineBoxSettings)
const notifyTypeEmail = ref<boolean>(false)
const updateMineBoxSettingsForm = ref<UpdateMineBoxSettingsPayload>({
  intro: '',
  notifyType: 'none',
})
const boxSettingsLoading = ref<boolean>(false)
const boxSettingsFetching = ref<boolean>(true)
const boxSettingsLoaded = ref<boolean>(false)
const avatarImageUploader = ref<HTMLInputElement | null>(null)
const backgroundImageUploader = ref<HTMLInputElement | null>(null)
const fetchBoxSettings = () => {
  boxSettingsFetching.value = true
  boxSettingsLoaded.value = false
  return api.mine.getMineBoxSettings().then(({data: res}) => {
    if (isUnmounted) return
    boxSettings.value = res
    updateMineBoxSettingsForm.value.intro = res.intro
    notifyTypeEmail.value = res.notifyType === 'email' // TODO: Find a better way to handle this
    boxSettingsLoaded.value = true
  }).catch(() => {
    // Keep the form unavailable until its existing settings can be read.
  }).finally(() => {
    boxSettingsFetching.value = false
  })
}
const updateBoxSettings = () => {
  if (!boxSettingsLoaded.value || boxSettingsLoading.value) return
  if (notifyTypeEmail.value) {
    updateMineBoxSettingsForm.value.notifyType = 'email'
  } else {
    updateMineBoxSettingsForm.value.notifyType = 'none'
  }

  boxSettingsLoading.value = true
  return api.mine.updateMineBoxSettings(updateMineBoxSettingsForm.value).then(res => {
    if (isUnmounted) return
    ToastSuccess(res.data)
    updateMineBoxSettingsForm.value.avatar = undefined
    updateMineBoxSettingsForm.value.background = undefined
    if (avatarImageUploader.value) {
      avatarImageUploader.value.value = ''
    }
    if (backgroundImageUploader.value) {
      backgroundImageUploader.value.value = ''
    }
    return fetchBoxSettings()
  }).catch(() => {
    // Retain the user's input and files so a failed save can be retried.
  }).finally(() => {
    boxSettingsLoading.value = false
  })
}
const handleSelectAvatarImage = (event: Event) => {
  const target = event.target as HTMLInputElement
  if (target.files && target.files.length > 0) {
    updateMineBoxSettingsForm.value.avatar = target.files[0]
  } else {
    updateMineBoxSettingsForm.value.avatar = undefined
  }
}
const handleSelectBackgroundImage = (event: Event) => {
  const target = event.target as HTMLInputElement
  if (target.files && target.files.length > 0) {
    updateMineBoxSettingsForm.value.background = target.files[0]
  } else {
    updateMineBoxSettingsForm.value.background = undefined
  }
}

// ===== HARASSMENT SETTINGS ===== //
const updateMineHarassmentSettingForm = ref<UpdateHarassmentSettings>({
  harassmentSettingType: 'none',
  blockWords: '',
})
const harassmentSettingTypeRegisterOnly = ref<boolean>(false)
const harassmentSettingsLoading = ref<boolean>(true)
const harassmentSettingsLoaded = ref<boolean>(false)
const harassmentSettingsSaving = ref<boolean>(false)
const fetchHarassmentSettings = () => {
  harassmentSettingsLoading.value = true
  harassmentSettingsLoaded.value = false
  return api.mine.getMineHarassmentSettings().then(({data: res}) => {
    if (isUnmounted) return
    harassmentSettingTypeRegisterOnly.value = res.harassmentSettingType === 'register_only'
    updateMineHarassmentSettingForm.value.harassmentSettingType = res.harassmentSettingType
    updateMineHarassmentSettingForm.value.blockWords = res.blockWords
    harassmentSettingsLoaded.value = true
  }).catch(() => {
    // Keep the form unavailable until its existing settings can be read.
  }).finally(() => {
    harassmentSettingsLoading.value = false
  })
}
const updateHarassmentSettings = () => {
  if (!harassmentSettingsLoaded.value || harassmentSettingsSaving.value) return
  if (harassmentSettingTypeRegisterOnly.value) {
    updateMineHarassmentSettingForm.value.harassmentSettingType = 'register_only'
  } else {
    updateMineHarassmentSettingForm.value.harassmentSettingType = 'none'
  }

  harassmentSettingsSaving.value = true
  return api.mine.updateMineHarassmentSettings(updateMineHarassmentSettingForm.value).then(res => {
    if (isUnmounted) return
    ToastSuccess(res.data)
    return fetchHarassmentSettings()
  }).catch(() => {
    // Retain the user's input so a failed save can be retried.
  }).finally(() => {
    harassmentSettingsSaving.value = false
  })
}

const exportDataLoading = ref<boolean>(false)
const handleExportData = () => {
  exportDataLoading.value = true
  api.mine.exportMineData({format: 'blob'}).then(res => {
    saveAs(res.data)
  }).finally(() => {
    exportDataLoading.value = false
  })
}

const handleDeactivateAccount = () => {
  router.push({
    name: 'deactivate-account'
  })
}

onMounted(() => {
  fetchProfile()
  fetchBoxSettings()
  fetchHarassmentSettings()
})
</script>

<style scoped>

</style>
