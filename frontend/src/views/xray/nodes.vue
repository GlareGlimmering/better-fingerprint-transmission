<template>
  <div class="hui-page hui-workspace">
    <header class="hui-page-heading">
      <div>
        <h1>{{ $t("route.xrayOutbound") }}</h1>
        <p>{{ $t("xray.workspaceHint") }}</p>
      </div>
    </header>
    <section v-if="installLocked || installResult" class="install-status hui-surface" aria-live="polite">
      <template v-if="installLocked">
        <p>{{ $t(installStatusUnavailable ? "xray.installStatusUnavailable" : installResult?.state === "pending" || installRequested ? "xray.installInProgress" : "xray.checkingInstall") }}</p>
        <el-progress :percentage="100" :indeterminate="true" :show-text="false" />
      </template>
      <el-alert v-else-if="installResult?.state === 'succeeded'" :title="$t('xray.installed')" type="success" :closable="false" show-icon />
      <el-alert v-else-if="installResult?.state === 'failed'" :title="$t('xray.installFailed')" :description="installResult.error" type="error" :closable="false" show-icon />
    </section>
    <el-tabs v-model="activeLane" class="route-tabs">
      <el-tab-pane :label="$t('xray.standardRoutes')" name="standard" lazy>
        <StandardRoutes :install-locked="installLocked" :active="activeLane === 'standard'" @open-runtime="activeLane = 'runtime'" />
      </el-tab-pane>
      <el-tab-pane :label="$t('xray.relayTitle')" name="strict" lazy>
        <FixedUDPRelays :active="activeLane === 'strict'" />
      </el-tab-pane>
      <el-tab-pane :label="$t('xray.localExitTab')" name="local" lazy>
        <LocalExitPeers />
      </el-tab-pane>
      <el-tab-pane :label="$t('xray.runtimeTab')" name="runtime" lazy>
        <OutboundRuntime :install-locked="installLocked" :install-failed="installResult?.state === 'failed'" @install="install" />
      </el-tab-pane>
    </el-tabs>
  </div>
</template>

<script setup lang="ts">
import { useRoute } from "vue-router";
import { beginXrayInstallApi, getXrayInstallStatusApi, type XrayInstallResult } from "@/api/xray";
import FixedUDPRelays from "./fixed-udp-relays.vue";
import LocalExitPeers from "./local-exit-peers.vue";
import OutboundRuntime from "./runtime.vue";

const StandardRoutes = defineAsyncComponent(() => import("./index.vue"));
const activeLane = ref("standard");
if (useRoute().query.lane === "strict") activeLane.value = "strict";
const installResult = ref<XrayInstallResult | null>(null);
const installRequested = ref(false);
const installStatusKnown = ref(false);
const installStatusUnavailable = ref(false);
const installLocked = computed(() => !installStatusKnown.value || installRequested.value || installResult.value?.state === "pending");
let timer: number | undefined;
let closed = false;

async function checkInstall() {
  try {
    const { data } = await getXrayInstallStatusApi();
    installResult.value = data;
    installStatusKnown.value = true;
    installStatusUnavailable.value = false;
  } catch {
    installStatusUnavailable.value = true;
  } finally {
    if (!closed && installLocked.value) {
      timer = window.setTimeout(checkInstall, 2_000);
    }
  }
}

async function install(version: string) {
  if (installLocked.value) return;
  installRequested.value = true;
  try {
    const { data } = await beginXrayInstallApi(version);
    installResult.value = data;
  } catch {
    // A lost response may still have started the server-side job.
    installStatusKnown.value = false;
  } finally {
    installRequested.value = false;
    if (!closed) await checkInstall();
  }
}

onMounted(checkInstall);
onBeforeUnmount(() => {
  closed = true;
  window.clearTimeout(timer);
});
</script>

<style scoped>
.install-status { padding: 12px 16px; }
.install-status p { margin: 0 0 8px; }
.route-tabs { min-width: 0; }
.route-tabs :deep(.xray-page) { padding: 0; }
.route-tabs :deep(.el-tabs__nav-wrap::after) { background: var(--hui-border); }
.route-tabs :deep(.el-tabs__item.is-active) { color: var(--hui-accent-ink); font-weight: 650; }
.route-tabs :deep(.el-tabs__active-bar) { background: var(--hui-accent-ink); }
</style>
