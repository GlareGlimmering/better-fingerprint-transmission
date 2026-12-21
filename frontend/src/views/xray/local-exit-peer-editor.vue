<template>
  <el-dialog
    :model-value="visible"
    :title="$t(peer ? 'xray.localPeerEdit' : 'xray.localPeerAdd')"
    width="min(34rem, calc(100% - 2rem))"
    align-center append-to-body class="hui-dialog"
    :close-on-click-modal="!saving" :close-on-press-escape="!saving" :show-close="!saving"
    @update:model-value="emit('update:visible', $event)"
  >
    <p v-if="impact" class="hui-section-description mb-3">{{ impact }}</p>
    <el-form label-position="top" :disabled="saving || !!unavailableReason" @submit.prevent="submit">
      <el-form-item :label="$t('xray.peerDeviceName')">
        <el-input v-model="draft.name" maxlength="48" :placeholder="$t('xray.peerAutoName')" />
      </el-form-item>
      <el-form-item v-if="peer">
        <el-switch v-model="replaceLocalKey" :active-text="t('xray.replaceLocalKey')" @change="draft.publicKey = ''" />
      </el-form-item>
      <el-form-item v-if="!peer || replaceLocalKey" :label="$t('xray.peerLocalPublicKey')" required>
        <el-input v-model="draft.publicKey" type="password" autocomplete="new-password" spellcheck="false" />
        <p v-if="peer" class="hui-section-description">{{ t("xray.replaceLocalKeyHelp") }}</p>
      </el-form-item>
      <el-form-item v-if="peer?.tunnelIPv4" :label="$t('xray.peerTunnelAddress')">
        <el-input v-model.trim="draft.requestedIPv4" :disabled="saving" class="hui-copy-value">
          <template #append>
            <el-button @click="copyTunnelIPv4">{{ $t("common.copy") }}</el-button>
          </template>
        </el-input>
        <small class="hui-section-description">{{ t("xray.tunnelEditHelp", { tunnel }) }}</small>
      </el-form-item>
      <el-form-item>
        <el-switch v-model="draft.allowSSH" :active-text="t('xray.peerSSH')" />
        <small class="hui-section-description">{{ t("xray.peerSSHHelp") }}</small>
      </el-form-item>
      <LocalExitPeerSources v-model:sources="draft.sources" v-model:pending="pending" v-model:error="error" />
      <div v-if="peer" class="rotate-panel">
        <span>{{ t("xray.peerRotateNote") }}</span>
        <el-button plain type="danger" :disabled="saving || replaceLocalKey" @click="emit('rotate')">{{ t("xray.exitKeyRotate") }}</el-button>
      </div>
      <el-alert v-if="unavailableReason" type="info" :closable="false" :title="unavailableReason" />
      <el-alert v-if="saveError" type="error" :closable="false" :title="saveError" />
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="emit('update:visible', false)">{{ $t("common.cancel") }}</el-button>
      <el-button type="primary" :loading="saving" :disabled="saving || !!unavailableReason || ((!peer || replaceLocalKey) && !draft.publicKey.trim())" @click="submit">
        {{ $t("common.save") }}
      </el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { reactive, ref, watch } from "vue";
import { ElMessage } from "element-plus";
import { useI18n } from "vue-i18n";
import { copyText } from "@/utils/clipboard";
import LocalExitPeerSources from "./local-exit-peer-sources.vue";
import { preparePeerSources, type PeerSourceError } from "./local-exit-peer-sources";

type PeerDraft = { allowSSH: boolean; requestedIPv4?: string; name: string; publicKey: string; sources: string[] };
type SavedPeer = Omit<PeerDraft, "allowSSH"> & { allowSSH?: boolean; tunnelIPv4: string };
const props = defineProps<{ visible: boolean; tunnel?: string; saving: boolean; impact?: string; saveError?: string; unavailableReason?: string; peer?: SavedPeer }>();
const emit = defineEmits<{
  (event: "update:visible", visible: boolean): void;
  (event: "rotate"): void;
  (event: "save", peer: PeerDraft): void;
}>();
const draft = reactive<PeerDraft>({ allowSSH: false, name: "", publicKey: "", sources: [] });
const { t } = useI18n();
const replaceLocalKey = ref(false);
const pending = ref("");
const error = ref<PeerSourceError>();

watch(() => props.visible, visible => {
  replaceLocalKey.value = false;
  draft.publicKey = "";
  if (!visible) return;
  const peer = props.peer;
  Object.assign(draft, { allowSSH: peer?.allowSSH === true, requestedIPv4: peer?.tunnelIPv4, name: peer?.name ?? "", publicKey: "", sources: [...(peer?.sources ?? [])] });
  pending.value = "";
  error.value = undefined;
}, { immediate: true });

async function copyTunnelIPv4() {
  const address = draft.requestedIPv4;
  if (!address) return;
  if (await copyText(address)) ElMessage.success(t("common.copySuccess"));
  else ElMessage.error(t("xray.localExitCopyFailed"));
}

function submit() {
  const publicKey = props.peer && !replaceLocalKey.value ? "" : draft.publicKey.trim();
  if (props.saving || props.unavailableReason || ((!props.peer || replaceLocalKey.value) && !publicKey)) return;
  const result = preparePeerSources(draft.sources, pending.value);
  if ("error" in result) {
    error.value = result.error;
    return;
  }
  error.value = undefined;
  draft.sources = result.sources;
  pending.value = "";
  emit("save", { allowSSH: draft.allowSSH, requestedIPv4: draft.requestedIPv4, name: draft.name.trim(), publicKey, sources: [...result.sources] });
}
</script>

<style scoped>
.rotate-panel { display:flex; align-items:center; justify-content:space-between; gap:.75rem; padding-top:1rem; margin:1rem 0; border-top:1px solid var(--hui-border); font-size:.82rem; color:var(--hui-muted); line-height:1.5; }
@media (width < 480px) { .rotate-panel { align-items:stretch; flex-direction:column } }
</style>
