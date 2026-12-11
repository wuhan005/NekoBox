<template>
  <div class="uk-card uk-card-default uk-card-body">
    <div class="uk-child-width-expand@s" uk-grid>
      <div>
        <h2>{{ t('sponsor.title') }}</h2>
        <p>{{ t('sponsor.story1') }}</p>
        <p>{{ t('sponsor.story2') }}</p>
      </div>
      <div>
        <div class="sponsor">
          <div class="alipay popup" style="">
            <div class="head">{{ t('sponsor.thanksHeader') }}</div>
            <div class="qrcode">
              <div class="qrcode-li alipay"><img
                  src="https://img13.360buyimg.com/ceco/jfs/t1/2848/30/22668/22212/66b6ee87F15f75426/9f8969181dd1f244.png"
                  referrerpolicy="no-referrer">
                <noscript><img
                    src="https://img13.360buyimg.com/ceco/jfs/t1/2848/30/22668/22212/66b6ee87F15f75426/9f8969181dd1f244.png"
                    referrerpolicy="no-referrer"/></noscript>
              </div>
            </div>
            <ul class="platform">
              <li class="icon-alipay active" data-bg-color="#00a2ea" :data-thanks="t('sponsor.thanksHeader')"></li>
            </ul>
          </div>
        </div>
      </div>
    </div>
    <div uk-alert class="uk-text-small">{{ t('sponsor.supportersHeading') }}</div>
    <table class="uk-table uk-table-small uk-table-divider uk-text-small">
      <tbody v-html="sponsorHtml"></tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
import {ref, onMounted} from "vue";
import {useI18n} from "vue-i18n";
import {getSponsors} from "@/utils/feeds.ts";

const {t} = useI18n()
const sponsorHtml = ref<string>('')

onMounted(() => {
  getSponsors().then(res => {
    sponsorHtml.value = res.data[0].content
  })
})
</script>

<style scoped>
.sponsor {
  position: relative;
}

.sponsor > .popup {
  width: 280px;
  background: #eee;
  color: #fff;
  box-shadow: 0 0 5px 0 #ccc;
  border-radius: 5px;
  line-height: 0;
}

.sponsor > .alipay {
  background: #00a2ea;
}

.sponsor > .popup > .head {
  text-align: center;
  padding-top: 30px;
}

.sponsor .qrcode {
  text-align: center;
}

.sponsor .qrcode img {
  margin: 30px auto;
  width: 80%;
}

.sponsor ul.platform {
  padding: 0 !important;
  margin: 0 !important;
  text-align: center;
  background: #FFF;
  border-bottom-left-radius: 5px;
  border-bottom-right-radius: 5px;
}

.sponsor ul.platform li {
  display: inline-block;
  cursor: pointer;
  margin: 5px;
  filter: grayscale(100%);
}

.sponsor ul.platform li.active {
  font-weight: 600;
  filter: grayscale(0%);
}

.sponsor ul.platform li.icon-alipay {
  background: url(https://img10.360buyimg.com/ceco/jfs/t1/188386/33/41420/3658/66b6ecf9F03bfd7eb/781b0e5e0a6db211.png) no-repeat center center;
  width: 24px;
  height: 24px;
  background-size: cover;
}
</style>