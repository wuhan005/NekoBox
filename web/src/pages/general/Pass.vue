<template>
  <div class="pass-page">
    <div v-if="checkoutReturnState !== 'idle'" class="uk-alert pass-checkout-alert"
         :class="checkoutAlertClass" role="status" aria-live="polite">
      <button v-if="checkoutReturnState !== 'checking'" type="button" class="uk-alert-close" uk-close
              :aria-label="t('common.closeAlert')" @click="dismissCheckoutBanner"></button>

      <template v-if="checkoutReturnState === 'checking'">
        <h3 class="pass-checkout-title">
          <span class="uk-margin-small-right" uk-spinner="ratio: 0.7"></span>
          <span>{{ t('pass.checkoutResult.checkingTitle') }}</span>
        </h3>
        <p class="uk-margin-small-top uk-margin-remove-bottom">{{ t('pass.checkoutResult.checkingDesc') }}</p>
      </template>

      <template v-else-if="checkoutReturnState === 'paid' && confirmedOrder">
        <h3 class="pass-checkout-title">
          <span>{{ isConfirmedOrderRenewal ? t('pass.checkoutResult.renewedTitle') : t('pass.checkoutResult.paidTitle') }}</span>
          <img class="pass-checkout-badge" :src="nekoPassBadge" alt="" aria-hidden="true" width="24" height="24">
        </h3>
        <p class="uk-margin-small-top uk-margin-remove-bottom">
          {{ isConfirmedOrderRenewal ? t('pass.checkoutResult.renewedDesc', {duration: confirmedOrderDuration}) : t('pass.checkoutResult.paidDesc', {duration: confirmedOrderDuration}) }}
        </p>
        <p v-if="confirmedOrderValidity" class="pass-checkout-validity">
          {{ confirmedOrderValidity }}
        </p>
        <div v-if="authStore.isSignedIn" class="pass-checkout-actions">
          <RouterLink class="uk-button uk-button-primary uk-button-small"
                      :to="{name: 'profile', params: {domain: authStore.profile.domain}}">
            {{ t('pass.viewMyBox') }}
          </RouterLink>
          <RouterLink class="uk-button uk-button-default uk-button-small"
                      :to="{name: 'pass-orders'}">
            {{ t('pass.checkoutResult.viewOrders') }}
          </RouterLink>
        </div>
      </template>

      <template v-else-if="checkoutReturnState === 'unpaid' && confirmedOrder">
        <h3 class="pass-checkout-title">
          {{ confirmedOrder.status === 'refunded' ? t('pass.checkoutResult.refundedTitle') : t('pass.checkoutResult.unpaidTitle') }}
        </h3>
        <p class="uk-margin-small-top uk-margin-remove-bottom">
          {{ t('pass.checkoutResult.unpaidDesc', {status: t(`pass.orders.status.${confirmedOrder.status}`)}) }}
        </p>
        <div v-if="authStore.isSignedIn" class="pass-checkout-actions">
          <RouterLink class="uk-button uk-button-default uk-button-small"
                      :to="{name: 'pass-orders'}">
            {{ t('pass.checkoutResult.viewOrders') }}
          </RouterLink>
        </div>
      </template>

      <template v-else>
        <h3 class="pass-checkout-title">{{ t('pass.checkoutResult.pendingTitle') }}</h3>
        <p class="uk-margin-small-top uk-margin-remove-bottom">
          {{ t('pass.checkoutReturned') }}
          <span v-if="authStore.isSignedIn"> {{ t('pass.checkoutResult.pendingHint') }}</span>
        </p>
        <div v-if="authStore.isSignedIn" class="pass-checkout-actions">
          <button type="button" class="uk-button uk-button-primary uk-button-small" @click="recheckCheckoutReturn">
            {{ t('pass.checkoutResult.checkAgain') }}
          </button>
          <RouterLink class="uk-button uk-button-default uk-button-small"
                      :to="{name: 'profile', params: {domain: authStore.profile.domain}}">
            {{ t('pass.viewMyBox') }}
          </RouterLink>
          <RouterLink class="uk-button uk-button-default uk-button-small"
                      :to="{name: 'pass-orders'}">
            {{ t('pass.checkoutResult.viewOrders') }}
          </RouterLink>
        </div>
      </template>
    </div>

    <div class="uk-card uk-card-default uk-card-body">
      <div class="pass-layout">
        <div>
          <h2>{{ t('pass.title') }}</h2>
          <p>{{ t('pass.story1') }}</p>
          <p>{{ activeMembership ? t('pass.story2Active') : t('pass.story2') }}</p>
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

          <div v-if="activeMembership" class="pass-membership">
            <div class="pass-membership-header">
              <span class="pass-membership-plan">NekoPass</span>
              <span class="pass-membership-status">{{ t('pass.activeStatus') }}</span>
            </div>
            <div class="pass-membership-expiry uk-text-meta">
              {{ t('pass.activeUntil', {date: formatOrderTime(activeMembership.endsAt)}) }}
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
              <span class="uk-text-meta">{{ durationControlLabel }}</span>
              <div class="pass-stepper" role="group" :aria-label="durationControlLabel">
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

          <div class="uk-margin-top">
            <template v-if="passPrice?.enabled">
              <button v-if="authStore.isSignedIn" type="button" class="uk-button uk-button-primary uk-width-1-1"
                      :disabled="checkoutLoading" @click="openCheckout">
                <span v-if="checkoutLoading" class="uk-margin-small-right" uk-spinner="ratio: 0.6"></span>
                {{ checkoutLoading ? t('pass.openingCheckout') : (activeMembership ? t('pass.renewButton') : t('pass.subscribeButton')) }}
              </button>
              <RouterLink v-else class="uk-button uk-button-primary uk-width-1-1" :to="{name: 'sign-in', query: {to: '/pass'}}">
                {{ t('pass.signInToSubscribe') }}
              </RouterLink>
              <p v-if="activeMembership" class="pass-renew-hint uk-text-center uk-text-meta uk-margin-remove-bottom">
                {{ t('pass.renewExtendHint', {date: formatOrderTime(activeMembership.endsAt)}) }}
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

          <p v-if="authStore.isSignedIn" class="pass-orders-entry uk-text-center uk-text-meta uk-margin-remove-bottom">
            <RouterLink class="uk-link-text" :to="{name: 'pass-orders'}">
              {{ t('pass.orders.title') }}
            </RouterLink>
          </p>
        </section>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import dayjs from 'dayjs'
import {computed, onBeforeUnmount, onMounted, ref, watch} from 'vue'
import {useI18n} from 'vue-i18n'
import {useRoute, useRouter} from 'vue-router'
import type {SubscriptionOrder, SubscriptionPlan, SubscriptionPrice} from '@/api/api.ts'
import {api} from '@/api/client.ts'
import nekoPassBadge from '@/assets/neko-pass-badge.svg'
import {useAuthStore} from '@/store'

type Period = SubscriptionPrice['period']
type CheckoutReturnState = 'idle' | 'checking' | 'paid' | 'pending' | 'unpaid'

const PASS_CODE = 'neko_pass'
const DEFAULT_MAX_UNITS: Record<Period, number> = {month: 12, year: 1}
const CHECKOUT_POLL_MAX_RETRIES = 3
const CHECKOUT_POLL_INTERVAL_MS = 1500

const {locale, t} = useI18n()
const authStore = useAuthStore()
const route = useRoute()
const router = useRouter()
const pass = ref<SubscriptionPlan>()
const passFailed = ref(false)
const checkoutLoading = ref(false)
const checkout = new AbortController()
let reconcileController: AbortController | undefined

const checkoutReturnState = ref<CheckoutReturnState>('idle')
const confirmedOrder = ref<SubscriptionOrder>()
const dismissedReturnBanner = ref(false)

function cancelReconcile() {
  reconcileController?.abort()
  reconcileController = undefined
}

onBeforeUnmount(() => {
  checkout.abort()
  cancelReconcile()
})

const selectedPeriod = ref<Period>()
const selectedUnits = ref(1)
const prices = computed(() => pass.value?.prices ?? [])
const activeMembership = computed(() => authStore.isSignedIn ? pass.value?.membership : undefined)
const durationControlLabel = computed(() => activeMembership.value ? t('pass.renewDurationLabel') : t('pass.durationLabel'))
const passPrice = computed(() => prices.value.find(price => price.period === selectedPeriod.value) ?? prices.value[0])
const yearlyPrice = computed(() => prices.value.find(price => price.period === 'year'))
const maxUnits = computed(() => {
  if (!passPrice.value) return 1
  return passPrice.value.maxUnits > 0 ? passPrice.value.maxUnits : DEFAULT_MAX_UNITS[passPrice.value.period]
})
// True once the plan is loaded but the selected period cannot be purchased yet (Creem not ready or plan not purchasable).
const passUnavailable = computed(() => !!pass.value && !passPrice.value?.enabled)

function singleQueryValue(value: unknown): string {
  if (typeof value === 'string') return value
  if (Array.isArray(value) && typeof value[0] === 'string') return value[0]
  return ''
}

const isCheckoutReturned = computed(() => {
  const value = singleQueryValue(route.query.checkout)
  return value === 'returned' || value.startsWith('returned?')
})

const returnedOrderID = computed(() => {
  const direct = singleQueryValue(route.query.request_id) || singleQueryValue(route.query.order)
  if (direct) return direct
  const checkoutVal = singleQueryValue(route.query.checkout)
  const embeddedQueryIndex = checkoutVal.indexOf('?')
  if (embeddedQueryIndex !== -1) {
    const embedded = new URLSearchParams(checkoutVal.slice(embeddedQueryIndex + 1))
    return embedded.get('request_id') ?? embedded.get('order') ?? ''
  }
  return ''
})

const confirmedOrderDuration = computed(() => {
  const order = confirmedOrder.value
  if (!order) return ''
  if (order.period === 'year') {
    return t('pass.yearDuration', {count: order.units}, order.units)
  }
  return t('pass.monthDuration', {count: order.units}, order.units)
})

const confirmedOrderValidity = computed(() => {
  const order = confirmedOrder.value
  if (!order?.startsAt || !order?.endsAt) return ''
  return t('pass.orders.validityPeriod', {
    start: formatOrderTime(order.startsAt),
    end: formatOrderTime(order.endsAt),
  })
})

const isConfirmedOrderRenewal = computed(() => {
  const order = confirmedOrder.value
  if (!order?.startsAt || !order?.paidAt) return false
  return dayjs(order.startsAt).isAfter(dayjs(order.paidAt))
})

const checkoutAlertClass = computed(() => {
  switch (checkoutReturnState.value) {
    case 'paid':
      return 'uk-alert-success'
    case 'unpaid':
      return 'uk-alert-warning'
    default:
      return 'uk-alert-primary'
  }
})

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

function formatOrderTime(timestamp: string) {
  return dayjs(timestamp).format('YYYY-MM-DD HH:mm')
}

function waitWithAbort(ms: number, signal: AbortSignal): Promise<boolean> {
  if (signal.aborted) return Promise.resolve(false)
  return new Promise(resolve => {
    const onAbort = () => {
      clearTimeout(timer)
      resolve(false)
    }
    const timer = window.setTimeout(() => {
      signal.removeEventListener('abort', onAbort)
      resolve(true)
    }, ms)
    signal.addEventListener('abort', onAbort, {once: true})
  })
}

async function syncOrderUntilSettled(orderID: string, signal: AbortSignal): Promise<SubscriptionOrder | undefined> {
  for (let attempt = 0; attempt <= CHECKOUT_POLL_MAX_RETRIES; attempt++) {
    if (attempt > 0) {
      const shouldContinue = await waitWithAbort(CHECKOUT_POLL_INTERVAL_MS, signal)
      if (!shouldContinue || !authStore.isSignedIn) return undefined
    }

    const {data} = await api.subscription.syncSubscriptionOrder(orderID, {silent: true, signal})
    if (signal.aborted || !authStore.isSignedIn) return undefined

    if (data.status !== 'pending' || attempt === CHECKOUT_POLL_MAX_RETRIES) {
      return data
    }
  }
  return undefined
}

let planLoadSeq = 0

async function loadPassPlan(refresh = false) {
  const seq = ++planLoadSeq
  try {
    const {data} = await api.subscription.getSubscriptionPlan(PASS_CODE, {silent: true, signal: checkout.signal})
    if (checkout.signal.aborted || seq !== planLoadSeq) return
    pass.value = data
    passFailed.value = false
  } catch {
    if (!checkout.signal.aborted && seq === planLoadSeq && !refresh) {
      passFailed.value = true
    }
  }
}

function applyOrderResult(order: SubscriptionOrder) {
  confirmedOrder.value = order
  if (order.status === 'paid') {
    checkoutReturnState.value = 'paid'
    void loadPassPlan(true)
  } else if (order.status === 'pending') {
    checkoutReturnState.value = 'pending'
  } else {
    checkoutReturnState.value = 'unpaid'
  }
}

async function reconcileCheckoutReturn() {
  cancelReconcile()

  if (!isCheckoutReturned.value || dismissedReturnBanner.value) {
    checkoutReturnState.value = 'idle'
    confirmedOrder.value = undefined
    return
  }

  if (!authStore.isSignedIn) {
    confirmedOrder.value = undefined
    checkoutReturnState.value = 'pending'
    return
  }

  const controller = new AbortController()
  reconcileController = controller
  const {signal} = controller

  checkoutReturnState.value = 'checking'
  confirmedOrder.value = undefined

  try {
    if (returnedOrderID.value) {
      const synced = await syncOrderUntilSettled(returnedOrderID.value, signal)
      if (signal.aborted || !authStore.isSignedIn) return
      if (synced) {
        applyOrderResult(synced)
      } else {
        checkoutReturnState.value = 'pending'
      }
      return
    }

    const {data} = await api.subscription.listSubscriptionOrders({silent: true, signal})
    if (signal.aborted || !authStore.isSignedIn) return

    const latest = data.orders[0]
    if (!latest) {
      checkoutReturnState.value = 'pending'
      return
    }

    if (latest.status !== 'pending') {
      applyOrderResult(latest)
      return
    }

    const synced = await syncOrderUntilSettled(latest.id, signal)
    if (signal.aborted || !authStore.isSignedIn) return
    if (synced) {
      applyOrderResult(synced)
    } else {
      checkoutReturnState.value = 'pending'
    }
  } catch {
    // Best-effort sync on checkout return; webhook and the orders page still reconcile status.
    if (!signal.aborted && authStore.isSignedIn) {
      checkoutReturnState.value = 'pending'
    }
  } finally {
    if (reconcileController === controller) {
      reconcileController = undefined
    }
  }
}

function recheckCheckoutReturn() {
  dismissedReturnBanner.value = false
  void reconcileCheckoutReturn()
}

function dismissCheckoutBanner() {
  dismissedReturnBanner.value = true
  cancelReconcile()
  checkoutReturnState.value = 'idle'
  confirmedOrder.value = undefined
  if (isCheckoutReturned.value) {
    void router.replace({name: 'pass'})
  }
}

watch(
  [isCheckoutReturned, returnedOrderID, () => authStore.isSignedIn],
  ([returned]) => {
    if (!returned) {
      dismissedReturnBanner.value = false
      cancelReconcile()
      checkoutReturnState.value = 'idle'
      confirmedOrder.value = undefined
      return
    }

    if (dismissedReturnBanner.value) return
    void reconcileCheckoutReturn()
  },
  {immediate: true},
)

onMounted(() => {
  void loadPassPlan()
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
.pass-checkout-alert {
  padding: 20px 36px 20px 20px;
}

.pass-checkout-title {
  margin: 0;
  font-size: 1.15rem;
  font-weight: 600;
  line-height: 1.4;
  color: inherit;
}

.pass-checkout-badge {
  display: inline-block;
  vertical-align: -4px;
  margin-left: 4px;
}

.pass-checkout-validity {
  margin: 4px 0 0;
  font-variant-numeric: tabular-nums;
}

.pass-checkout-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  margin-top: 14px;
}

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

.pass-membership {
  margin-top: 14px;
  padding: 10px 12px;
  background-color: #fff;
  border: 1px solid #e5e5e5;
}

.pass-membership-header {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.pass-membership-plan {
  font-size: 0.875rem;
  font-weight: 500;
  color: #333;
}

.pass-membership-status {
  display: inline-flex;
  align-items: center;
  padding: 1px 8px;
  border-radius: 999px;
  font-size: 0.75rem;
  line-height: 1.5;
  white-space: nowrap;
  background-color: rgba(50, 210, 150, 0.16);
  color: #1f8a5b;
}

.pass-membership-expiry {
  margin-top: 2px;
  font-variant-numeric: tabular-nums;
}

.pass-renew-hint {
  margin-top: 8px;
  font-variant-numeric: tabular-nums;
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
