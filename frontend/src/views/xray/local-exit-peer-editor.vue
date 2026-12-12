<template>
  <el-dialog
    :model-value="visible"
    :title="$t(peer ? 'xray.localPeerEdit' : 'xray.localPeerAdd')"
    width="min(34rem, calc(100% - 2rem))"
    align-center append-to-body class="hui-dialog"
    :close-on-click-modal="!saving" :close-on-press-escape="!saving" :show-close="!saving"
    @update:model-value="emit('update:visible', $event)"
  >
    <el-form label-position="top" :disabled="saving || !!unavailableReason" @submit.prevent="submit">
      <el-form-item :label="$t('xray.peerDeviceName')">
        <el-input v-model="draft.name" maxlength="48" :placeholder="$t('xray.peerAutoName')" />
      </el-form-item>
      <el-form-item :label="$t('xray.peerLocalPublicKey')" required>
        <el-input v-model="draft.publicKey" autocomplete="off" />
      </el-form-item>
      <el-form-item v-if="peer?.tunnelIPv4" :label="$t('xray.peerTunnelAddress')">
        <el-input :model-value="peer.tunnelIPv4" readonly>
          <template #append>
            <el-button @click="copyTunnelIPv4">{{ $t("common.copy") }}</el-button>
          </template>
        </el-input>
      </el-form-item>
      <LocalExitPeerSources v-model:sources="draft.sources" v-model:pending="pending" v-model:error="error" />
      <el-alert v-if="unavailableReason" type="info" :closable="false" :title="unavailableReason" />
      <el-alert v-if="saveError" type="error" :closable="false" :title="saveError" />
    </el-form>
    <template #footer>
      <el-button :disabled="saving" @click="emit('update:visible', false)">{{ $t("common.cancel") }}</el-button>
      <el-button type="primary" :loading="saving" :disabled="saving || !!unavailableReason || !draft.publicKey.trim()" @click="submit">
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

type PeerDraft = { name: string; publicKey: string; sources: string[] };
type SavedPeer = PeerDraft & { tunnelIPv4: string };
const props = defineProps<{ visible: boolean; saving: boolean; saveError?: string; unavailableReason?: string; peer?: SavedPeer }>();
const emit = defineEmits<{
  (event: "update:visible", visible: boolean): void;
  (event: "save", peer: PeerDraft): void;
}>();
const draft = reactive<PeerDraft>({ name: "", publicKey: "", sources: [] });
const { t } = useI18n();
const pending = ref("");
const error = ref<PeerSourceError>();

watch(() => props.visible, visible => {
  if (!visible) return;
  const peer = props.peer;
  Object.assign(draft, { name: peer?.name ?? "", publicKey: peer?.publicKey ?? "", sources: [...(peer?.sources ?? [])] });
  pending.value = "";
  error.value = undefined;
}, { immediate: true });

async function copyTunnelIPv4() {
  const address = props.peer?.tunnelIPv4;
  if (!address) return;
  if (await copyText(address)) ElMessage.success(t("common.copySuccess"));
  else ElMessage.error(t("xray.localExitCopyFailed"));
}

function submit() {
  const publicKey = draft.publicKey.trim();
  if (props.saving || props.unavailableReason || !publicKey) return;
  const result = preparePeerSources(draft.sources, pending.value);
  if ("error" in result) {
    error.value = result.error;
    return;
  }
  error.value = undefined;
  draft.sources = result.sources;
  pending.value = "";
  emit("save", { name: draft.name.trim(), publicKey, sources: [...result.sources] });
}
</script>
