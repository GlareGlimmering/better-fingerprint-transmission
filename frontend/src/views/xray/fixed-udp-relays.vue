<template>
  <el-card shadow="never" class="hui-panel">
    <template #header>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 class="hui-section-title"><RouteIcon kind="relay" />{{ $t("xray.relayTitle") }}</h2>
          <p class="hui-section-description">{{ $t("xray.relayHelp") }}</p>
        </div>
        <el-button type="primary" :disabled="!inventory?.supported || loading || saving" @click="openEditor()">
          {{ $t("xray.relayAdd") }}
        </el-button>
      </div>
    </template>
    <el-alert v-if="loadFailed" type="error" :closable="false" :title="$t('xray.relayLoadFailed')">
      <el-button link type="primary" @click="load">{{ $t("common.refresh") }}</el-button>
    </el-alert>
    <el-alert v-else-if="inventory && !inventory.supported" type="info" :closable="false" :title="$t('xray.relayUnsupported')" />
    <el-alert v-if="!visible && saveError" type="error" :closable="false" :title="saveError" />
    <section v-if="inventory" class="relay-address">
      <div>
        <h3>{{ t("xray.relayIP") }}</h3>
        <p>{{ t("xray.forExit") }}</p>
      </div>
      <button v-if="inventory.relayIP" type="button" class="relay-copy hui-handoff-copy"
        :aria-label="t('common.copy') + ' ' + inventory.relayIP" @click="copyTarget(inventory.relayIP)">
        <code>{{ inventory.relayIP }}</code><i-ep-copy-document />
      </button>
      <span v-else>{{ t("xray.noRelayIP") }}</span>
    </section>
    <p class="hui-section-description">{{ t("xray.noHandshake") }}</p>
    <p class="relay-field-note">{{ $t("xray.relayTunnelSource") }}</p>
    <el-table v-loading="loading && !inventory" :data="inventory?.relays ?? []" class="hui-table remote-table" :empty-text="$t('xray.relayEmpty')">
      <el-table-column prop="name" :label="$t('xray.name')" min-width="120">
        <template #default="{ row }"><el-button link type="primary" :disabled="saving" @click="openEditor(row)"><RouteIcon kind="relay" />{{ row.name }}</el-button></template>
      </el-table-column>
      <el-table-column label="BFT Exit IP:Port / Domain:Port" min-width="220">
        <template #default="{ row }">
          <span class="mobile-label">BFT Exit</span>
          <button type="button" class="hui-edit-value" :disabled="saving" @click="openEditor(row)">
            <code>{{ row.addr }}</code>
          </button>
        </template>
      </el-table-column>
      <el-table-column :label="$t('xray.relayLocalTarget')" min-width="174">
        <template #default="{ row }">
          <span class="mobile-label">{{ t('xray.relayLocalTarget') }}</span>
          <button type="button" class="relay-copy hui-handoff-copy" :title="t('common.copy')"
            :aria-label="t('common.copy') + ' ' + (row.clientAddr || row.addr)"
            @click="copyTarget(row.clientAddr || row.addr)">
            <code>{{ row.clientAddr || row.addr }}</code>
          </button>
          <small>{{ t('xray.forLocal') }}</small>
        </template>
      </el-table-column>
      <el-table-column v-if="hasDNS" :label="$t('xray.dnsStatus')" min-width="178">
        <template #default="{ row }">
          <el-popover v-if="isRelayDomain(row.addr.split(':')[0])" trigger="click" :width="300">
            <template #reference>
              <button type="button" class="dns-summary">
                <el-tag :type="statusType(stateFor(row.name))">{{ $t('xray.dnsStates.' + stateFor(row.name)) }}</el-tag>
                <code v-if="status(row.name)?.ip">{{ status(row.name)?.ip }}</code>
              </button>
            </template>
            <div v-for="key in timeKeys" :key="key" class="dns-detail">
              <span>{{ $t('xray.' + key) }}</span><span>{{ formatTime(status(row.name)?.[key]) }}</span>
            </div>
            <p v-if="status(row.name)?.reason">{{ reasonText(status(row.name)?.reason) }}</p>
            <p class="hui-section-description">{{ $t("xray.dnsHint") }}</p>
          </el-popover>
          <span v-else class="desktop-placeholder">—</span>
        </template>
      </el-table-column>
      <el-table-column :label="$t('common.operate')" min-width="136">
        <template #default="{ row }">
          <el-button link type="danger" :disabled="!inventory?.supported || loading || saving" @click="removeRelay(row)">
            {{ $t("common.delete") }}
          </el-button>
        </template>
      </el-table-column>
    </el-table>
  </el-card>

  <el-dialog v-model="visible" :title="$t(previousName ? 'xray.editOutbound' : 'xray.relayAdd')"
    width="min(42rem, calc(100% - 2rem))" align-center class="hui-dialog" append-to-body
    :close-on-click-modal="!saving" :close-on-press-escape="!saving" :show-close="!saving">
    <el-form label-position="top" :disabled="saving || !inventory?.supported" @submit.prevent="save">
      <p class="hui-section-description mb-4">{{ $t("xray.relayHelp") }}</p>
      <el-form-item :label="$t('xray.name')" required>
        <el-input v-model="draft.name" maxlength="64" />
      </el-form-item>
      <el-form-item label="BFT Exit IP:Port / Domain:Port" required>
        <el-input v-model="draft.endpoint" placeholder="exit.example.com:40465 / 192.0.2.10:51820" />
      </el-form-item>
      <el-alert v-if="!inventory?.supported" type="info" :closable="false" :title="$t('xray.relayUnsupported')" />
      <p class="relay-field-note">{{ t('xray.natPort') }}</p>
      <p v-if="previousName" class="relay-field-note">{{ impact(previousName) }}</p>
      <el-alert v-if="switchingTarget" type="warning" :closable="false" :title="$t('xray.dnsMigration')" />
      <el-alert v-else-if="previousName && parsedEndpoint" :type="targetChanged ? 'warning' : 'info'" :closable="false"
        :title="t(targetChanged ? 'xray.localUpdate' : 'xray.localSame')" />
      <p class="hui-section-description">{{ $t("xray.relayTunnelSource") }}</p>
      <el-alert v-if="saveError" role="alert" type="error" :closable="false" :title="saveError" />
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">{{ $t("common.cancel") }}</el-button>
      <el-button type="primary" :loading="saving" :disabled="saving || !inventory?.supported || !draft.name.trim() || !draft.endpoint.trim()" @click="save">
        {{ $t("common.save") }}
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { confirmDelete } from "@/utils/confirm-delete";
import { ElMessage } from "element-plus";
import { useI18n } from "vue-i18n";
import RouteIcon from "@/components/RouteIcon.vue";
import { copyText } from "@/utils/clipboard";
import { isRelayDomain, relayEndpoint } from "./relay-endpoint";
import {
  addFixedUDPRelayApi,
  getRelayDNSApi,
  type RelayDNSInventory,
  deleteFixedUDPRelayApi,
  listFixedUDPRelaysApi,
  updateFixedUDPRelayApi,
  waitForHysteria2Job,
  type FixedUDPRelay,
  type FixedUDPRelayInventory,
  type Hysteria2ApplyResult,
} from "@/api/config";

const props = defineProps<{ active: boolean }>();
const { t } = useI18n();
const previousName = ref("");
const inventory = ref<FixedUDPRelayInventory>();
const loading = ref(false);
const loadFailed = ref(false);
const visible = ref(false);
const saving = ref(false);
const saveError = ref("");
const draft = reactive({ name: "", endpoint: "" });
let pageClosed = false;

const hasDNS = computed(() => inventory.value?.relays.some(r => isRelayDomain(r.addr.split(":")[0])));
const endpointParts = computed(() => /^([^:]+):([0-9]{1,5})$/.exec(draft.endpoint.trim()));
const parsedEndpoint = computed(() => endpointParts.value
  ? relayEndpoint(endpointParts.value[1], Number(endpointParts.value[2]))
  : undefined);
const isDomain = computed(() => !!endpointParts.value && isRelayDomain(endpointParts.value[1]));
const switchingTarget = computed(() => {
  const original = inventory.value?.relays.find(r => r.name === previousName.value);
  return !!original && !!parsedEndpoint.value && !original.clientAddr && isDomain.value;
});
const impact = (name: string) => {
  const users = inventory.value?.bindings?.[name.toLowerCase()] ?? [];
  return t("xray.impact", {count:users.length, users:users.join(", ") || "—"}) + " " + t("xray.restartImpact");
};
const targetChanged = computed(() => {
  const old = inventory.value?.relays.find(r => r.name === previousName.value);
  return !!old && (switchingTarget.value || (!old.clientAddr && old.addr !== parsedEndpoint.value));
});
const dns = ref<RelayDNSInventory>();
const status = (name: string) => dns.value?.relays?.[name];
const timeKeys = ["lastAttempt", "lastSuccess", "expiresAt"] as const;
const formatTime = (value?: string) => value ? new Date(value).toLocaleString() : "—";
const stateFor = (name: string) => {
  if (dns.value && !dns.value.running) return "stopped";
  const s = status(name)?.state;
  if (!s) return dns.value?.available ? "inactive" : "unknown";
  return ["pending", "ready", "stale", "expired", "blocked", "error", "stopped"].includes(s) ? s : "unknown";
};
const statusType = (s: string) => s === "ready" ? "success" : s === "stale" ? "warning" :
  ["expired", "blocked", "error"].includes(s) ? "danger" : "info";
const reasonText = (reason?: string) =>
  reason && ["local_network", "no_ipv4", "lookup_failed", "unsafe_address", "multiple_addresses"].includes(reason)
    ? t("xray.dnsReasons." + reason) : reason;
async function copyTarget(target: string) {
  if (await copyText(target)) ElMessage.success(t("common.copySuccess"));
  else ElMessage.error(t("xray.localExitCopyFailed"));
}

let timer: number | undefined;
let generation = 0;
const shouldPoll = () => !pageClosed && props.active && hasDNS.value && !document.hidden && !saving.value;
async function refreshDNS() {
  window.clearTimeout(timer);
  const request = ++generation;
  if (!shouldPoll()) return;
  try {
    const { data } = await getRelayDNSApi();
    if (request === generation) dns.value = data;
  } catch {
    if (request === generation) dns.value = undefined;
  } finally {
    if (request === generation && shouldPoll()) timer = window.setTimeout(refreshDNS, 10_000);
  }
}
watch([() => props.active, inventory, saving], refreshDNS);
onMounted(() => document.addEventListener("visibilitychange", refreshDNS));
onBeforeUnmount(() => {
  pageClosed = true;
  generation++;
  window.clearTimeout(timer);
  document.removeEventListener("visibilitychange", refreshDNS);
});

const load = async () => {
  loading.value = true;
  loadFailed.value = false;
  try {
    ({ data: inventory.value } = await listFixedUDPRelaysApi());
  } catch {
    loadFailed.value = true;
  } finally {
    loading.value = false;
  }
};

const openEditor = (relay?: FixedUDPRelay) => {
  previousName.value = relay?.name ?? "";
  Object.assign(draft, { name: relay?.name ?? "", endpoint: relay?.addr ?? "" });
  saveError.value = "";
  visible.value = true;
};

const save = async () => {
  const name = draft.name.trim();
  if (saving.value || !inventory.value?.supported || !name) return;
  const addr = parsedEndpoint.value;
  if (!addr) {
    saveError.value = t("xray.relayEndpointRequired");
    return;
  }
  if (isDomain.value && !inventory.value.dnsSupported) {
    saveError.value = t("xray.dnsUnsupported");
    return;
  }
  const updateLocal = targetChanged.value;
  const relay = { name, addr };
  await applyRelayChange(() => previousName.value
    ? updateFixedUDPRelayApi(previousName.value, relay)
    : addFixedUDPRelayApi(relay));
  if (updateLocal && !pageClosed && !visible.value) ElMessage.warning(t("xray.localUpdate"));
};

const removeRelay = async (relay: FixedUDPRelay) => {
  if (!await confirmDelete(t, t("common.delete"), relay.name, impact(relay.name))) return;
  if (pageClosed || saving.value || !inventory.value?.supported) return;
  await applyRelayChange(() => deleteFixedUDPRelayApi(relay.name));
};

const applyRelayChange = async (request: () => Promise<{ data: Hysteria2ApplyResult }>) => {
  saving.value = true;
  saveError.value = "";
  let jobStarted = false;
  try {
    const { data: job } = await request();
    jobStarted = true;
    const result = await waitForHysteria2Job(job, () => pageClosed);
    if (pageClosed) return;
    if (result.state === "failed") {
      saveError.value = result.error || t("hysteria.configNotConfirmed");
    } else if (result.state === "pending") {
      saveError.value = t("hysteria.configResultUnknown");
    } else {
      visible.value = false;
      dns.value = undefined;
      ElMessage.success(t("hysteria.configApplied"));
      await load();
    }
  } catch (error) {
    if (pageClosed) return;
    saveError.value = jobStarted ? t("hysteria.configResultUnknown") :
      (error instanceof Error ? error.message : t("hysteria.configNotConfirmed"));
  } finally {
    saving.value = false;
  }
};

onMounted(load);
</script>

<style scoped>
@media (max-width: 767px) {
  .remote-table :deep(.el-table__header-wrapper), .remote-table :deep(colgroup) {display:none}
  .remote-table :deep(.el-table__body),
  .remote-table :deep(tbody),
  .remote-table :deep(.el-table__empty-block) {display:block; width:100% !important; min-width:0 !important}
  .remote-table :deep(.el-table__row) {
    display:grid; grid-template-columns:minmax(0,1fr) auto;
    margin:8px 0; padding:10px; border:1px solid var(--el-border-color-light); border-radius:12px;
  }
  .remote-table :deep(.el-table__cell) {display:block; grid-column:1 / -1; padding:2px 0; border:0}
  .remote-table :deep(.el-table__cell:first-child) {grid-area:1 / 1}
  .remote-table :deep(.el-table__cell:last-child) {grid-area:1 / 2}
  .remote-table :deep(.cell) {padding:0; overflow-wrap:anywhere}
  .remote-table :deep(.hui-edit-value) {max-width:90%; white-space:normal; overflow-wrap:anywhere}
  .relay-copy { min-height: 42px; }
  .desktop-placeholder {display:none}
  .mobile-label {display:block; font-size:12px; color:var(--el-text-color-secondary)}
}
@media (min-width:768px) { .mobile-label {display:none} }

.relay-address {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  align-items: center;
  gap: .75rem;
  padding: 1rem;
  margin-bottom: .75rem;
  border: 1px solid var(--hui-border);
  border-radius: var(--hui-radius-md);
}
.relay-address h3 { font-size: .94rem; margin: 0; }
.relay-address p, .remote-table small { display: block; color: var(--hui-muted); font-size: .82rem; line-height: 1.5; margin: .2rem 0 0; }
.relay-copy {
  display: inline-flex;
  align-items: center;
  gap: .5rem;
  min-height: 34px;
  padding: .25rem .55rem;
  background: var(--hui-hover);
  color: var(--hui-accent-ink);
  border-radius: var(--hui-radius-sm);
  cursor: pointer;
}
.relay-copy:hover code, .relay-copy:focus-visible code { text-decoration: underline; text-underline-offset: .2em; }

.dns-summary { display: inline-flex; flex-wrap: wrap; align-items: center; gap: 6px; background: none; border: 0; cursor: pointer; color: inherit; padding: 4px 0; }
.dns-detail { display: flex; justify-content: space-between; gap: 8px; padding: 4px 0; font-variant-numeric: tabular-nums; }
</style>
