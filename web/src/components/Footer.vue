<template>
  <p class="uk-text-right uk-text-muted uk-text-small">
    Made with ❤️ by E99p1ant. {{ globalConfig?.icp }}
    <br>
    <RouterLink :to="{name: 'pixel'}">画板</RouterLink> |
    <a href="https://github.com/wuhan005/NekoBox" target="_blank">GitHub</a>
    | <a href="https://support.qq.com/products/293656" target="_blank">吐槽反馈</a>
    <!-- | <RouterLink :to="{name: 'pass'}">我要打钱</RouterLink> -->
  </p>
  <br/>
</template>

<script setup lang="ts">
import {globalConfig} from "@/utils/config.ts";
</script>

<style scoped>

</style>
