<template>
    <el-card shadow="never" class="hui-panel section-card">
      <template #header>
        <div class="section-header">
          <div>
            <h2 class="hui-section-title">{{ $t("xray.serviceTitle") }}</h2>
            <p class="hui-section-description">{{ $t("xray.serviceHelp") }}</p>
          </div>
          <el-button :loading="loading" :disabled="installLocked" @click="refreshStatus">{{ $t("common.refresh") }}</el-button>
        </div>
      </template>
      <el-row :gutter="16">
        <el-col :xs="24" :sm="8"><div class="status-block"><span>{{ $t("xray.running") }}</span><span class="hui-status" :class="status.running ? 'is-live' : status.runtimeReady ? '' : 'is-warning'">{{ runtimeStateLabel }}</span></div></el-col>
        <el-col :xs="24" :sm="8"><div class="status-block"><span>{{ $t("xray.activeVersion") }}</span><strong>{{ status.activeVersion || "-" }}</strong></div></el-col>
        <el-col :xs="24" :sm="8"><div class="status-block"><span>{{ $t("xray.configValid") }}</span><el-tag :type="status.configValid ? 'success' : 'warning'">{{ yesNo(status.configValid) }}</el-tag></div></el-col>
      </el-row>
      <el-alert v-if="!installLocked && (status.error || status.lastApplyError)" class="status-error" :title="status.lastApplyError || status.error" type="error" :closable="false" show-icon />
      <el-space wrap class="service-actions">
        <el-tooltip :content="$t('xray.tipInstall')">
          <el-button :type="status.versionInstalled ? 'default' : 'primary'" :loading="installLocked" :disabled="loading || installLocked || !version" @click="emit('install', version)">
            {{ $t(installFailed ? "xray.retryInstall" : "xray.installKernel") }} · {{ version }}
          </el-button>
        </el-tooltip>
        <el-tooltip v-if="!status.running" :content="status.runtimeReady ? $t('xray.tipStart') : (status.error || $t('xray.notAppliedState'))"><el-button type="success" :loading="loading" :disabled="installLocked || !status.runtimeReady" @click="runAction('start')">{{ $t("xray.startService") }}</el-button></el-tooltip>
        <template v-else>
          <el-tooltip :content="$t('xray.tipRestart')"><el-button :loading="loading" :disabled="installLocked" @click="runAction('restart')">{{ $t("xray.restartService") }}</el-button></el-tooltip>
          <el-tooltip :content="$t('xray.tipStop')"><el-button type="danger" :loading="loading" :disabled="installLocked" @click="runAction('stop')">{{ $t("xray.stopService") }}</el-button></el-tooltip>
        </template>
        <el-button @click="$router.push('/log')">{{ $t("xray.viewLogs") }}</el-button>
      </el-space>
    </el-card>
</template>

<script setup lang="ts">
import { ElMessage, ElMessageBox } from "element-plus";
import { useI18n } from "vue-i18n";
import { getXraySettingsApi, getXrayStatusApi, restartXrayApi, startXrayApi, stopXrayApi } from "@/api/xray";
import type { XrayStatus } from "@/api/xray/types";

const props = defineProps<{ installLocked: boolean; installFailed: boolean }>();
const emit = defineEmits<{ (event: "install", version: string): void }>();
const { t } = useI18n();
const loading = ref(false);
const version = ref("");
const status = reactive<XrayStatus>({ installedVersions: [], versionInstalled: false, serviceInstalled: false, runtimeReady: false, runtimeState: "not_installed", running: false, configValid: false, pendingChanges: false, ca: { exists: false, valid: false } });
const runtimeStateLabel = computed(() => {
  if (status.runtimeState === "not_required") return t("xray.notRequiredState");
  if (status.runtimeState === "not_installed") return t("xray.notInstalledState");
  if (status.runtimeState === "service_missing") return t("xray.serviceMissingState");
  if (status.runtimeState === "not_applied") return t("xray.notAppliedState");
  return status.running ? t("xray.runningState") : t("xray.stoppedState");
});
const yesNo = (value: boolean) => value ? t("common.yes") : t("common.no");

const refreshStatus = async () => {
  if (props.installLocked || loading.value) return;
  loading.value = true;
  try {
    const [{ data: settings }, { data: current }] = await Promise.all([getXraySettingsApi(), getXrayStatusApi()]);
    version.value = settings.version;
    Object.assign(status, current);
  } finally {
    loading.value = false;
  }
};

const runAction = async (action: "start" | "stop" | "restart") => {
  if (action !== "start") {
    try {
      await ElMessageBox.confirm(t("xray.runtimeInterrupt"), t(action === "stop" ? "xray.stopService" : "xray.restartService"), {
        type: "warning",
        confirmButtonText: t(action === "stop" ? "xray.stopService" : "xray.restartService"),
        confirmButtonClass: "el-button--danger",
        autofocus: false,
      });
    } catch {
      return;
    }
  }
  if (props.installLocked || loading.value) return;
  loading.value = true;
  try {
    if (action === "start") await startXrayApi();
    else if (action === "restart") await restartXrayApi();
    else await stopXrayApi();
    ElMessage.success(t("common.success"));
  } finally {
    loading.value = false;
    await refreshStatus();
  }
};

watch(() => props.installLocked, locked => {
  if (!locked) void refreshStatus().catch(() => {});
}, { immediate: true });
</script>

<style scoped>
.section-header { display: flex; align-items: center; justify-content: space-between; flex-wrap: wrap; gap: 12px; }
.status-block { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 8px; padding: 10px 12px; margin-bottom: 6px; background: var(--hui-canvas); border-radius: var(--hui-radius-sm); }
.status-block > span:first-child { color: var(--hui-muted); }
.status-error, .service-actions { margin-top: 16px; }
</style>
