<template>
  <div class="uk-card uk-card-default uk-text-center">
    <div class="profile-background uk-flex uk-flex-center uk-flex-middle uk-background-cover uk-light"
         :style="{backgroundImage: `url(${props.background})`}">
      <div class="uk-card-body uk-width-1-1 uk-text-break">
        <div class="profile-avatar">
          <img alt="avatar" class="profile-avatar-image uk-border-circle uk-box-shadow-large" :src="props.avatar" width="100" height="100"/>
          <img v-if="props.showPassBadge" class="pass-badge" :src="nekoPassBadge"
               :alt="t('profile.passBadge')" :title="t('profile.passBadge')" width="30" height="30"/>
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
import nekoPassBadge from '@/assets/neko-pass-badge.svg';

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
.profile-avatar-image {
  display: block;
  width: 100px;
  height: 100px;
  object-fit: cover;
}
.pass-badge {
  position: absolute;
  right: 0;
  bottom: 0;
}
</style>
