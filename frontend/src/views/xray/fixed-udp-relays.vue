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
    <p class="relay-field-note">{{ $t("xray.relayTunnelSource") }}</p>
    <el-table v-loading="loading && !inventory" :data="inventory?.relays ?? []" class="hui-table" :empty-text="$t('xray.relayEmpty')">
      <el-table-column prop="name" :label="$t('xray.name')" min-width="120">
        <template #default="{ row }"><el-button link type="primary" :disabled="saving" @click="openEditor(row)"><RouteIcon kind="relay" />{{ row.name }}</el-button></template>
      </el-table-column>
      <el-table-column label="BFT Exit IP:Port / Domain:Port" min-width="230">
        <template #default="{ row }">
          <button type="button" class="hui-edit-value" :disabled="saving" @click="openEditor(row)">
            <code>{{ row.addr }}</code>
          </button>
        </template>
      </el-table-column>
      <el-table-column v-if="hasDNS" :label="$t('xray.relayLocalTarget')" min-width="164">
        <template #default="{ row }">
          <el-button v-if="row.clientAddr" link type="primary" @click="copyTarget(row.clientAddr)">
            <code>{{ row.clientAddr }}</code>
          </el-button>
          <span v-else>—</span>
        </template>
      </el-table-column>
      <el-table-column v-if="hasDNS" :label="$t('xray.dnsStatus')" min-width="178">
        <template #default="{ row }">
          <el-popover v-if="row.clientAddr" trigger="click" :width="300">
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
          <span v-else>—</span>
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
      <el-alert v-if="switchingTarget" type="warning" :closable="false" :title="$t('xray.dnsMigration')" />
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

const hasDNS = computed(() => inventory.value?.relays.some(r => r.clientAddr));
const endpointParts = computed(() => /^([^:]+):([0-9]{1,5})$/.exec(draft.endpoint.trim()));
const parsedEndpoint = computed(() => endpointParts.value
  ? relayEndpoint(endpointParts.value[1], Number(endpointParts.value[2]))
  : undefined);
const isDomain = computed(() => !!endpointParts.value && isRelayDomain(endpointParts.value[1]));
const switchingTarget = computed(() => {
  const original = inventory.value?.relays.find(r => r.name === previousName.value);
  return !!original && !!parsedEndpoint.value && !!original.clientAddr !== isDomain.value;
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
  const relay = { name, addr };
  await applyRelayChange(() => previousName.value
    ? updateFixedUDPRelayApi(previousName.value, relay)
    : addFixedUDPRelayApi(relay));
};

const removeRelay = async (relay: FixedUDPRelay) => {
  if (!await confirmDelete(t, t("common.delete"), relay.name)) return;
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
.dns-summary { display: inline-flex; flex-wrap: wrap; align-items: center; gap: 6px; background: none; border: 0; cursor: pointer; color: inherit; padding: 4px 0; }
.dns-detail { display: flex; justify-content: space-between; gap: 8px; padding: 4px 0; font-variant-numeric: tabular-nums; }
</style>
