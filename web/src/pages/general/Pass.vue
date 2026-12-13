<template>
  <div class="uk-card uk-card-default uk-card-body">
    <div class="pass-layout">
      <div>
        <h2>{{ t('pass.title') }}</h2>
        <p>{{ t('pass.story1') }}</p>
        <p>{{ t('pass.story2') }}</p>
      </div>

      <section class="pass-card uk-tile uk-tile-muted uk-border-rounded">
        <div class="pass-header uk-flex uk-flex-middle uk-flex-between uk-flex-wrap">
          <h3 class="pass-title uk-flex uk-flex-middle uk-margin-remove">
            <span>NekoPass</span>
            <img class="pass-badge" :src="nekoPassBadge" alt="" aria-hidden="true" width="28" height="28">
          </h3>
          <div v-if="prices.length > 1" class="pass-period uk-button-group">
            <button v-for="price in prices" :key="price.period" type="button" class="uk-button uk-button-small"
                    :class="price.period === passPrice?.period ? 'uk-button-primary' : 'uk-button-default'"
                    :aria-pressed="price.period === passPrice?.period" :disabled="checkoutLoading"
                    @click="selectedPeriod = price.period">
              {{ periodLabels[price.period].tab }}
            </button>
          </div>
        </div>

        <div v-if="passPrice" class="uk-margin-small-top">
          <span class="uk-heading-small uk-text-bold">{{ formatPrice(passPrice.priceCents, passPrice.currency) }}</span>
          <span class="uk-text-meta uk-margin-small-left">/ {{ periodLabels[passPrice.period].unit }}</span>
        </div>
        <p v-if="passUnavailable" class="uk-text-meta uk-margin-small-top">
          {{ t('pass.unavailableNotice') }}
        </p>

        <hr>
        <ul class="uk-list">
          <li v-for="benefit in benefits" :key="benefit" class="uk-flex">
            <span class="uk-flex-none uk-text-primary uk-margin-small-right" uk-icon="check"></span>
            <span>{{ benefit }}</span>
          </li>
        </ul>

        <div v-if="route.query.checkout === 'returned'" class="uk-alert-success" uk-alert role="status">
          <p>
            {{ t('pass.checkoutReturned') }}
            <RouterLink v-if="authStore.isSignedIn" :to="{name: 'profile', params: {domain: authStore.profile.domain}}">
              {{ t('pass.viewMyBox') }}
            </RouterLink>
          </p>
        </div>

        <div class="uk-margin-top">
          <template v-if="passPrice?.enabled">
            <button v-if="authStore.isSignedIn" type="button" class="uk-button uk-button-primary uk-width-1-1"
                    :disabled="checkoutLoading" @click="openCheckout">
              <span v-if="checkoutLoading" class="uk-margin-small-right" uk-spinner="ratio: 0.6"></span>
              {{ checkoutLoading ? t('pass.openingCheckout') : t('pass.subscribeButton') }}
            </button>
            <RouterLink v-else class="uk-button uk-button-primary uk-width-1-1" :to="{name: 'sign-in', query: {to: '/pass'}}">
              {{ t('pass.signInToSubscribe') }}
            </RouterLink>
            <p class="uk-text-meta uk-text-center uk-margin-small-top">
              <span uk-icon="icon: lock; ratio: 0.8"></span> {{ t('pass.poweredByCreem') }}
            </p>
          </template>
          <button v-else-if="passUnavailable" type="button" class="uk-button uk-button-default uk-width-1-1" disabled>
            {{ t('pass.comingSoon') }}
          </button>
          <p v-else-if="passFailed" class="uk-text-meta uk-text-center uk-margin-remove">
            {{ t('pass.loadFailed') }}
          </p>
          <div v-else class="uk-text-center uk-text-muted" role="status">
            <span uk-spinner="ratio: 0.6"></span>
            <span class="uk-margin-small-left">{{ t('pass.loadingEntry') }}</span>
          </div>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import {computed, onBeforeUnmount, onMounted, ref} from 'vue'
import {useI18n} from 'vue-i18n'
import {useRoute} from 'vue-router'
import type {SubscriptionPlan, SubscriptionPrice} from '@/api/api.ts'
import {api} from '@/api/client.ts'
import nekoPassBadge from '@/assets/neko-pass-badge.svg'
import {useAuthStore} from '@/store'

type Period = SubscriptionPrice['period']

const PASS_CODE = 'neko_pass'

const {locale, t} = useI18n()
const authStore = useAuthStore()
const route = useRoute()
const pass = ref<SubscriptionPlan>()
const passFailed = ref(false)
const checkoutLoading = ref(false)
const checkout = new AbortController()
onBeforeUnmount(() => checkout.abort())
const selectedPeriod = ref<Period>()
const prices = computed(() => pass.value?.prices ?? [])
const passPrice = computed(() => prices.value.find(price => price.period === selectedPeriod.value) ?? prices.value[0])
// True once the plan is loaded but the selected period cannot be purchased yet (Creem not ready or plan not purchasable).
const passUnavailable = computed(() => !!pass.value && !passPrice.value?.enabled)

const periodLabels = computed<Record<Period, {tab: string, unit: string}>>(() => ({
  month: {tab: t('pass.monthTab'), unit: t('pass.monthUnit')},
  year: {tab: t('pass.yearTab'), unit: t('pass.yearUnit')},
}))

const benefits = computed(() => [
  t('pass.benefits.badge'),
  t('pass.benefits.multiImage'),
  t('pass.benefits.more'),
])

function formatPrice(cents: number, currency: string) {
  return new Intl.NumberFormat(locale.value, {
    style: 'currency', currency, minimumFractionDigits: 0, maximumFractionDigits: 2,
  }).format(cents / 100)
}

onMounted(() => {
  void api.subscription.getSubscriptionPlan(PASS_CODE, {silent: true})
    .then(res => { pass.value = res.data })
    .catch(() => { passFailed.value = true })
})

async function openCheckout() {
  if (checkoutLoading.value || !passPrice.value?.enabled || !authStore.isSignedIn) return
  const {period} = passPrice.value
  const sessionID = authStore.sessionID
  checkoutLoading.value = true
  try {
    const {data} = await api.subscription.createSubscriptionCheckout(
      {code: PASS_CODE, period}, {timeout: 25000, signal: checkout.signal},
    )
    if (checkout.signal.aborted || route.name !== 'pass' || authStore.sessionID !== sessionID ||
        !authStore.isSignedIn || passPrice.value?.period !== period) {
      checkoutLoading.value = false
      return
    }
    window.location.assign(data.url)
  } catch {
    // The API interceptor displays checkout errors.
    checkoutLoading.value = false
  }
}
</script>

<style scoped>
.pass-layout {
  display: grid;
  align-items: start;
  gap: 28px;
}

.pass-card {
  padding: 30px;
}

.pass-header {
  gap: 8px 12px;
}

.pass-title {
  gap: 8px;
}

.pass-badge {
  flex: none;
  display: block;
}

.pass-period .uk-button {
  padding: 0 10px;
}

@media (min-width: 640px) {
  .pass-layout {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.4fr);
    gap: 32px;
  }
}
</style>
