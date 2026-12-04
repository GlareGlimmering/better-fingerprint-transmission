<template>
  <div class="hui-page hui-workspace xray-page">
    <header class="hui-page-heading">
      <div>
        <h2 class="hui-section-title">{{ $t("xray.outboundList") }}</h2>
        <p class="hui-section-description">{{ $t("xray.outboundListHelp") }}</p>
      </div>
      <el-button type="primary" :disabled="loading || installLocked" @click="openCreate">+ {{ $t("xray.addOutbound") }}</el-button>
    </header>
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
          <el-button :type="status.versionInstalled ? 'default' : 'primary'" :loading="installLocked" :disabled="loading || installLocked || !settings.version || testsRunning" @click="emit('install', settings.version)">
            {{ $t(installFailed ? "xray.retryInstall" : "xray.installKernel") }} · {{ settings.version }}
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

    <div class="node-summary">
      <div v-for="item in nodeSummary" :key="item.label" class="hui-surface summary-tile">
        <span class="section-subtitle">{{ item.label }}</span>
        <strong class="summary-value">{{ item.value }}</strong>
      </div>
    </div>

    <el-card shadow="never" class="hui-panel section-card">
      <el-table v-loading="loading" :data="settings.outbounds" class="outbound-table hui-table">
        <el-table-column :label="$t('xray.name')" min-width="150"><template #default="scope"><el-tooltip :content="scope.row.name" placement="top"><span class="truncate-cell"><RouteIcon kind="standard" />{{ scope.row.name }}</span></el-tooltip></template></el-table-column>
        <el-table-column :label="$t('xray.protocol')" width="109"><template #default="scope">{{ protocolLabel(scope.row.protocol) }}</template></el-table-column>
        <el-table-column :label="$t('xray.remoteAddress')" min-width="175"><template #default="scope"><el-tooltip :content="`${scope.row.address}:${scope.row.port}`" placement="top"><span class="truncate-cell">{{ scope.row.address }}:{{ scope.row.port }}</span></el-tooltip></template></el-table-column>
        <el-table-column :label="$t('xray.localSocks')" min-width="129"><template #default="scope">{{ scope.row.protocol === 'socks5' ? $t('xray.nativeHy2') : `${scope.row.socksListen}:${scope.row.socksPort}` }}</template></el-table-column>
        <el-table-column :label="$t('xray.enabled')" width="85"><template #default="scope"><el-tag :type="scope.row.enabled ? 'success' : 'info'">{{ yesNo(scope.row.enabled) }}</el-tag></template></el-table-column>
        <el-table-column :label="$t('xray.lastTest')" min-width="187">
          <template #default="scope">
            <div class="test-results" :aria-label="$t('xray.lastTestOnly')">
              <el-tag v-if="scope.row.protocol === 'hy2' && scope.row.enabled" size="small"
                :type="scope.row.probeReady ? 'success' : 'info'">
                {{ scope.row.probeReady ? $t("xray.hy2.ready") : adapterStateLabel(scope.row.adapterState) }}
              </el-tag>
              <div :class="testClass(scope.row.id, 'tcp')">
                <span class="test-protocol">TCP</span>
                <span>{{ protocolTestSummary(scope.row.id, "tcp") }}</span>
              </div>
              <div :class="testClass(scope.row.id, 'udp')">
                <span class="test-protocol">UDP</span>
                <span>{{ protocolTestSummary(scope.row.id, "udp") }}</span>
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column :label="$t('common.operate')" :width="compactTable ? 106 : 180" fixed="right" class-name="node-actions-cell">
          <template #default="scope">
            <el-tooltip :content="$t('xray.tipTest')"><el-button link type="primary" :loading="testing[scope.row.id]" :disabled="loading || installLocked || !scope.row.enabled || (needsXrayRuntime(scope.row.protocol) && !status.running) || testing[scope.row.id]" @click="testOutbound(scope.row)">{{ $t("xray.test") }}</el-button></el-tooltip>
            <el-button link type="primary" :disabled="loading || installLocked" @click="openEdit(scope.row)">{{ $t("common.update") }}</el-button>
            <el-tooltip :content="$t('xray.tipDelete')"><el-button link type="danger" :disabled="loading || installLocked" @click="removeOutbound(scope.row)">{{ $t("common.delete") }}</el-button></el-tooltip>
          </template>
        </el-table-column>
        <template #empty><div class="empty-state"><p>{{ $t("xray.emptyNodes") }}</p><el-button type="primary" :disabled="loading || installLocked" @click="openCreate">{{ $t("xray.addOutbound") }}</el-button></div></template>
      </el-table>
    </el-card>

    <el-card shadow="never" class="hui-panel section-card">
      <template #header><h2 class="hui-section-title">{{ $t("xray.configurationState") }}</h2></template>
      <el-alert :title="dirty || status.pendingChanges ? $t('xray.pendingChanges') : $t('xray.noPendingChanges')" :type="dirty || status.pendingChanges ? 'warning' : 'success'" :closable="false" show-icon />
      <div class="apply-time">{{ $t("xray.lastApplied") }}: {{ formatTestTime(status.lastAppliedAt) }}</div>
      <el-form label-position="top" class="advanced-form">
        <el-row :gutter="16">
          <el-col :xs="24" :md="12">
            <el-form-item :label="$t('xray.trust.shared')">
              <el-upload :auto-upload="false" :show-file-list="false" accept=".crt,.pem,.cer" :disabled="loading || installLocked" :on-change="uploadCA">
                <el-button :disabled="loading || installLocked">{{ $t("xray.uploadCA") }}</el-button>
              </el-upload>
              <div class="field-help">{{ status.ca.valid ? status.ca.subject : status.ca.exists ? status.ca.error : $t("xray.trust.notSet") }}</div>
            </el-form-item>
          </el-col>
          <el-col :xs="24" :md="12">
            <el-form-item :label="$t('xray.trust.serverPath')">
              <el-input v-model="sharedCAPath" :disabled="loading || installLocked" placeholder="/etc/letsencrypt/live/exit.example/fullchain.pem"
                @keydown.enter.prevent="importSharedCA">
                <template #append><el-button :disabled="loading || installLocked || !sharedCAPath.trim()" @click="importSharedCA">{{ $t("xray.trust.import") }}</el-button></template>
              </el-input>
              <div class="field-help">{{ $t("xray.trust.pathHelp") }}</div>
            </el-form-item>
          </el-col>
        </el-row>
      </el-form>
    </el-card>

    <el-dialog v-model="editorVisible" :title="editingId ? $t('xray.editOutbound') : $t('xray.addOutbound')"
      width="min(42rem, calc(100% - 2rem))" align-center class="hui-dialog" append-to-body destroy-on-close
      :close-on-click-modal="!loading" :close-on-press-escape="!loading" :show-close="!loading" @closed="clearEditorCredentials">
      <el-form ref="editorRef" :model="editor" :rules="rules" :disabled="loading || installLocked" label-position="top">
        <div class="form-section-title">{{ $t("xray.basicFields") }}</div>
        <el-form-item :label="$t('xray.protocol')" prop="protocol"><el-select v-model="editor.protocol" :disabled="!!editingId" class="full-width"><el-option label="HY2" value="hy2" /><el-option label="VLESS" value="vless" :disabled="!adapterAvailable" /><el-option label="HTTP Proxy" value="http" :disabled="!adapterAvailable" /><el-option label="SOCKS5 Proxy" value="socks5" /></el-select><div class="field-help">{{ $t(editor.protocol === "hy2" ? "xray.hy2.protocol" : `xray.protocolHelp.${editor.protocol}`) }}</div><div v-if="!adapterAvailable" class="field-help">{{ $t("xray.installRequiredForAdapters") }}</div></el-form-item>
        <el-form-item :label="$t('xray.name')" prop="name"><el-input v-model="editor.name" maxlength="64" show-word-limit /><div class="field-help">{{ $t("xray.nameHelp") }}</div></el-form-item>
        <el-row :gutter="12"><el-col :xs="24" :sm="16"><el-form-item :label="$t('xray.address')" prop="address"><el-input v-model="editor.address" /></el-form-item></el-col><el-col :xs="24" :sm="8"><el-form-item :label="editor.protocol === 'hy2' ? 'UDP' : $t('xray.port')" prop="port"><el-input-number v-model="editor.port" :controls="false" :min="1" :max="65535" class="full-width" /></el-form-item></el-col></el-row>
        <div class="form-section-title">{{ $t("xray.authenticationFields") }}</div>
        <template v-if="editor.protocol === 'vless'">
          <el-form-item :label="$t('xray.uuid')" prop="uuid"><el-input v-model="editor.uuid" type="password" show-password :placeholder="editor.uuidSet ? $t('xray.uuidUnchanged') : $t('xray.uuidRequired')" autocomplete="new-password" /></el-form-item>
          <el-form-item :label="$t('xray.sni')" prop="tlsSni"><el-input v-model="editor.tlsSni" /><div class="field-help">{{ $t("xray.sniHelp") }}</div></el-form-item>
        </template>
        <template v-else-if="editor.protocol === 'hy2'">
          <el-form-item :label="$t('xray.trust.relayCredential')">
            <el-input v-model="hy2Credential" type="password" show-password autocomplete="new-password"
              :placeholder="editor.passwordSet ? $t('xray.trust.keepCredential', { name: editor.username }) : 'username:key'" />
            <div class="field-help">{{ $t("xray.trust.credentialHelp") }}</div>
          </el-form-item>
          <el-form-item :label="$t('xray.sni')" prop="tlsSni"><el-input v-model="editor.tlsSni" /></el-form-item>
        </template>
        <template v-else>
          <el-form-item :label="$t('xray.username')"><el-input v-model="editor.username" autocomplete="off" /></el-form-item>
          <el-form-item :label="$t('xray.password')"><el-input v-model="editor.password" type="password" show-password :placeholder="editor.passwordSet ? $t('xray.passwordUnchanged') : ''" autocomplete="new-password" /></el-form-item>
        </template>
        <el-form-item v-if="editor.protocol === 'vless' || editor.protocol === 'hy2'" :label="$t('xray.caMode')">
          <el-radio-group v-model="editor.caMode">
            <el-radio label="shared">{{ $t("xray.trust.shared") }}</el-radio>
            <el-radio label="custom">{{ $t("xray.customCa") }}</el-radio>
          </el-radio-group>
          <div v-if="editor.caMode === 'shared'" class="field-help">{{ status.ca.valid ? status.ca.subject : $t("xray.trust.notSet") }}</div>
          <div v-else class="custom-certificate">
            <el-upload :auto-upload="false" :show-file-list="false" accept=".crt,.pem,.cer" :on-change="selectNodeCA">
              <el-button>{{ $t("xray.uploadCA") }}</el-button>
            </el-upload>
            <span v-if="nodeCAFile" class="field-help">{{ nodeCAFile }}</span>
            <span v-else-if="editor.caSet" class="field-help">{{ $t("xray.trust.kept") }}</span>
          </div>
          <div class="field-help">{{ $t("xray.caHelp") }}</div>
        </el-form-item>
        <template v-if="editor.protocol === 'hy2'">
          <el-form-item :label="$t('xray.hy2.tcpEcho')"><el-input v-model="editor.probeTcp" placeholder="192.0.2.10:18080" /></el-form-item>
          <el-form-item :label="$t('xray.hy2.udpEcho')"><el-input v-model="editor.probeUdp" placeholder="192.0.2.10:18081" />
            <div class="field-help">{{ $t("xray.trust.echoHelp") }}</div></el-form-item>
        </template>
        <div class="form-section-title">{{ $t("xray.routingFields") }}</div>
        <el-form-item v-if="editor.protocol !== 'socks5'" :label="$t('xray.localSocksPort')" prop="socksPort"><el-input-number v-model="editor.socksPort" :controls="false" :min="1024" :max="65535" class="full-width" /><div class="field-help">{{ $t("xray.socksHelp") }}</div></el-form-item>
        <el-alert v-else :title="$t('xray.nativeSocksHelp')" type="info" :closable="false" show-icon />
        <el-form-item :label="$t('xray.enabled')"><el-switch v-model="editor.enabled" /></el-form-item>
      </el-form>
      <template #footer><el-button :disabled="loading" @click="editorVisible = false">{{ $t("common.cancel") }}</el-button><el-button type="primary" :loading="loading" :disabled="loading || installLocked || (needsXrayRuntime(editor.protocol) && !adapterAvailable)" @click="saveEditor">{{ $t("common.save") }}</el-button></template>
    </el-dialog>

  </div>
</template>

<script setup lang="ts">
import { useWindowSize } from "@vueuse/core";
import { ElMessage, ElMessageBox, FormInstance, FormRules, UploadFile } from "element-plus";
import { useI18n } from "vue-i18n";
import { applyXrayApi, getXraySettingsApi, getXrayStatusApi, importXrayCAApi, restartXrayApi, saveXrayDraftApi, startXrayApi, stopXrayApi, testXrayOutboundApi, uploadXrayCAApi } from "@/api/xray";
import type { XrayOutbound, XraySettings, XrayStatus, XrayTestResult } from "@/api/xray/types";
import RouteIcon from "@/components/RouteIcon.vue";
import { needsXrayRuntime, parseHY2Credentials, validateOutboundEditor } from "./outbound-form";
import { failedTestResult, relativeTestTime, visibleExitIp } from "./test-result";

const props = defineProps<{ installLocked: boolean; installFailed: boolean }>();
const emit = defineEmits<{ (event: "install", version: string): void }>();
const { width } = useWindowSize();
const compactTable = computed(() => width.value <= 767);
const { t } = useI18n();
const loading = ref(false);
const dirty = ref(false);
const editorVisible = ref(false);
const editingId = ref("");
const editorRef = ref<FormInstance>();
const settings = reactive<XraySettings>({ version: "", outbounds: [] });
const status = reactive<XrayStatus>({ installedVersions: [], versionInstalled: false, serviceInstalled: false, runtimeReady: false, runtimeState: "not_installed", running: false, configValid: false, pendingChanges: false, ca: { exists: false, valid: false } });
const adapterAvailable = computed(() => status.serviceInstalled && status.installedVersions.includes(settings.version));
const emptyOutbound = (): XrayOutbound => ({ id: "", name: "", protocol: adapterAvailable.value ? "vless" : "socks5", enabled: true, address: "", port: 443, uuid: "", uuidSet: false, username: "", password: "", passwordSet: false, tcpSupported: true, udpSupported: true, network: "tcp", tlsSni: "", useCustomCa: false, socksListen: "127.0.0.1", socksPort: 10808, outboundTag: "", caMode: "shared", caPem: "", caSet: false, probeTcp: "", probeUdp: "" });
const editor = reactive<XrayOutbound>(emptyOutbound());
const hy2Credential = ref("");
const nodeCAFile = ref("");
const sharedCAPath = ref("");
let nodeCAReadGeneration = 0;
const tests = reactive<Record<string, { tcp?: XrayTestResult; udp?: XrayTestResult }>>({});
const testing = reactive<Record<string, boolean>>({});
const testsRunning = computed(() => Object.values(testing).some(Boolean));
const testClock = ref(Date.now());
let testClockTimer: number | undefined;
const nodeSummary = computed(() => [
  { label: t("xray.totalNodes"), value: settings.outbounds.length },
  { label: "VLESS", value: settings.outbounds.filter(item => item.protocol === "vless").length },
  { label: "HY2", value: settings.outbounds.filter(item => item.protocol === "hy2").length },
  { label: "HTTP", value: settings.outbounds.filter(item => item.protocol === "http").length },
  { label: "SOCKS5", value: settings.outbounds.filter(item => item.protocol === "socks5").length },
]);
const runtimeStateLabel = computed(() => {
  if (status.runtimeState === "not_required") return t("xray.notRequiredState");
  if (status.runtimeState === "not_installed") return t("xray.notInstalledState");
  if (status.runtimeState === "service_missing") return t("xray.serviceMissingState");
  if (status.runtimeState === "not_applied") return t("xray.notAppliedState");
  return status.running ? t("xray.runningState") : t("xray.stoppedState");
});
const rules: FormRules = { name: [{ required: true, message: t("xray.validation.nameRequired"), trigger: "blur" }], address: [{ required: true, message: t("xray.validation.addressRequired"), trigger: "blur" }], port: [{ required: true, message: t("xray.validation.portRequired"), trigger: "blur" }], tlsSni: [{ required: true, message: t("xray.validation.sniRequired"), trigger: "blur" }], socksPort: [{ required: true, message: t("xray.validation.socksPortRequired"), trigger: "blur" }] };
const validationLabel = (reason: string) => t(reason === "customCARequired" ? "xray.trust.customRequired" :
  reason.startsWith("hy2") ? `xray.hy2.${reason}` : `xray.validation.${reason}`);
const yesNo = (value: boolean) => value ? t("common.yes") : t("common.no");
const load = async () => { loading.value = true; try { const [{ data: draft }, { data: current }] = await Promise.all([getXraySettingsApi(), getXrayStatusApi()]); Object.assign(settings, draft, { outbounds: draft.outbounds.map(item => ({ ...item, uuid: "" })) }); Object.assign(status, current); dirty.value = false; } finally { loading.value = false; } };
const refreshStatus = async () => { if (props.installLocked) return; const { data } = await getXrayStatusApi(); Object.assign(status, data); };
const clearEditorCredentials = () => {
  nodeCAReadGeneration++;
  Object.assign(editor, { uuid: "", password: "", caPem: "" });
  hy2Credential.value = "";
  nodeCAFile.value = "";
};
const openCreate = () => {
  clearEditorCredentials();
  editingId.value = "";
  Object.assign(editor, emptyOutbound(), { socksPort: nextPort() });
  editorVisible.value = true;
};
const openEdit = (outbound: XrayOutbound) => {
  clearEditorCredentials();
  editingId.value = outbound.id;
  Object.assign(editor, emptyOutbound(), outbound, { uuid: "", password: "", caPem: "", caMode: outbound.caMode || "shared" });
  editorVisible.value = true;
};
const nextPort = () => { const used = new Set(settings.outbounds.map(item => item.socksPort)); let port = 10808; while (used.has(port)) port++; return port; };
const saveEditor = async () => {
  if (props.installLocked || loading.value || (needsXrayRuntime(editor.protocol) && !adapterAvailable.value)) return;
  await editorRef.value?.validate();
  if (props.installLocked) return;
  const copy = { ...editor, name: editor.name.trim(), address: editor.address.trim() };
  if (copy.protocol === "hy2" && hy2Credential.value) {
    const credentials = parseHY2Credentials(hy2Credential.value);
    if (!credentials) {
      ElMessage.error(t("xray.hy2.hy2CredentialsRequired"));
      return;
    }
    Object.assign(copy, credentials);
  }
  if ((copy.protocol === "hy2" || copy.protocol === "vless") && copy.caMode === "shared" && !status.ca.valid) {
    ElMessage.error(t("xray.trust.notSet"));
    return;
  }
  if (copy.caMode !== "custom") delete copy.caPem;
  const validationError = validateOutboundEditor(copy, settings.outbounds, editingId.value);
  if (validationError) {
    ElMessage.error(validationLabel(validationError));
    return;
  }
  const index = settings.outbounds.findIndex(item => item.id === editingId.value);
  const previous = index >= 0 ? settings.outbounds[index] : undefined;
  if (index >= 0) settings.outbounds.splice(index, 1, copy);
  else settings.outbounds.push(copy);
  dirty.value = true;
  try {
    await saveAndApply();
    editorVisible.value = false;
  } catch (error) {
    if (index >= 0 && previous) settings.outbounds.splice(index, 1, previous);
    else settings.outbounds.pop();
    throw error;
  }
};
const removeOutbound = async (outbound: XrayOutbound) => { await ElMessageBox.confirm(t("xray.deleteConfirm", { name: outbound.name }), t("common.confirm")); if (props.installLocked || loading.value) return; const index = settings.outbounds.findIndex(item => item.id === outbound.id); if (index < 0) return; const before = settings.outbounds.map(item => ({ ...item })); settings.outbounds.splice(index, 1); dirty.value = true; try { await saveAndApply(); } catch (error) { try { await saveXrayDraftApi({ ...settings, outbounds: before }); await load(); } catch { await load(); } throw error; } };
const saveAndApply = async () => { loading.value = true; try { await saveXrayDraftApi(settings); await applyXrayApi(); dirty.value = false; ElMessage.success(t("xray.applied")); await load(); } catch (error) { dirty.value = true; await refreshStatus(); throw error; } finally { loading.value = false; } };
const runAction = async (action: "start" | "stop" | "restart") => { if (action === "stop") await ElMessageBox.confirm(t("xray.stopConfirm"), t("common.confirm")); if (props.installLocked || loading.value) return; loading.value = true; try { if (action === "start") await startXrayApi(); else if (action === "stop") await stopXrayApi(); else await restartXrayApi(); ElMessage.success(t("common.success")); await refreshStatus(); } finally { loading.value = false; } };
const testOutbound = async (outbound: XrayOutbound) => {
  if (props.installLocked || loading.value) return;
  testing[outbound.id] = true;
  try {
    const [tcp, udp] = await Promise.allSettled([
      testXrayOutboundApi(outbound.id, "tcp"),
      testXrayOutboundApi(outbound.id, "udp"),
    ]);
    tests[outbound.id] = {
      tcp: tcp.status === "fulfilled" ? tcp.value.data : failedTestResult("tcp", tcp.reason),
      udp: udp.status === "fulfilled" ? udp.value.data : failedTestResult("udp", udp.reason),
    };
    testClock.value = Date.now();
    if (outbound.protocol === "hy2") await refreshHY2States();
  } finally {
    testing[outbound.id] = false;
  }
};
const relativeTimeLabel = (testedAt: number) => {
  const relative = relativeTestTime(testedAt, testClock.value);
  return t(`xray.timeAgo.${relative.unit}`, { count: relative.value });
};
const protocolTestSummary = (id: string, protocol: "tcp" | "udp") => {
  const result = tests[id]?.[protocol];
  if (!result) return t("xray.notTested");
  if (!result.supported) return `${t("xray.unsupported")} · ${relativeTimeLabel(result.testedAt)}`;
  if (!result.remoteConnectivity) return `${t("xray.failed")} · ${adapterStateLabel(result.error)} · ${relativeTimeLabel(result.testedAt)}`;
  const parts = [t("xray.success"), `${result.latencyMs} ms`, relativeTimeLabel(result.testedAt)];
  const exitIp = visibleExitIp(result);
  if (exitIp) parts.push(`${t("xray.exitIp")} ${exitIp}`);
  return parts.join(" · ");
};
const testClass = (id: string, protocol: "tcp" | "udp") => {
  const result = tests[id]?.[protocol];
  if (!result) return "test-result muted";
  if (!result.supported) return "test-result warning-text";
  return result.remoteConnectivity ? "test-result success-text" : "test-result danger-text";
};
const formatTestTime = (value?: number) => value ? new Date(value).toLocaleString() : "-";
const protocolLabel = (protocol: XrayOutbound["protocol"]) => ({ vless: "VLESS", http: "HTTP CONNECT", socks5: "SOCKS5", hy2: "HY2" })[protocol];
const { te } = useI18n();
const adapterStateLabel = (state?: string) => {
  const key = `xray.hy2.states.${state}`;
  return state && te(key) ? t(key) : state || "-";
};
let refreshingHY2 = false;
const refreshHY2States = async () => {
  if (refreshingHY2 || loading.value || props.installLocked || document.hidden ||
      !settings.outbounds.some(node => node.protocol === "hy2" && node.enabled)) return;
  refreshingHY2 = true;
  try {
    const { data } = await getXraySettingsApi();
    for (const node of settings.outbounds) {
      const latest = data.outbounds.find(item => item.id === node.id);
      if (latest && node.protocol === "hy2") {
        node.adapterState = latest.adapterState;
        node.probeReady = latest.probeReady;
      }
    }
  } finally {
    refreshingHY2 = false;
  }
};
const uploadCA = async (file: UploadFile) => {
  if (props.installLocked || loading.value || !file.raw) return;
  const form = new FormData();
  form.append("file", file.raw);
  loading.value = true;
  try {
    const { data } = await uploadXrayCAApi(form);
    status.ca = data;
    ElMessage.success(t("xray.caUploaded"));
  } finally {
    loading.value = false;
  }
};
const importSharedCA = async () => {
  const path = sharedCAPath.value.trim();
  if (!path || props.installLocked || loading.value) return;
  loading.value = true;
  try {
    const { data } = await importXrayCAApi(path);
    status.ca = data;
    sharedCAPath.value = "";
    ElMessage.success(t("xray.caUploaded"));
  } finally {
    loading.value = false;
  }
};
const selectNodeCA = async (file: UploadFile) => {
  if (props.installLocked || loading.value || !file.raw) return;
  const generation = ++nodeCAReadGeneration;
  if (file.size === undefined || file.size > 65536 || !file.size) {
    ElMessage.error(t("xray.trust.fileSize"));
    return;
  }
  try {
    const pem = await file.raw.text();
    if (generation === nodeCAReadGeneration && editorVisible.value) {
      editor.caPem = pem;
      nodeCAFile.value = file.name;
    }
  } catch {
    ElMessage.error(t("xray.trust.readFailed"));
  }
};
watch(() => props.installLocked, locked => {
  if (!locked) void load().catch(() => {});
}, { immediate: true });
onMounted(() => {
  testClockTimer = window.setInterval(() => {
    testClock.value = Date.now();
    void refreshHY2States().catch(() => {});
  }, 5_000);
});
onUnmounted(() => {
  if (testClockTimer) window.clearInterval(testClockTimer);
});
</script>

<style scoped>
.node-summary { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); gap: 12px; }
.custom-certificate { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; width: 100%; }
.summary-tile { display: grid; gap: 7px; padding: 14px 16px; }
.summary-value { font-size: 25px; font-weight: 740; font-variant-numeric: tabular-nums; }
.section-header { display: flex; align-items: center; justify-content: space-between; gap: 12px; }

.section-subtitle, .field-help, .detail, .muted { color: var(--el-text-color-secondary); font-size: 12px; }
.status-block {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  min-height: 42px;
  padding: 8px 11px;
  background: var(--hui-canvas);
  border-radius: var(--hui-radius-sm);
}
.status-block > span:first-child { color: var(--hui-muted); }
.status-block strong { overflow-wrap: anywhere; }
.status-error, .service-actions, .advanced-form, .apply-time { margin-top: 16px; }
.apply-time { color: var(--el-text-color-secondary); font-size: 13px; }
.success-text { color: var(--el-color-success); }
.danger-text { color: var(--el-color-danger); }
.warning-text { color: var(--el-color-warning); }
.test-results { display: grid; gap: 5px; font-size: 12px; line-height: 1.4; }
.test-result { display: flex; align-items: flex-start; gap: 8px; }
.test-protocol { flex: 0 0 30px; color: var(--el-text-color-secondary); font-weight: 600; }
.field-help { margin-top: 5px; line-height: 1.4; }
.full-width { width: 100%; }
.form-section-title { margin: 18px 0 12px; padding-bottom: 8px; border-bottom: 1px solid var(--el-border-color-lighter); color: var(--el-text-color-primary); font-weight: 600; }
.truncate-cell { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.empty-state { padding: 28px 0; color: var(--el-text-color-secondary); }
@media (max-width: 768px) {
  .section-header { flex-wrap: wrap; }
  .node-summary { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .status-block { margin-bottom: 5px; }
  .outbound-table :deep(.node-actions-cell .el-button) { display: block; margin: 0; min-height: 28px; }
}
</style>
