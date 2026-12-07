<template>
  <el-card shadow="never" class="hui-panel local-exit">
    <template #header>
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h2 class="hui-section-title"><RouteIcon kind="relay-local" />{{ $t("xray.localExitTitle") }}</h2>
        <div>
          <el-button :disabled="loading || saving" @click="load">{{ $t("common.refresh") }}</el-button>
          <el-button type="primary" :disabled="!canEdit" @click="open()">{{ $t("xray.localPeerAdd") }}</el-button>
        </div>
      </div>
    </template>
    <el-alert v-if="loadFailed" type="error" :closable="false" :title="$t('xray.relayLoadFailed')" />
    <el-alert v-else-if="inventory && !inventory.ready" type="info" :closable="false"
      :title="inventory.reason || $t('xray.localExitUnavailable')" />
    <el-alert v-if="!visible && error" type="error" :closable="false" :title="error" />
    <el-descriptions v-if="inventory?.keySet" :column="1" class="local-exit-config">
      <el-descriptions-item :label="$t('xray.localExitIPv4')">
        <el-button v-if="targetIPv4" text @click="copyValue(targetIPv4)"><code>{{ targetIPv4 }}</code></el-button>
      </el-descriptions-item>
      <el-descriptions-item :label="$t('xray.localExitUDPPort')">
        <el-button v-if="targetPort" text @click="copyValue(targetPort)"><code>{{ targetPort }}</code></el-button>
      </el-descriptions-item>
      <el-descriptions-item :label="$t('xray.localExitPublicKey')">
        <div class="key-actions">
          <el-input type="password" model-value="••••••••••••••••" readonly
            :aria-label="$t('xray.localExitPublicKey')" />
          <el-button :loading="copying" :disabled="saving || loading" @click="copyKey">{{ $t("xray.localExitCopyKey") }}</el-button>
          <el-button :disabled="!canEdit || copying" @click="rotateKey">{{ $t("xray.localExitRotateKey") }}</el-button>
        </div>
      </el-descriptions-item>
    </el-descriptions>
    <el-table v-loading="loading" :data="inventory?.peers ?? []" class="hui-table">
      <el-table-column prop="name" :label="$t('xray.peerDeviceName')" min-width="140" show-overflow-tooltip>
        <template #default="{ row }"><RouteIcon kind="relay-local" />{{ row.name }}</template>
      </el-table-column>
      <el-table-column :label="$t('xray.peerTunnelAddress')" min-width="155">
        <template #default="{ row }">
          <el-button text :aria-label="$t('common.copy') + ' ' + row.tunnelIPv4" @click="copyValue(row.tunnelIPv4)">
            <code>{{ row.tunnelIPv4 }}</code>
          </el-button>
        </template>
      </el-table-column>
      <el-table-column :label="$t('xray.peerSources')" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">{{ row.sources.join(", ") }}</template>
      </el-table-column>
      <el-table-column :label="$t('common.operate')" min-width="135">
        <template #default="{ row }">
          <el-button link type="primary" :disabled="!canEdit" @click="open(row)">{{ $t("common.update") }}</el-button>
          <el-button link type="danger" :disabled="!canEdit" @click="remove(row)">{{ $t("common.delete") }}</el-button>
        </template>
      </el-table-column>
    </el-table>
  </el-card>
  <LocalExitPeerEditor v-model:visible="visible" :peer="editing" :saving="saving" :save-error="error" @save="save" />
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { ElMessage, ElMessageBox } from "element-plus";
import { useI18n } from "vue-i18n";
import {
  copyLocalExitPublicKeyApi, rotateLocalExitKeyApi, deleteLocalExitPeerApi, listLocalExitPeersApi, saveLocalExitPeerApi, waitForHysteria2Job,
  type Hysteria2ApplyResult, type LocalExitInventory, type LocalExitPeer, type LocalExitPeerDraft,
} from "@/api/config";
import RouteIcon from "@/components/RouteIcon.vue";
import { copyText } from "@/utils/clipboard";
import LocalExitPeerEditor from "./local-exit-peer-editor.vue";

const props = defineProps<{ installLocked: boolean }>();
const { t } = useI18n();
const inventory = ref<LocalExitInventory>();
const loading = ref(false);
const loadFailed = ref(false);
const saving = ref(false);
const visible = ref(false);
const error = ref("");
const editing = ref<LocalExitPeer>();
const copying = ref(false);
const targetIPv4 = computed(() => inventory.value?.target?.split(":")[0] ?? "");
const targetPort = computed(() => inventory.value?.target?.split(":")[1] ?? "");
const canEdit = computed(() => inventory.value?.ready && !props.installLocked && !loading.value && !saving.value);
let pageClosed = false;
onBeforeUnmount(() => { pageClosed = true; });
onMounted(load);

async function load() {
  loading.value = true;
  loadFailed.value = false;
  try {
    ({ data: inventory.value } = await listLocalExitPeersApi());
  } catch {
    inventory.value = undefined;
    loadFailed.value = true;
  } finally {
    loading.value = false;
  }
}
function open(peer?: LocalExitPeer) {
  if (!canEdit.value) return;
  editing.value = peer;
  error.value = "";
  visible.value = true;
}
function save(draft: LocalExitPeerDraft) {
  const id = editing.value?.id;
  return change(() => saveLocalExitPeerApi(draft, id));
}
async function remove(peer: LocalExitPeer) {
  try {
    await ElMessageBox.confirm(t("xray.deleteConfirm", { name: peer.name }), t("common.confirm"), { type: "warning" });
  } catch {
    return;
  }
  await change(() => deleteLocalExitPeerApi(peer.id));
}
async function copyValue(value: string) {
  if (await copyText(value)) ElMessage.success(t("common.copySuccess"));
  else ElMessage.error(t("xray.localExitCopyFailed"));
}
async function copyKey() {
  if (copying.value || saving.value) return;
  copying.value = true;
  try {
    const { data } = await copyLocalExitPublicKeyApi();
    await copyValue(data.publicKey);
  } catch (cause) {
    ElMessage.error(cause instanceof Error ? cause.message : t("xray.localExitCopyFailed"));
  } finally {
    copying.value = false;
  }
}
async function rotateKey() {
  if (!canEdit.value || copying.value) return;
  try {
    await ElMessageBox.confirm(t("xray.localExitRotateConfirm"), t("xray.localExitRotateKey"), { type: "warning" });
  } catch {
    return;
  }
  await change(rotateLocalExitKeyApi);
}
async function change(request: () => Promise<{ data: Hysteria2ApplyResult }>) {
  if (!canEdit.value || pageClosed) return;
  saving.value = true;
  error.value = "";
  try {
    const { data } = await request();
    const result = await waitForHysteria2Job(data, () => pageClosed);
    if (pageClosed) return;
    if (result.state === "succeeded") {
      visible.value = false;
      ElMessage.success(t("hysteria.configApplied"));
      await load();
    } else {
      error.value = result.error || t("hysteria.configResultUnknown");
    }
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t("hysteria.configNotConfirmed");
  } finally {
    saving.value = false;
  }
}
</script>
<style scoped>
.local-exit { margin-top: 1rem; }
.local-exit-config { margin-block: 1rem; overflow-wrap: anywhere; }
.local-exit-config code { font-variant-numeric: tabular-nums; }
.key-actions { display: flex; align-items: center; flex-wrap: wrap; gap: .5rem; }
.key-actions .el-input { width: 12rem; max-width: 100%; }
.key-actions .el-button + .el-button { margin-inline-start: 0; }
</style>
