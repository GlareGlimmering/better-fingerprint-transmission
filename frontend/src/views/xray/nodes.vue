<template>
  <div class="hui-page hui-workspace outbound-nodes-page">
    <header class="hui-page-heading">
      <h1>{{ $t("route.xrayOutbound") }}</h1>
    </header>
    <FixedUDPRelays :drawer-size="width <= 767 ? '100%' : '560px'" />
    <el-collapse v-model="expanded">
      <el-collapse-item :title="$t('xray.standardRoutes')" name="standard">
        <StandardRoutes v-if="expanded.includes('standard')" />
      </el-collapse-item>
    </el-collapse>
  </div>
</template>

<script setup lang="ts">
import { useWindowSize } from "@vueuse/core";
import FixedUDPRelays from "./fixed-udp-relays.vue";

const StandardRoutes = defineAsyncComponent(() => import("./index.vue"));
const { width } = useWindowSize();
const expanded = ref<string[]>([]);
</script>

<style scoped>
.outbound-nodes-page {
  display: grid;
  gap: 18px;
}
</style>
