<template>
  <div class="uk-card uk-card-default uk-text-center">
    <div class="profile-background uk-flex uk-flex-center uk-flex-middle uk-background-cover uk-light"
         :style="{backgroundImage: `url(${props.background})`}">
      <div class="uk-card-body uk-width-1-1 uk-text-break">
        <div class="profile-avatar">
          <img alt="avatar" class="uk-border-circle uk-box-shadow-large" :src="props.avatar" width="100" height="100"/>
          <span v-if="props.showPassBadge" class="pass-badge" role="img" :aria-label="t('profile.passBadge')" :title="t('profile.passBadge')">
            <svg aria-hidden="true" width="16" height="16" viewBox="0 0 24 24" fill="none"
                 stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M3 13V5a1 1 0 0 1 1.7-.7l4 4a11 11 0 0 1 6.6 0l4-4A1 1 0 0 1 21 5v8a9 8 0 0 1-18 0Z"/>
              <path d="M8 13h.01m7.99 0h.01M11 17h2l-1 1Z"/>
            </svg>
          </span>
        </div>
        <h3>
          <Skeleton>{{ props.name }}</Skeleton>
        </h3>
        <p>
          <Skeleton>{{ props.intro }}</Skeleton>
        </p>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import {useI18n} from 'vue-i18n';
import {Skeleton} from 'vue-loading-skeleton';

const {t} = useI18n()
const props = defineProps({
  name: String,
  intro: String,
  avatar: String,
  background: String,
  showPassBadge: Boolean,
})
</script>

<style scoped>
.profile-background {
  min-height: 300px;
}
.uk-card-body {
  min-width: 0;
}
.profile-avatar {
  display: inline-block;
  position: relative;
}
.profile-avatar img {
  display: block;
  width: 100px;
  height: 100px;
  object-fit: cover;
}
.pass-badge {
  position: absolute;
  right: 0;
  bottom: 0;
  display: grid;
  place-items: center;
  box-sizing: border-box;
  width: 30px;
  height: 30px;
  border: 2px solid #fff;
  border-radius: 50%;
  background: #5b3fc5;
  color: #fff;
}
:global(html[data-theme="dark"] .pass-badge) {
  border-color: #24242c;
  background: #c7b7ff;
  color: #2b1b60;
}
</style>
