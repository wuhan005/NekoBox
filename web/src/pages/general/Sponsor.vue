<template>
  <div class="uk-card uk-card-default uk-card-body">
    <div class="pass-layout uk-margin-medium-bottom">
      <div>
        <h2>给 NekoBox 打钱</h2>
        <p>NekoBox 创立于 2020 年疫情初期，一开始是我疫情在家花了三天时间随手写得一个匿名留言箱。</p>
        <p>目前 NekoBox 的服务器开销还是我一个人承担，如果你也想为我分担一些，或者觉得 NekoBox 对你有帮助，欢迎开通 NekoPass ！👏🏻</p>
      </div>

      <section class="pass-card uk-tile uk-tile-muted uk-border-rounded">
        <div class="uk-flex uk-flex-middle uk-flex-between">
          <h3 class="uk-margin-remove">NekoPass</h3>
          <div v-if="prices.length > 1" class="uk-button-group">
            <button v-for="price in prices" :key="price.period" type="button" class="uk-button uk-button-small"
                    :class="price.period === passPrice?.period ? 'uk-button-primary' : 'uk-button-default'"
                    :aria-pressed="price.period === passPrice?.period" @click="selectedPeriod = price.period">
              {{ PERIOD_LABELS[price.period].tab }}
            </button>
          </div>
        </div>

        <div v-if="passPrice" class="uk-margin-small-top">
          <span class="uk-heading-small uk-text-bold">{{ formatPrice(passPrice.priceCents, passPrice.currency) }}</span>
          <span class="uk-text-meta uk-margin-small-left">/ {{ PERIOD_LABELS[passPrice.period].unit }}</span>
        </div>
        <p v-if="passUnavailable" class="uk-text-meta uk-margin-small-top">
          在线支付接入中，即将上线，敬请期待～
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
            付款确认后，权益会自动开通。
            <RouterLink v-if="authStore.isSignedIn" :to="{name: 'profile', params: {domain: authStore.profile.domain}}">
              查看我的提问箱
            </RouterLink>
          </p>
        </div>

        <div class="uk-margin-top">
          <template v-if="passPrice?.enabled">
            <button v-if="authStore.isSignedIn" type="button" class="uk-button uk-button-primary uk-width-1-1"
                    :disabled="checkoutLoading" @click="openCheckout">
              <span v-if="checkoutLoading" class="uk-margin-small-right" uk-spinner="ratio: 0.6"></span>
              {{ checkoutLoading ? '正在打开付款页面…' : '开通 NekoPass' }}
            </button>
            <RouterLink v-else class="uk-button uk-button-primary uk-width-1-1" :to="{name: 'sign-in', query: {to: '/pass'}}">
              登录后开通
            </RouterLink>
            <p class="uk-text-meta uk-text-center uk-margin-small-top">
              <span uk-icon="icon: lock; ratio: 0.8"></span> 付款由 Creem 安全处理
            </p>
          </template>
          <button v-else-if="passUnavailable" type="button" class="uk-button uk-button-default uk-width-1-1" disabled>
            即将上线
          </button>
          <p v-else-if="passFailed" class="uk-text-meta uk-text-center uk-margin-remove">
            暂时无法加载开通入口，请刷新页面重试。
          </p>
          <div v-else class="uk-text-center uk-text-muted" role="status">
            <span uk-spinner="ratio: 0.6"></span>
            <span class="uk-margin-small-left">正在加载开通入口…</span>
          </div>
        </div>
      </section>
    </div>

    <div uk-alert class="uk-text-small">感谢以下小伙伴对 NekoBox 的支持！</div>
    <table class="uk-table uk-table-small uk-table-divider uk-text-small">
      <tbody v-html="sponsorHtml"></tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
import {computed, onMounted, ref} from 'vue'
import {useRoute} from 'vue-router'
import type {SubscriptionPlan, SubscriptionPrice} from '@/api/api.ts'
import {api} from '@/api/client.ts'
import {useAuthStore} from '@/store'
import {getSponsors} from '@/utils/feeds.ts'

type Period = SubscriptionPrice['period']

const PASS_CODE = 'neko_pass'
const PERIOD_LABELS: Record<Period, {tab: string, unit: string}> = {
  month: {tab: '月付', unit: '月'},
  year: {tab: '年付', unit: '年'},
}

const authStore = useAuthStore()
const route = useRoute()
const sponsorHtml = ref('')
const pass = ref<SubscriptionPlan>()
const passFailed = ref(false)
const checkoutLoading = ref(false)
const selectedPeriod = ref<Period>()
const prices = computed(() => pass.value?.prices ?? [])
const passPrice = computed(() => prices.value.find(price => price.period === selectedPeriod.value) ?? prices.value[0])
// True once the plan is loaded but the selected period cannot be purchased yet (Creem not ready or plan not purchasable).
const passUnavailable = computed(() => !!pass.value && !passPrice.value?.enabled)
const benefits = [
  '头像旁挂上闪亮 NekoPass 徽标',
  '提问箱留言、回复都能多图齐发',
  '更多好玩的功能正在赶来的路上',
]

function formatPrice(cents: number, currency: string) {
  return new Intl.NumberFormat('zh-CN', {
    style: 'currency', currency, minimumFractionDigits: 0, maximumFractionDigits: 2,
  }).format(cents / 100)
}

onMounted(() => {
  void api.subscription.getSubscriptionPlan(PASS_CODE, {silent: true})
    .then(res => { pass.value = res.data })
    .catch(() => { passFailed.value = true })
  void getSponsors().then(res => { sponsorHtml.value = res.data?.[0]?.content ?? '' }).catch(() => {})
})

async function openCheckout() {
  const period = passPrice.value?.period
  if (checkoutLoading.value || !period) return
  checkoutLoading.value = true
  try {
    const {data} = await api.subscription.createSubscriptionCheckout({code: PASS_CODE, period}, {timeout: 25000})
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

@media (min-width: 640px) {
  .pass-layout {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 36px;
  }
}
</style>
