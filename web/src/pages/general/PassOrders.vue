<template>
  <div class="uk-card uk-card-default uk-card-body">
    <div class="orders-header uk-flex uk-flex-middle uk-flex-between uk-flex-wrap">
      <h2 class="uk-margin-remove">{{ t('pass.orders.title') }}</h2>
      <RouterLink class="uk-button uk-button-default uk-button-small" :to="{name: 'pass'}">
        {{ t('pass.orders.backToPass') }}
      </RouterLink>
    </div>

    <hr>

    <div v-if="loading" class="orders-state uk-text-muted" role="status">
      <span uk-spinner="ratio: 0.6"></span>
      <span class="uk-margin-small-left">{{ t('pass.orders.loading') }}</span>
    </div>

    <div v-else-if="loadFailed" class="orders-state" role="alert">
      <p class="uk-text-muted uk-margin-small-bottom">{{ t('pass.orders.loadFailed') }}</p>
      <button type="button" class="uk-button uk-button-default uk-button-small" @click="loadOrders()">
        {{ t('common.reload') }}
      </button>
    </div>

    <div v-else-if="orders.length === 0" class="orders-state">
      <p class="uk-text-muted uk-margin-remove">{{ t('pass.orders.empty') }}</p>
    </div>

    <ul v-else class="pass-orders uk-list uk-margin-remove">
      <li v-for="order in orders" :key="order.id" class="pass-order-item">
        <div class="pass-order-main">
          <div class="pass-order-heading">
            <span class="pass-order-plan">NekoPass · {{ formatOrderDuration(order) }}</span>
            <span class="pass-order-status" :class="`pass-order-status-${order.status}`">
              {{ t(`pass.orders.status.${order.status}`) }}
            </span>
          </div>
          <div v-if="order.startsAt && order.endsAt" class="pass-order-validity">
            {{ t('pass.orders.validityPeriod', {start: formatOrderTime(order.startsAt), end: formatOrderTime(order.endsAt)}) }}
          </div>
          <div class="pass-order-meta uk-text-meta">
            <span class="pass-order-id">{{ order.id }}</span>
          </div>
        </div>

        <div class="pass-order-side">
          <div class="pass-order-amount">{{ formatPrice(order.amountCents, order.currency) }}</div>

          <div v-if="order.status === 'pending'" class="pass-order-actions">
            <a v-if="order.checkoutUrl" :href="order.checkoutUrl" class="uk-link">
              {{ t('pass.orders.resumePayment') }}
            </a>
            <button type="button" class="pass-order-action uk-link"
                    :disabled="Boolean(orderActions[order.id])" @click="syncOrder(order.id)">
              {{ orderActions[order.id] === 'sync' ? t('pass.orders.refreshing') : t('pass.orders.refreshStatus') }}
            </button>
            <button type="button" class="pass-order-action pass-order-action-muted"
                    :disabled="Boolean(orderActions[order.id])" @click="cancelOrder(order.id)">
              {{ orderActions[order.id] === 'cancel' ? t('pass.orders.canceling') : t('pass.orders.cancelOrder') }}
            </button>
          </div>

          <div v-else-if="order.status === 'canceled'" class="pass-order-actions">
            <button type="button" class="pass-order-action pass-order-action-danger"
                    :disabled="Boolean(orderActions[order.id])" @click="deleteOrder(order.id)">
              {{ orderActions[order.id] === 'delete' ? t('pass.orders.deleting') : t('pass.orders.deleteOrder') }}
            </button>
          </div>
        </div>
      </li>
    </ul>
  </div>
</template>

<script setup lang="ts">
import dayjs from 'dayjs'
import {onBeforeUnmount, onMounted, ref} from 'vue'
import {useI18n} from 'vue-i18n'
import type {SubscriptionOrder} from '@/api/api.ts'
import {api} from '@/api/client.ts'
import {useAuthStore} from '@/store'
import {ToastSuccess} from '@/utils/notify.ts'

type OrderAction = 'sync' | 'cancel' | 'delete'

const {locale, t} = useI18n()
const authStore = useAuthStore()
const orders = ref<SubscriptionOrder[]>([])
const loading = ref(true)
const loadFailed = ref(false)
const orderActions = ref<Record<string, OrderAction>>({})
const controller = new AbortController()
onBeforeUnmount(() => controller.abort())

function formatPrice(cents: number, currency: string) {
  return new Intl.NumberFormat(locale.value, {
    style: 'currency', currency, minimumFractionDigits: 0, maximumFractionDigits: 2,
  }).format(cents / 100)
}

function formatOrderDuration(order: SubscriptionOrder) {
  if (order.period === 'year') {
    return t('pass.orders.yearOne')
  }

  return t('pass.monthDuration', {count: order.units}, order.units)
}

function formatOrderTime(timestamp: string) {
  return dayjs(timestamp).format('YYYY-MM-DD HH:mm')
}

function setOrderAction(orderID: string, action?: OrderAction) {
  if (action) {
    orderActions.value = {...orderActions.value, [orderID]: action}
    return
  }

  const next = {...orderActions.value}
  delete next[orderID]
  orderActions.value = next
}

async function loadOrders(silent = false) {
  if (!authStore.isSignedIn) {
    orders.value = []
    loading.value = false
    return
  }

  if (!silent) {
    loading.value = true
    loadFailed.value = false
  }

  try {
    const {data} = await api.subscription.listSubscriptionOrders({silent, signal: controller.signal})
    if (controller.signal.aborted || !authStore.isSignedIn) return
    orders.value = data.orders
    loadFailed.value = false
  } catch {
    if (!controller.signal.aborted && !silent) {
      loadFailed.value = true
    }
  } finally {
    if (!controller.signal.aborted && !silent) {
      loading.value = false
    }
  }
}

async function syncOrder(orderID: string) {
  if (orderActions.value[orderID] || !authStore.isSignedIn) return
  const previousStatus = orders.value.find(item => item.id === orderID)?.status
  setOrderAction(orderID, 'sync')

  try {
    const {data} = await api.subscription.syncSubscriptionOrder(orderID, {signal: controller.signal})
    if (controller.signal.aborted || !authStore.isSignedIn) return
    orders.value = orders.value.map(item => item.id === data.id ? data : item)
    if (previousStatus === 'pending' && data.status === 'paid') {
      const isRenewal = Boolean(data.startsAt && data.paidAt && dayjs(data.startsAt).isAfter(dayjs(data.paidAt)))
      ToastSuccess(t(isRenewal ? 'pass.checkoutResult.renewedTitle' : 'pass.checkoutResult.paidTitle'))
    }
  } catch {
    // Errors are surfaced by the API interceptor.
  } finally {
    if (!controller.signal.aborted) {
      setOrderAction(orderID)
    }
  }
}

async function cancelOrder(orderID: string) {
  if (orderActions.value[orderID] || !authStore.isSignedIn) return
  setOrderAction(orderID, 'cancel')

  try {
    const {data} = await api.subscription.cancelSubscriptionOrder(orderID, {signal: controller.signal})
    if (controller.signal.aborted || !authStore.isSignedIn) return
    orders.value = orders.value.map(item => item.id === data.id ? data : item)
    ToastSuccess(t('pass.orders.canceled'))
  } catch {
    if (!controller.signal.aborted && authStore.isSignedIn) {
      void loadOrders(true)
    }
  } finally {
    if (!controller.signal.aborted) {
      setOrderAction(orderID)
    }
  }
}

async function deleteOrder(orderID: string) {
  if (orderActions.value[orderID] || !authStore.isSignedIn) return
  setOrderAction(orderID, 'delete')

  try {
    const {data} = await api.subscription.deleteSubscriptionOrder(orderID, {signal: controller.signal})
    if (controller.signal.aborted || !authStore.isSignedIn) return
    orders.value = orders.value.filter(item => item.id !== orderID)
    ToastSuccess(data)
  } catch {
    if (!controller.signal.aborted && authStore.isSignedIn) {
      void loadOrders(true)
    }
  } finally {
    if (!controller.signal.aborted) {
      setOrderAction(orderID)
    }
  }
}

onMounted(() => {
  void loadOrders()
})
</script>

<style scoped>
.orders-header {
  gap: 12px;
}

.orders-state {
  padding: 28px 0;
  text-align: center;
}

.pass-orders {
  padding: 0;
}

.pass-order-item {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px 16px;
  padding: 14px 0;
  margin-top: 0 !important;
  border-top: 1px solid #e5e5e5;
}

.pass-order-item:first-child {
  border-top: 0;
  padding-top: 4px;
}

.pass-order-item:last-child {
  padding-bottom: 0;
}

.pass-order-heading {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.pass-order-plan {
  font-weight: 500;
  color: #333;
}

.pass-order-validity {
  margin-top: 4px;
  font-size: 0.875rem;
  line-height: 1.5;
  color: #444;
  font-variant-numeric: tabular-nums;
}

.pass-order-meta {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  margin-top: 2px;
}

.pass-order-id {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 0.75rem;
}

.pass-order-status {
  display: inline-flex;
  align-items: center;
  padding: 1px 8px;
  border-radius: 999px;
  font-size: 0.75rem;
  line-height: 1.5;
  white-space: nowrap;
}

.pass-order-status-pending {
  background-color: rgba(250, 160, 90, 0.16);
  color: #b56114;
}

.pass-order-status-paid {
  background-color: rgba(50, 210, 150, 0.16);
  color: #1f8a5b;
}

.pass-order-status-canceled,
.pass-order-status-expired {
  background-color: #f0f0f0;
  color: #777;
}

.pass-order-status-refunded {
  background-color: rgba(240, 80, 110, 0.14);
  color: #c72c48;
}

.pass-order-side {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 4px;
  margin-left: auto;
}

.pass-order-amount {
  font-weight: 600;
  font-variant-numeric: tabular-nums;
  color: #333;
}

.pass-order-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: flex-end;
  gap: 12px;
  font-size: 0.875rem;
}

.pass-order-action {
  border: 0;
  padding: 0;
  background: transparent;
  font: inherit;
  cursor: pointer;
}

.pass-order-action-muted {
  color: #666;
}

.pass-order-action-muted:hover:not(:disabled) {
  color: #333;
  text-decoration: underline;
}

.pass-order-action-danger {
  color: #c72c48;
}

.pass-order-action-danger:hover:not(:disabled) {
  color: #a11e37;
  text-decoration: underline;
}

.pass-order-action:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}
</style>
