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
                    @click="selectPeriod(price.period)">
              {{ periodLabels[price.period].tab }}
            </button>
          </div>
        </div>

        <div v-if="passPrice" class="uk-margin-small-top">
          <div class="pass-price uk-flex uk-flex-wrap">
            <span class="uk-heading-small uk-text-bold uk-margin-remove pass-price-amount">
              {{ formatPrice(passPrice.priceCents * selectedUnits, passPrice.currency) }}
            </span>
            <span class="uk-text-meta">/ {{ priceUnitLabel }}</span>
          </div>

          <div v-if="passPrice.period === 'month' && maxUnits > 1" class="pass-duration uk-flex uk-flex-middle uk-flex-between">
            <span class="uk-text-meta">{{ t('pass.durationLabel') }}</span>
            <div class="pass-stepper" role="group" :aria-label="t('pass.durationLabel')">
              <button type="button" class="pass-stepper-btn" :aria-label="t('pass.decreaseDuration')"
                      :disabled="checkoutLoading || selectedUnits <= 1" @click="changeUnits(-1)">
                <span aria-hidden="true">−</span>
              </button>
              <span class="pass-stepper-value" aria-live="polite">{{ durationText }}</span>
              <button type="button" class="pass-stepper-btn" :aria-label="t('pass.increaseDuration')"
                      :disabled="checkoutLoading || selectedUnits >= maxUnits" @click="changeUnits(1)">
                <span aria-hidden="true">+</span>
              </button>
            </div>
          </div>

          <p v-if="showYearlyTip && yearlyPrice"
             class="pass-yearly-tip uk-text-meta uk-margin-small-top uk-margin-remove-bottom">
            <span>{{ t('pass.yearlyBetterValue', {price: formatPrice(yearlyPrice.priceCents, yearlyPrice.currency)}) }}</span>
            <button type="button" class="pass-yearly-switch uk-link"
                    :disabled="checkoutLoading" @click="selectPeriod('year')">
              {{ t('pass.switchToYearly') }}
            </button>
          </p>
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

        <p v-if="authStore.isSignedIn" class="pass-orders-entry uk-text-center uk-text-meta uk-margin-remove-bottom">
          <RouterLink class="uk-link-text" :to="{name: 'pass-orders'}">
            {{ t('pass.orders.title') }}
          </RouterLink>
        </p>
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
const DEFAULT_MAX_UNITS: Record<Period, number> = {month: 12, year: 1}

const {locale, t} = useI18n()
const authStore = useAuthStore()
const route = useRoute()
const pass = ref<SubscriptionPlan>()
const passFailed = ref(false)
const checkoutLoading = ref(false)
const checkout = new AbortController()
onBeforeUnmount(() => checkout.abort())
const selectedPeriod = ref<Period>()
const selectedUnits = ref(1)
const prices = computed(() => pass.value?.prices ?? [])
const passPrice = computed(() => prices.value.find(price => price.period === selectedPeriod.value) ?? prices.value[0])
const yearlyPrice = computed(() => prices.value.find(price => price.period === 'year'))
const maxUnits = computed(() => {
  if (!passPrice.value) return 1
  return passPrice.value.maxUnits > 0 ? passPrice.value.maxUnits : DEFAULT_MAX_UNITS[passPrice.value.period]
})
// True once the plan is loaded but the selected period cannot be purchased yet (Creem not ready or plan not purchasable).
const passUnavailable = computed(() => !!pass.value && !passPrice.value?.enabled)

const periodLabels = computed<Record<Period, {tab: string, unit: string}>>(() => ({
  month: {tab: t('pass.monthTab'), unit: t('pass.monthUnit')},
  year: {tab: t('pass.yearTab'), unit: t('pass.yearUnit')},
}))

const durationText = computed(() => {
  if (!passPrice.value) return ''
  return t('pass.monthDuration', {count: selectedUnits.value}, selectedUnits.value)
})

const priceUnitLabel = computed(() => {
  if (!passPrice.value) return ''
  return selectedUnits.value > 1 ? durationText.value : periodLabels.value[passPrice.value.period].unit
})

const showYearlyTip = computed(() => {
  if (!passPrice.value || passPrice.value.period !== 'month' || !yearlyPrice.value) return false
  if (yearlyPrice.value.currency !== passPrice.value.currency) return false
  if (passPrice.value.enabled && !yearlyPrice.value.enabled) return false
  return passPrice.value.priceCents * selectedUnits.value >= yearlyPrice.value.priceCents
})

function selectPeriod(period: Period) {
  if (passPrice.value?.period === period) return
  selectedPeriod.value = period
  selectedUnits.value = 1
}

function changeUnits(delta: number) {
  selectedUnits.value = Math.min(maxUnits.value, Math.max(1, selectedUnits.value + delta))
}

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

async function syncLatestPendingOrder() {
  if (!authStore.isSignedIn) return

  try {
    const {data} = await api.subscription.listSubscriptionOrders({silent: true, signal: checkout.signal})
    if (checkout.signal.aborted || !authStore.isSignedIn) return

    const latest = data.orders[0]
    if (latest?.status === 'pending') {
      await api.subscription.syncSubscriptionOrder(latest.id, {silent: true, signal: checkout.signal})
    }
  } catch {
    // Best-effort sync on checkout return; webhook and the orders page still reconcile status.
  }
}

onMounted(() => {
  void api.subscription.getSubscriptionPlan(PASS_CODE, {silent: true})
    .then(res => { pass.value = res.data })
    .catch(() => { passFailed.value = true })

  if (authStore.isSignedIn && route.query.checkout === 'returned') {
    void syncLatestPendingOrder()
  }
})

async function openCheckout() {
  if (checkoutLoading.value || !passPrice.value?.enabled || !authStore.isSignedIn) return
  const {period} = passPrice.value
  const units = selectedUnits.value
  const sessionID = authStore.sessionID
  checkoutLoading.value = true
  try {
    const {data} = await api.subscription.createSubscriptionCheckout(
      {code: PASS_CODE, period, units}, {timeout: 25000, signal: checkout.signal},
    )
    if (checkout.signal.aborted || route.name !== 'pass' || authStore.sessionID !== sessionID ||
        !authStore.isSignedIn || passPrice.value?.period !== period || selectedUnits.value !== units) {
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

.pass-price {
  align-items: baseline;
  column-gap: 10px;
  row-gap: 4px;
}

.pass-price-amount {
  font-variant-numeric: tabular-nums;
}

.pass-duration {
  margin-top: 14px;
  gap: 12px;
}

.pass-stepper {
  display: inline-flex;
  align-items: center;
  height: 30px;
  border: 1px solid #e5e5e5;
  box-sizing: border-box;
}

.pass-stepper-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 30px;
  height: 100%;
  padding: 0;
  border: 0;
  background: transparent;
  color: #333;
  font-size: 1rem;
  line-height: 1;
  cursor: pointer;
}

.pass-stepper-btn:hover:not(:disabled) {
  background-color: rgba(0, 0, 0, 0.04);
}

.pass-stepper-btn:disabled {
  color: #b8b8b8;
  cursor: not-allowed;
}

.pass-stepper-value {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 72px;
  height: 100%;
  padding: 0 10px;
  border-left: 1px solid #e5e5e5;
  border-right: 1px solid #e5e5e5;
  color: #333;
  font-size: 0.875rem;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.pass-yearly-tip {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  column-gap: 8px;
  row-gap: 2px;
}

.pass-yearly-switch {
  border: 0;
  padding: 0;
  background: transparent;
  font: inherit;
  cursor: pointer;
}

.pass-yearly-switch:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.pass-orders-entry {
  margin-top: 12px;
}

@media (min-width: 640px) {
  .pass-layout {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.4fr);
    gap: 32px;
  }
}
</style>
