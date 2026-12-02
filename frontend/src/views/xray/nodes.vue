<template>
  <div class="hui-page hui-workspace outbound-nodes-page">
    <header class="hui-page-heading">
      <h1>{{ $t("route.xrayOutbound") }}</h1>
    </header>
    <el-tabs v-model="activeLane" class="route-tabs">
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
.route-tabs { min-width: 0; }
.route-tabs :deep(.xray-page) { padding: 0; }
.route-tabs :deep(.el-tabs__nav-wrap::after) { background: var(--hui-border); }
.route-tabs :deep(.el-tabs__item.is-active) { color: var(--hui-accent-ink); font-weight: 650; }
.route-tabs :deep(.el-tabs__active-bar) { background: var(--hui-accent-ink); }
</style>
