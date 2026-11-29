<template>
  <div class="hui-page hui-workspace outbound-nodes-page">
    <header class="hui-page-heading">
      <h1>{{ $t("route.xrayOutbound") }}</h1>
    </header>
    <el-tabs v-model="activeLane">
      <el-tab-pane :label="$t('xray.standardRoutes')" name="standard" lazy>
        <StandardRoutes />
      </el-tab-pane>
      <el-tab-pane :label="$t('xray.strictRoutes')" name="strict" lazy>
        <FixedUDPRelays />
      </el-tab-pane>
    </el-tabs>
  </div>
</template>

<script setup lang="ts">
import FixedUDPRelays from "./fixed-udp-relays.vue";

const StandardRoutes = defineAsyncComponent(() => import("./index.vue"));
const activeLane = ref("standard");
</script>

<style scoped>
.outbound-nodes-page {
  display: grid;
  gap: 18px;
}
</style>
