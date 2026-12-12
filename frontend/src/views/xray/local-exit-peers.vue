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
    <div class="local-exit-body">
      <dl v-if="inventory?.keySet" class="exit-connection">
        <div>
          <dt>BFT Exit IP:Port</dt>
          <dd>
            <button v-if="inventory.target" type="button" class="hui-edit-value"
              :aria-label="$t('common.copy') + ' ' + inventory.target" @click="copyValue(inventory.target)">
              <code>{{ inventory.target }}</code>
            </button>
            <span v-else>—</span>
          </dd>
        </div>
        <div class="exit-key">
          <dt>{{ $t("xray.localExitPublicKey") }}</dt>
          <dd class="key-actions">
            <span class="key-mask" aria-hidden="true">••••••••••••••••</span>
            <el-button :loading="copying" :disabled="saving || loading" @click="copyKey">{{ $t("xray.localExitCopyKey") }}</el-button>
            <el-button :disabled="!canEdit || copying" @click="rotateKey">{{ $t("xray.localExitRotateKey") }}</el-button>
          </dd>
        </div>
      </dl>
      <ul v-loading="loading && !inventory" class="peer-list">
        <li v-for="peer in inventory?.peers ?? []" :key="peer.id" class="peer-entry">
          <header>
            <button type="button" class="hui-edit-value" :disabled="saving" @click="open(peer)">
              <RouteIcon kind="relay-local" /> {{ peer.name }}
            </button>
            <el-button link type="danger" :disabled="!canEdit" @click="remove(peer)">{{ $t("common.delete") }}</el-button>
          </header>
          <dl>
            <div>
              <dt>{{ $t("xray.peerTunnelAddress") }}</dt>
              <dd><button type="button" class="hui-edit-value" :aria-label="$t('common.copy') + ' ' + peer.tunnelIPv4" @click="copyValue(peer.tunnelIPv4)"><code>{{ peer.tunnelIPv4 }}</code></button></dd>
            </div>
            <div>
              <dt>{{ $t("xray.peerSources") }}</dt>
              <dd>
                <button type="button" class="source-blocks hui-edit-value" :disabled="saving" @click="open(peer)">
                  <code v-for="source in (peer.sources ?? [])" :key="source">{{ source }}</code>
                  <span v-if="!peer.sources?.length">—</span>
                </button>
              </dd>
            </div>
          </dl>
        </li>
      </ul>
    </div>
  </el-card>
  <LocalExitPeerEditor v-model:visible="visible" :peer="editing" :saving="saving" :save-error="error"
    :unavailable-reason="inventory?.ready ? '' : inventory?.reason || $t('xray.localExitUnavailable')" @save="save" />
</template>

<script setup lang="ts">
import { confirmDelete } from "@/utils/confirm-delete";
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

const { t } = useI18n();
const inventory = ref<LocalExitInventory>();
const loading = ref(false);
const loadFailed = ref(false);
const saving = ref(false);
const visible = ref(false);
const error = ref("");
const editing = ref<LocalExitPeer>();
const copying = ref(false);
const canEdit = computed(() => inventory.value?.ready && !loading.value && !saving.value);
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
  if (saving.value || (!peer && !canEdit.value)) return;
  editing.value = peer;
  error.value = "";
  visible.value = true;
}
function save(draft: LocalExitPeerDraft) {
  const id = editing.value?.id;
  return change(() => saveLocalExitPeerApi(draft, id));
}
async function remove(peer: LocalExitPeer) {
  if (!await confirmDelete(t, t("common.delete"), peer.name)) return;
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
.exit-connection { display: grid; grid-template-columns: minmax(0, 1fr); gap: 12px; padding: 16px; margin: 0 0 16px; background: var(--hui-canvas); border-radius: var(--hui-radius-md); }
.exit-key { grid-column: 1 / -1; padding-top: 12px; border-top: 1px solid var(--hui-border); }
.key-actions, .source-blocks { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.key-mask { color: var(--hui-muted); letter-spacing: .13em; padding-inline: 8px; user-select: none; }
.key-actions .el-button + .el-button { margin: 0; }
dt { font-size: .82rem; color: var(--hui-muted); }
dd { margin: 4px 0 0; }
.peer-list { display: grid; gap: 12px; padding: 0; margin: 0; list-style: none; }
.peer-entry { border: 1px solid var(--hui-border); border-radius: var(--hui-radius-md); padding: 12px 16px; }
.peer-entry header { display: flex; justify-content: space-between; align-items: center; gap: 8px; }
.peer-entry dl { display: grid; grid-template-columns: minmax(9rem, 1fr) minmax(0, 3fr); gap: 16px; margin: 8px 0 0; }
.source-blocks code { padding: 4px 8px; border-radius: var(--hui-radius-sm); background: var(--hui-hover); }
@media (width < 600px) { .peer-entry dl { grid-template-columns: 1fr; } }
</style>
