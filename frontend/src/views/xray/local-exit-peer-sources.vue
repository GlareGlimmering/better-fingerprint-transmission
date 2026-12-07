<template>
  <el-form-item :label="$t('xray.peerSources')">
    <div class="peer-sources">
      <ul v-if="sources.length" class="peer-sources-list">
        <li v-for="source in sources" :key="source">
          <code>{{ source }}</code>
          <el-button link type="danger" @click="remove(source)">{{ $t("common.delete") }}</el-button>
        </li>
      </ul>
      <div class="peer-source-input">
        <el-input
          :model-value="pending"
          :aria-label="$t('xray.peerSources')"
          placeholder="192.168.50.10"
          @update:model-value="edit"
          @keydown.enter.prevent.stop="add"
        />
        <el-button :disabled="!pending.trim()" @click="add">{{ $t("xray.peerSourceAdd") }}</el-button>
      </div>
      <el-alert v-if="error" type="error" :closable="false" :title="$t('xray.' + error)" />
    </div>
  </el-form-item>
</template>

<script setup lang="ts">
import { addPeerSource, type PeerSourceError } from "./local-exit-peer-sources";

const props = defineProps<{ sources: string[]; pending: string; error?: PeerSourceError }>();
const emit = defineEmits<{
  (event: "update:sources", value: string[]): void;
  (event: "update:pending", value: string): void;
  (event: "update:error", value: PeerSourceError | undefined): void;
}>();

function edit(value: string) {
  emit("update:pending", value);
  emit("update:error", undefined);
}

function add() {
  if (!props.pending.trim()) return;
  const result = addPeerSource(props.sources, props.pending);
  if ("error" in result) {
    emit("update:error", result.error);
    return;
  }
  emit("update:sources", result.sources);
  edit("");
}

function remove(source: string) {
  emit("update:sources", props.sources.filter(value => value !== source));
  emit("update:error", undefined);
}
</script>

<style scoped>
.peer-sources { display: grid; gap: .75rem; width: 100%; }
.peer-sources-list { margin: 0; padding: 0; list-style: none; }
.peer-sources-list li, .peer-source-input { display: flex; align-items: center; gap: .5rem; }
.peer-sources-list li { justify-content: space-between; }
</style>
