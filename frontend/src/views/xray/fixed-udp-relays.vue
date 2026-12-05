<template>
  <el-card shadow="never" class="hui-panel">
    <template #header>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h2 class="hui-section-title">{{ $t("xray.relayTitle") }}</h2>
        <el-button type="primary" :disabled="!inventory?.supported || loading || saving || installLocked" @click="openEditor()">
          {{ $t("xray.relayAdd") }}
        </el-button>
      </div>
    </template>
    <el-alert v-if="loadFailed" type="error" :closable="false" :title="$t('xray.relayLoadFailed')">
      <el-button link type="primary" @click="load">{{ $t("common.refresh") }}</el-button>
    </el-alert>
    <el-alert v-else-if="inventory && !inventory.supported" type="info" :closable="false" :title="$t('xray.relayUnsupported')" />
    <el-alert v-if="!visible && saveError" type="error" :closable="false" :title="saveError" />
    <el-table v-loading="loading" :data="inventory?.relays ?? []" class="hui-table">
      <el-table-column prop="name" :label="$t('xray.name')" min-width="120" show-overflow-tooltip>
        <template #default="{ row }"><el-button link type="primary" :disabled="!inventory?.supported || loading || saving || installLocked" @click="openEditor(row)"><RouteIcon kind="relay" />{{ row.name }}</el-button></template>
      </el-table-column>
      <el-table-column prop="addr" :label="$t('hysteria.relayEndpoint')" min-width="160" show-overflow-tooltip />
      <el-table-column :label="$t('common.operate')" min-width="136">
        <template #default="{ row }">
          <el-button link type="primary" :disabled="!inventory?.supported || loading || saving || installLocked" @click="openEditor(row)">
            {{ $t("common.update") }}
          </el-button>
          <el-button link type="danger" :disabled="loading || saving || installLocked" @click="removeRelay(row)">
            {{ $t("common.delete") }}
          </el-button>
        </template>
      </el-table-column>
    </el-table>
  </el-card>

  <el-dialog v-model="visible" :title="$t(previousName ? 'xray.editOutbound' : 'xray.relayAdd')"
    width="min(42rem, calc(100% - 2rem))" align-center class="hui-dialog" append-to-body
    :close-on-click-modal="!saving" :close-on-press-escape="!saving" :show-close="!saving">
    <el-form label-position="top" :disabled="saving || installLocked" @submit.prevent="save">
      <p class="hui-section-description mb-4">{{ $t("xray.relayHelp") }}</p>
      <el-form-item :label="$t('xray.name')" required>
        <el-input v-model="draft.name" maxlength="64" />
      </el-form-item>
      <el-row :gutter="12">
        <el-col :xs="24" :sm="15">
          <el-form-item :label="$t('xray.relayIPv4')" required>
            <el-input v-model="draft.ipv4" placeholder="192.0.2.10" />
          </el-form-item>
        </el-col>
        <el-col :xs="24" :sm="9">
          <el-form-item :label="$t('xray.relayUDPPort')" required>
            <el-input-number v-model="draft.port" :controls="false" :min="1" :max="65535" :precision="0" class="relay-port" />
          </el-form-item>
        </el-col>
      </el-row>
      <el-alert v-if="saveError" type="error" :closable="false" :title="saveError" />
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="visible = false">{{ $t("common.cancel") }}</el-button>
      <el-button type="primary" :loading="saving" :disabled="saving || installLocked || !draft.name.trim() || !draft.ipv4.trim() || !draft.port" @click="save">
        {{ $t("common.save") }}
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { ElMessage, ElMessageBox } from "element-plus";
import { useI18n } from "vue-i18n";
import RouteIcon from "@/components/RouteIcon.vue";
import { relayEndpoint } from "./relay-endpoint";
import {
  addFixedUDPRelayApi,
  deleteFixedUDPRelayApi,
  listFixedUDPRelaysApi,
  updateFixedUDPRelayApi,
  waitForHysteria2Job,
  type FixedUDPRelay,
  type FixedUDPRelayInventory,
  type Hysteria2ApplyResult,
} from "@/api/config";

const props = defineProps<{ installLocked: boolean }>();
const { t } = useI18n();
const previousName = ref("");
const inventory = ref<FixedUDPRelayInventory>();
const loading = ref(false);
const loadFailed = ref(false);
const visible = ref(false);
const saving = ref(false);
const saveError = ref("");
const draft = reactive({ name: "", ipv4: "", port: undefined as number | undefined });
let pageClosed = false;

onBeforeUnmount(() => { pageClosed = true; });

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
  const [ipv4 = "", port] = relay?.addr.split(":") ?? [];
  Object.assign(draft, { name: relay?.name ?? "", ipv4, port: port ? Number(port) : undefined });
  saveError.value = "";
  visible.value = true;
};

const save = async () => {
  const name = draft.name.trim();
  if (props.installLocked || saving.value || !inventory.value?.supported || !name) return;
  const addr = relayEndpoint(draft.ipv4, draft.port);
  if (!addr) {
    saveError.value = t("xray.relayEndpointRequired");
    return;
  }
  const relay = { name, addr };
  await applyRelayChange(() => previousName.value
    ? updateFixedUDPRelayApi(previousName.value, relay)
    : addFixedUDPRelayApi(relay));
};

const removeRelay = async (relay: FixedUDPRelay) => {
  try {
    await ElMessageBox.confirm(t("xray.deleteConfirm", { name: relay.name }), t("common.confirm"), { type: "warning" });
  } catch {
    return;
  }
  if (pageClosed || props.installLocked || saving.value) return;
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
.relay-port { width: 100%; }
</style>
