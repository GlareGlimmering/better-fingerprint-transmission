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
      :title="inventory.reason || $t('xray.localExitUnavailable')">
      <p v-if="!inventory.keySet">{{ t("xray.localExitSetupGuide") }} <code>sudo bft setup-local-exit --check</code></p>
      <p v-if="!inventory.keySet"><code>sudo bft setup-local-exit</code></p>
    </el-alert>
    <el-alert v-if="!visible && error" type="error" :closable="false" :title="error" />
    <div class="local-exit-body">
      <section v-if="inventory?.target" class="exit-connection">
        <div>
          <h3>{{ t("xray.relayLocalTarget") }}</h3>
          <small>{{ t("xray.forLocal") }}</small>
        </div>
        <button type="button" class="target-copy" :aria-label="t('common.copy') + ' ' + inventory.target" @click="copyValue(inventory.target)">
          <code>{{ inventory.target }}</code><i-ep-copy-document />
        </button>
      </section>
      <p v-if="inventory?.ready && !inventory.peers.length" class="empty">{{ t('xray.peerEmpty') }}</p>
      <ul v-loading="loading && !inventory" class="peer-list">
        <li v-for="peer in inventory?.peers ?? []" :key="peer.id" class="peer-entry">
          <header>
            <button type="button" class="hui-edit-value" :disabled="saving" @click="open(peer)">
              <RouteIcon kind="relay-local" /> {{ peer.name }}
            </button>
            <el-button link type="danger" :disabled="!canEdit" @click="remove(peer)">{{ $t("common.delete") }}</el-button>
          </header>
          <div class="handoff">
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
          <div class="setup">
            <el-button type="primary" plain :loading="copying === peer.id" :disabled="!!copying || saving || loading"
              :title="t('xray.setupCopy')" @click="copySetup(peer)">
              <i-ep-check v-if="copied === peer.id" /><i-ep-copy-document v-else />
              {{ t("xray.exitSetupLabel") }}
            </el-button>
            <small>{{ t("xray.forLocal") }}</small>
          </div>
          </div>
        </li>
      </ul>
      <p v-if="inventory?.keySet" class="hui-section-description footnote">{{ t("xray.localStorage") }} {{ t("xray.noHandshake") }}</p>
    </div>
  </el-card>
  <LocalExitPeerEditor v-model:visible="visible" :peer="editing" @rotate="rotateKey" :saving="saving" :save-error="error"
    :impact="editing ? impact(editing.id) : t('xray.restartImpact')"
    :unavailable-reason="inventory?.ready ? '' : inventory?.reason || $t('xray.localExitUnavailable')" @save="save" />
</template>

<script setup lang="ts">
import { confirmDelete } from "@/utils/confirm-delete";
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { ElMessage, ElMessageBox } from "element-plus";
import { useI18n } from "vue-i18n";
import {
  copyLocalExitSetupApi, rotateLocalExitKeyApi, deleteLocalExitPeerApi, listLocalExitPeersApi, saveLocalExitPeerApi, waitForHysteria2Job,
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
const copying = ref("");
const copied = ref("");
let feedback: number | undefined;
onBeforeUnmount(() => window.clearTimeout(feedback));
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
function impact(id: string) {
  const users = inventory.value?.bindings?.[id.toLowerCase()] ?? [];
  return t("xray.impact", {count:users.length, users:users.join(", ") || "—"});
}
async function remove(peer: LocalExitPeer) {
  if (!await confirmDelete(t, t("common.delete"), peer.name, impact(peer.id) + " " + t("xray.restartImpact"))) return;
  await change(() => deleteLocalExitPeerApi(peer.id));
}
async function copyValue(value: string) {
  if (await copyText(value)) ElMessage.success(t("common.copySuccess"));
  else ElMessage.error(t("xray.localExitCopyFailed"));
}
async function copySetup(peer: LocalExitPeer) {
  if (copying.value || saving.value) return;
  copying.value = peer.id;
  try {
    const { data } = await copyLocalExitSetupApi(peer.id);
    if (pageClosed) return;
    if (!await copyText(data.setup)) throw new Error();
    copied.value = peer.id;
    window.clearTimeout(feedback);
    feedback = window.setTimeout(() => { copied.value = ""; }, 1600);
    ElMessage.success(t("common.copySuccess"));
  } catch {
    ElMessage.error(t("xray.localExitCopyFailed"));
  } finally {
    copying.value = "";
  }
}
async function rotateKey() {
  const peer = editing.value;
  if (!peer || !canEdit.value || copying.value) return;
  const warning = inventory.value?.legacyIDs?.includes(peer.id) ? " " + t("xray.restartImpact") : "";
  try {
    await ElMessageBox.confirm(t("xray.localExitRotateConfirm", { name: peer.name }) + warning,
      t("xray.exitKeyRotate"), { type: "warning", customClass: "hui-delete-confirm", autofocus: false,
        confirmButtonClass: "hui-delete-button", confirmButtonText: t("xray.exitKeyRotate"), cancelButtonText: t("common.cancel") });
  } catch { return; }
  if (visible.value && editing.value?.id === peer.id) await change(() => rotateLocalExitKeyApi(peer.id), true);
}
async function change(request: () => Promise<{ data: Hysteria2ApplyResult }>, rotating = false) {
  if (!canEdit.value || pageClosed) return;
  saving.value = true;
  error.value = "";
  try {
    const { data } = await request();
    const result = await waitForHysteria2Job(data, () => pageClosed);
    if (pageClosed) return;
    if (result.state === "succeeded") {
      if (!rotating) visible.value = false;
      copied.value = "";
      ElMessage.success(t(rotating ? "xray.keyRotated" : "hysteria.configApplied"));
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
.local-exit-body { line-height: 1.5; font-family: var(--hui-font-sans); }
.exit-connection,.peer-entry header,.handoff { display:flex; align-items:center; justify-content:space-between; gap:1rem; flex-wrap:wrap; }
.exit-connection,.peer-entry { padding:1rem 1.15rem; border-radius:.65rem; border:1px solid var(--hui-border); }
.exit-connection { background:var(--hui-canvas); margin-bottom:1rem; }
h3,.peer-entry header button { font-weight:600; font-size:1rem; margin:0; overflow-wrap:anywhere; }
small,dt,.empty,.footnote { color:var(--hui-muted); font-size:.82rem; }
code { font-family:var(--hui-font-mono); font-variant-numeric:tabular-nums; }
.target-copy,.setup :deep(.el-button span),.source-blocks {display:inline-flex; align-items:center; gap:.5rem; flex-wrap:wrap}
.target-copy { border:1px solid var(--hui-border); color:var(--el-color-primary); border-radius:.4rem; background:var(--el-bg-color); padding:.55rem .8rem; cursor:pointer; }
.target-copy:hover,.source-blocks code {background:var(--hui-hover)}
.peer-list { display:grid; gap:.8rem; padding:0; margin:0; list-style:none; }
.handoff {margin-top:.8rem; padding-top:.8rem; border-top:1px solid var(--hui-border)}
.handoff dl {flex:1; display:grid; grid-template-columns:minmax(9rem,1fr) minmax(0,2fr); gap:1rem; margin:0}
dd {margin:.3rem 0 0}
.setup {display:grid; gap:.25rem; text-align:center}
.source-blocks code {padding:.25rem .45rem; border-radius:.4rem}
.footnote,.empty {margin-top:1rem}
@media (width < 660px) {
  .handoff dl {grid-template-columns:1fr}
  .setup,.target-copy {width:100%;justify-content:center}
  .setup .el-button,.target-copy {min-height:44px}
}
</style>
