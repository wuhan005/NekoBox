<template>
  <div id="qrcode-modal" class="uk-flex-top" uk-modal>
    <div class="uk-modal-dialog uk-modal-body uk-margin-auto-vertical" style="max-width: 440px !important">
      <button class="uk-modal-close-default" type="button" uk-close></button>
      <div class="qrcode">
        <div class="background">
          <div class="container">
            <img alt="QR Code" class="code" :src="qrcodeVal"/>
            <img alt="avatar" class="avatar" :src="props.avatar"/>
          </div>
          <div class="desc">
            {{ t('profile.qrTitle', {name: props.name}) }}
            <p>{{ t('profile.qrSubtitle') }}</p>
          </div>
        </div>
      </div>
      <div class="uk-text-center uk-text-small uk-text-muted uk-margin-top">{{ t('profile.qrTip') }}</div>
    </div>
  </div>
</template>

<script setup lang="ts">
import {computed, defineProps} from 'vue';
import {useI18n} from 'vue-i18n';
import {useQRCode} from '@vueuse/integrations/useQRCode'

const {t} = useI18n()
const props = defineProps({
  name: String,
  avatar: String,
  qrcode: String
})

const qrcodeVal = useQRCode(computed(() => props.qrcode || ''), {
  width: 400,
  margin: 4,
  errorCorrectionLevel: 'H'
})
</script>

<style scoped lang="less">
.qrcode {
  width: 100%;
  padding-top: 100%;
  position: relative;

  .background {
    position: absolute;
    max-width: 400px;
    max-height: 400px;
    top: 0;
    left: 0;
    right: 0;
    bottom: 0;
    background-image: url('https://box-user-assets.n3ko.cc/public/qrcode_bg');
    background-size: 100% 100%;
    background-repeat: no-repeat;
    user-select: none;
    -webkit-user-select: none;

    .container {
      position: absolute;
      top: 16.5%;
      left: 26.5%;
      width: 47%;
      height: 47%;

      .code {
        width: 100%;
        height: 100%;
      }

      .avatar {
        position: absolute;
        width: 20%;
        height: 20%;
        top: 50%;
        left: 50%;
        transform: translate(-50%, -50%);
        box-sizing: border-box;
        background: #fff;
        border: 2px solid #ffffff;
        border-radius: 5%;
        object-fit: cover;
      }
    }

    .desc {
      font-family: lucida grande, helvetica neue, Helvetica, Arial, Verdana, pingfang sc, STHeiti, microsoft yahei, SimSun, sans-serif;
      position: absolute;
      top: 73%;
      width: 100%;
      font-size: 140%;
      text-align: center;
      color: #ffffff;

      p {
        font-size: 60%;
        margin-top: 3%;
      }
    }
  }
}
</style>
