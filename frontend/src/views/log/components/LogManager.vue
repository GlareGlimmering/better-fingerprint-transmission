<template>
  <div class="hui-page hui-workspace log-page">
    <header class="hui-page-heading">
      <div><h1>{{ $t("route.log") }}</h1><p>{{ $t("xray.logsHint") }}</p></div>
    </header>
    <div class="usage-grid" v-loading="usageLoading">
        <div v-for="item in usageItems" :key="item.type" class="hui-surface usage-item">
          <span>{{ typeLabel(item.type) }}</span>
          <strong v-if="!item.error">{{ item.human }}</strong>
          <el-text v-else type="danger">{{ item.error }}</el-text>
        </div>
        <div class="hui-surface usage-item total">
          <span>{{ $t("log.totalUsage") }}</span>
          <strong>{{ usage.human }}</strong>
          <el-text v-if="!usage.complete" type="warning">
            {{ $t("log.partialUsage") }}
          </el-text>
        </div>
    </div>

    <el-card shadow="never" class="hui-panel log-panel">
      <div class="toolbar">
        <el-radio-group v-model="logType" @change="handleTypeChange">
          <el-radio-button label="system">{{ $t("log.system") }}</el-radio-button>
          <el-radio-button label="hysteria2">{{ $t("log.hysteria2") }}</el-radio-button>
          <el-radio-button label="access">{{ $t("log.access") }}</el-radio-button>
        </el-radio-group>

        <div class="toolbar-actions">
          <label class="toolbar-toggle">
            {{ $t("log.autoRefresh") }}
            <el-switch v-model="autoRefresh" :aria-label="$t('log.autoRefresh')" @change="syncTimer" />
          </label>
          <el-button @click="togglePaused">
            {{ paused ? $t("log.resume") : $t("log.pause") }}
          </el-button>
          <el-button class="refresh-button" :aria-disabled="loading" @click="refreshNow">
            <span>{{ $t("common.refresh") }}</span>
            <i-ep-refresh-right aria-hidden="true" class="refresh-indicator" :class="{ 'is-spinning': autoRefreshActive || loading }" />
          </el-button>
          <label class="toolbar-toggle">
            {{ $t("log.autoScroll") }}
            <el-switch v-model="autoScroll" :aria-label="$t('log.autoScroll')" />
          </label>
          <el-button @click="handleExport">{{ $t("common.export") }}</el-button>
          <el-button type="danger" plain @click="confirmClear(logType)">
            {{ $t("log.clearCurrent") }}
          </el-button>
          <el-button type="danger" plain @click="confirmClear('all')">
            {{ $t("log.clearAll") }}
          </el-button>
        </div>
      </div>

      <el-alert
        v-if="!exists"
        :title="$t('log.notCreated')"
        type="info"
        :closable="false"
        show-icon
        class="log-alert"
      />
      <div ref="logViewport" class="log-viewport">
        <pre><template v-for="(parts, index) in renderedLines" :key="index"><span
          v-for="(part, partIndex) in parts" :key="partIndex" :class="part.tone && 'log-' + part.tone">{{ part.text }}</span>{{ index + 1 < renderedLines.length ? "\n" : "" }}</template></pre>
      </div>
    </el-card>
  </div>
</template>

<script setup lang="ts">
import { clearLogApi, exportLogApi, logStreamApi, logUsageApi } from "@/api/log";
import { LogType, LogUsageSummaryVo, LogUsageVo } from "@/api/log/types";
import { useI18n } from "vue-i18n";
import { logParts } from "./log-fields";

const props = withDefaults(defineProps<{ initialType?: LogType }>(), {
  initialType: "system",
});
const { t } = useI18n();
const emptyUsage = (): LogUsageSummaryVo => ({
  logs: [],
  bytes: 0,
  human: "0 B",
  complete: true,
});

const logType = ref<LogType>(props.initialType);
const lines = ref<string[]>([]);
const cursor = ref("");
const exists = ref(true);
const loading = ref(false);
const usageLoading = ref(false);
const autoRefresh = ref(true);
const paused = ref(false);
const autoScroll = ref(true);
const usage = ref<LogUsageSummaryVo>(emptyUsage());
const logViewport = ref<HTMLElement>();
let timer: number | undefined;
let requestInFlight = false;

const usageItems = computed<LogUsageVo[]>(() => usage.value.logs || []);
const renderedLines = computed(() => lines.value.map(logParts));
const autoRefreshActive = computed(() => autoRefresh.value && !paused.value);
const typeLabel = (type: LogType) => t(`log.${type}`);

const scrollToBottom = async () => {
  if (!autoScroll.value) return;
  await nextTick();
  if (logViewport.value) logViewport.value.scrollTop = logViewport.value.scrollHeight;
};

const fetchLines = async (reset = false) => {
  if (requestInFlight) return;
  requestInFlight = true;
  loading.value = true;
  try {
    if (reset) {
      cursor.value = "";
      lines.value = [];
    }
    const { data } = await logStreamApi({
      type: logType.value,
      cursor: cursor.value || undefined,
      limit: 200,
    });
    exists.value = data.exists;
    if (data.reset) lines.value = [];
    if (data.lines?.length) lines.value = [...lines.value, ...data.lines].slice(-200);
    cursor.value = data.cursor || "";
    await scrollToBottom();
  } finally {
    loading.value = false;
    requestInFlight = false;
  }
};

const fetchUsage = async () => {
  usageLoading.value = true;
  try {
    const { data } = await logUsageApi();
    usage.value = data;
  } finally {
    usageLoading.value = false;
  }
};

const stopTimer = () => {
  if (timer !== undefined) {
    window.clearInterval(timer);
    timer = undefined;
  }
};

const syncTimer = () => {
  stopTimer();
  if (autoRefreshActive.value) {
    timer = window.setInterval(() => {
      void fetchLines(false).catch(() => undefined);
    }, 2000);
  }
};

const togglePaused = () => {
  paused.value = !paused.value;
  syncTimer();
};

const refreshNow = async () => {
  if (loading.value || usageLoading.value) return;
  await fetchLines(false);
  await fetchUsage();
};

const handleTypeChange = async () => fetchLines(true);

const confirmClear = async (type: LogType | "all") => {
  const message = type === "all" ? t("log.clearAllConfirm") : t("log.clearConfirm");
  try {
    await ElMessageBox.confirm(message, t("common.confirm"), {
      type: "warning",
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel"),
    });
  } catch {
    return;
  }
  const { data } = await clearLogApi(type);
  usage.value = data;
  await fetchLines(true);
  ElMessage.success(t("common.success"));
};

const handleExport = async () => {
  const option = { system: 0, hysteria2: 1, access: 2 }[logType.value];
  const response = await exportLogApi({ option });
  const blob = new Blob([response.data], { type: "application/octet-stream" });
  const url = window.URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  const disposition = response.headers["content-disposition"] || "";
  anchor.download = disposition.split("attachment; filename=")[1] || `${logType.value}.log`;
  anchor.click();
  window.URL.revokeObjectURL(url);
};

onMounted(async () => {
  await Promise.allSettled([fetchLines(true), fetchUsage()]);
  syncTimer();
});
onActivated(syncTimer);
onDeactivated(stopTimer);
onBeforeUnmount(stopTimer);
</script>

<style lang="scss" scoped>
.usage-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
}

.usage-item {
  display: grid;
  align-content: start;
  gap: 7px;
  padding: 14px 16px;
  color: var(--hui-muted);
  overflow-wrap: anywhere;

  strong { color: var(--hui-ink); font-size: 24px; font-weight: 740; }
  &.total { background: var(--hui-accent-soft); }
}

.toolbar,
.toolbar-actions,
.toolbar-toggle {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.toolbar { margin-bottom: 14px; gap: 10px 16px; }
.toolbar-actions .el-button { margin-left: 0; }
.refresh-button :deep(> span) { gap: 6px; }
.refresh-indicator { flex: none; font-size: 15px; }
.refresh-indicator.is-spinning { animation: log-refresh-spin 1.5s linear infinite; }
@keyframes log-refresh-spin {
  to { transform: rotate(360deg); }
}
@media (prefers-reduced-motion: reduce) {
  .refresh-indicator.is-spinning { animation: none; }
}
.toolbar-toggle { color: var(--hui-muted); font-size: 13px; }
.log-alert { margin-bottom: 12px; }
.log-viewport {
  --log-field: #6b459c;
  --log-level: #157047;
  --log-message: #155e54;
  --log-address: #145a8a;
  --log-value: #546d71;
  --log-warning: #895512;
  --log-error: #962e37;
  height: clamp(280px, 60vh, 620px);
  overflow: auto;
  padding: 14px;
  color: var(--hui-ink);
  background: var(--hui-canvas);
  border: 1px solid var(--hui-border);
  border-radius: var(--hui-radius-sm);
}
:global(html.dark .log-viewport) {
  --log-field: #c6a6f5;
  --log-level: #a1de87;
  --log-message: #90ddbd;
  --log-address: #8bd3fb;
  --log-value: #b0bac6;
  --log-warning: #f6c674;
  --log-error: #ff989f;
}
.log-field { color: var(--log-field); }
.log-level { color: var(--log-level); }
.log-message { color: var(--log-message); }
.log-address { color: var(--log-address); }
.log-value { color: var(--log-value); }
.log-warning { color: var(--log-warning); }
.log-error { color: var(--log-error); }

pre {
  min-height: 100%;
  margin: 0;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font-family: "IBM Plex Mono", Consolas, Menlo, monospace;
  font-size: 13px;
  line-height: 1.55;
}

@media (width <= 720px) {
  .toolbar :deep(.el-radio-group) {
    display: grid;
    width: 100%;
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
  .toolbar :deep(.el-radio-button__inner) {
    width: 100%;
    padding-inline: 5px;
    white-space: normal;
    line-height: 1.2;
  }
  .usage-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .usage-item { padding: 11px 12px; }
  .usage-item strong { font-size: 20px; }
}
</style>
