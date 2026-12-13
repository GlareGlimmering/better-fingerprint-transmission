<template>
  <div class="hui-page hui-workspace panel-settings">
    <header class="hui-page-heading">
      <div><h1>{{ $t("route.configList") }}</h1><p>{{ $t("xray.settingsHint") }}</p></div>
      <div class="hui-actions">
        <el-button @click="handleRestartServer">
          <template #icon><i-ep-refreshRight /></template>{{ $t("config.restartServer") }}
        </el-button>
        <el-upload
          v-model:file-list="fileList"
          :http-request="handleImport"
          :show-file-list="false"
          accept=".json"
          :limit="1"
          :before-upload="beforeImport"
        >
          <el-button><template #icon><i-ep-upload /></template>{{ $t("common.import") }}</el-button>
        </el-upload>
        <el-button @click="handleExport"><template #icon><i-ep-download /></template>{{ $t("common.export") }}</el-button>
        <el-button type="primary" :icon="Select" @click="submitForm">{{ $t("common.save") }}</el-button>
      </div>
    </header>

    <el-card shadow="never" class="hui-panel appearance-card">
      <template #header>
        <div class="card-header">
          <h2 class="hui-section-title">{{ $t("config.appearance") }}</h2>
          <p class="hui-section-description">{{ $t("config.appearanceTip") }}</p>
        </div>
      </template>

      <div class="appearance-grid">
        <div class="appearance-item">
          <span>{{ $t("config.darkMode") }}</span>
          <el-switch
            v-model="settingsStore.isDark"
            inline-prompt
            :active-icon="IconEpMoon"
            :inactive-icon="IconEpSunny"
            active-color="var(--el-fill-color-dark)"
            inactive-color="var(--el-color-primary)"
          />
        </div>
        <div class="appearance-item theme-item">
          <span>{{ $t("config.themeColor") }}</span>
          <div class="theme-colors">
            <button
              v-for="color in themeColors"
              :key="color"
              type="button"
              class="theme-color"
              :class="{ active: settingsStore.themeColor === color }"
              :style="{ backgroundColor: color }"
              :aria-label="`${$t('config.themeColor')} ${color}`"
              @click="changeThemeColor(color)"
            ></button>
          </div>
        </div>
      </div>
    </el-card>

    <el-card shadow="never" class="hui-panel panel-config-card">
      <template #header>
        <h2 class="hui-section-title">
          <button type="button" class="service-settings-toggle" :aria-expanded="serviceSettingsOpen"
            aria-controls="service-settings-form" @click="serviceSettingsOpen = !serviceSettingsOpen">
            {{ $t("config.serviceSettings") }}
            <i-ep-arrow-down aria-hidden="true" class="service-settings-arrow" />
          </button>
        </h2>
      </template>
      <el-form
        v-show="serviceSettingsOpen"
        id="service-settings-form"
        ref="dataFormRef"
        :rules="dataFormRules"
        :model="dataForm"
        label-position="top"
      >
        <el-form-item :label="$t('config.huiWebPort')" prop="huiWebPort">
          <el-input
            v-model="dataForm.huiWebPort"
            :placeholder="$t('config.huiWebPort')"
            clearable
          />
        </el-form-item>
        <el-form-item :label="$t('config.huiWebContext')" prop="huiWebContext">
          <el-input
            v-model="dataForm.huiWebContext"
            :placeholder="$t('config.huiWebContext')"
            clearable
          />
        </el-form-item>
        <el-form-item
          :label="$t('config.hysteria2TrafficTime')"
          prop="hysteria2TrafficTime"
        >
          <el-input
            v-model="dataForm.hysteria2TrafficTime"
            :placeholder="$t('config.hysteria2TrafficTime')"
            clearable
          />
        </el-form-item>
        <el-form-item :label="$t('config.huiHttps')" prop="huiHttps">
          <el-select v-model="huiHttps" style="width: 50%" ref="huiHttpsRef">
            <el-option
              v-for="item in huiHttpsList"
              :key="item.key"
              :label="item.key"
              :value="item.value"
            />
          </el-select>
          <el-button v-if="huiHttps" @click="setCertPath"
            >{{ t("config.useHysteria2Cert") }}
          </el-button>
        </el-form-item>
        <el-form-item
          v-if="huiHttps"
          :label="$t('config.huiCrtPath')"
          prop="huiCrtPath"
        >
          <el-input
            v-model="dataForm.huiCrtPath"
            :placeholder="$t('config.huiCrtPath')"
            style="width: 50%"
            clearable
          />
          <el-upload drag
            style="height: 32px"
            ref="uploadCrtFile"
            action=""
            :file-list="crtFileList"
            :http-request="uploadCertFile"
            accept=".crt"
            :before-upload="
              () => {
                crtFileList = [];
              }
            "
            :show-file-list="false"
            :limit="1"
          >
            <template #trigger>
              <el-button>{{ t("config.uploadCrtFile") }}</el-button>
            </template>
          </el-upload>
        </el-form-item>
        <el-form-item
          v-if="huiHttps"
          :label="$t('config.huiKeyPath')"
          prop="huiKeyPath"
        >
          <el-input
            v-model="dataForm.huiKeyPath"
            :placeholder="$t('config.huiKeyPath')"
            style="width: 50%"
            clearable
          />
          <el-upload drag
            style="height: 32px"
            ref="uploadKeyFile"
            action=""
            :file-list="keyFileList"
            :http-request="uploadCertFile"
            accept=".key"
            :before-upload="
              () => {
                keyFileList = [];
              }
            "
            :show-file-list="false"
            :limit="1"
          >
            <template #trigger>
              <el-button>{{ t("config.uploadKeyFile") }}</el-button>
            </template>
          </el-upload>
        </el-form-item>
        <el-tooltip
          :content="$t('config.resetTrafficCronTip')"
          placement="bottom"
        >
          <el-form-item
            :label="$t('config.resetTrafficCron')"
            prop="resetTrafficCron"
          >
            <el-select
              v-model="dataForm.resetTrafficCron"
              filterable
              allow-create
              clearable
              :placeholder="$t('config.resetTrafficCron')"
              style="width: 50%"
            >
              <el-option
                v-for="item in cronResetTraffic"
                :key="item.value"
                :label="item.key"
                :value="item.value"
              />
            </el-select>
          </el-form-item>
        </el-tooltip>
      </el-form>
    </el-card>
  </div>
</template>

<script lang="ts">
export default {
  name: "index",
};
</script>

<script setup lang="ts">
import { Select } from "@element-plus/icons-vue";
import {
  exportConfigApi,
  hysteria2AcmePathApi,
  importConfigApi,
  listConfigApi,
  restartServerApi,
  updateConfigsApi,
  uploadCertFileApi,
} from "@/api/config";
import { ConfigsUpdateDto } from "@/api/config/types";
import {
  UploadFile,
  UploadRawFile,
  UploadRequestOptions,
} from "element-plus/lib/components";
import { useI18n } from "vue-i18n";
import { useRoute } from "vue-router";
import { UploadUserFile } from "element-plus";
import { useSettingsStore } from "@/store/modules/settings";
import IconEpSunny from "~icons/ep/sunny";
import IconEpMoon from "~icons/ep/moon";

const { t } = useI18n();
const route = useRoute();
const settingsStore = useSettingsStore();

const themeColors = [
  "#125E51",
  "#409EFF",
  "#304156",
  "#11a983",
  "#13c2c2",
  "#6959CD",
  "#f5222d",
];

const changeThemeColor = (color: string) => {
  settingsStore.changeSetting({ key: "themeColor", value: color });
};

const serviceSettingsOpen = ref(false);
const dataFormRef = ref(ElForm);
const huiHttpsRef = ref(ElSelect);

const huiWebPortKey = "H_UI_WEB_PORT";
const huiWebContext = "H_UI_WEB_CONTEXT";
const hysteria2TrafficTimeKey = "HYSTERIA2_TRAFFIC_TIME";
const huiCrtPathKey = "H_UI_CRT_PATH";
const huiKeyPathKey = "H_UI_KEY_PATH";
const resetTrafficCronKey = "RESET_TRAFFIC_CRON";

const huiHttpsList = [
  { key: t("common.yes"), value: 1 },
  { key: t("common.no"), value: 0 },
];

const cronResetTraffic = [
  { key: t("config.resetTrafficMonth"), value: "@monthly" },
  { key: t("config.resetTrafficWeek"), value: "@weekly" },
];

const dataFormRules = {
  huiWebPort: [
    {
      required: true,
      message: "Required",
      trigger: ["change", "blur"],
    },
    {
      pattern: /^\d+$/,
      message: "field must be a integer",
      trigger: ["change", "blur"],
    },
  ],
  huiWebContext: [
    {
      required: true,
      message: "Required",
      trigger: ["change", "blur"],
    },
    {
      pattern: /^\/([a-z0-9]+(\/[a-z0-9]+)*)?$/,
      message:
        "field must start with / and contain only lowercase letters (a-z) and numbers (0-9)",
      trigger: ["change", "blur"],
    },
  ],
  hysteria2TrafficTime: [
    {
      required: true,
      message: "Required",
      trigger: ["change", "blur"],
    },
    {
      pattern: /^\d+(\.\d)?$/,
      message: "field must be a number with up to one decimal place",
      trigger: ["change", "blur"],
    },
  ],
};

const state = reactive({
  dataForm: {
    huiWebPort: "8000",
    huiWebContext: "/",
    hysteria2TrafficTime: "1",
    huiCrtPath: "",
    huiKeyPath: "",
    resetTrafficCron: "",
  },
  huiHttps: 0,
  fileList: [] as UploadUserFile[],
  crtFileList: [] as UploadUserFile[],
  keyFileList: [] as UploadUserFile[],
});

const { dataForm, huiHttps, fileList, crtFileList, keyFileList } =
  toRefs(state);

const submitForm = () => {
  dataFormRef.value.validate((valid: boolean) => {
    if (!valid) serviceSettingsOpen.value = true;
    if (valid) {
      if (state.huiHttps) {
        if (!state.dataForm.huiCrtPath || !state.dataForm.huiKeyPath) {
          serviceSettingsOpen.value = true;
          ElMessage.error("crt and key required");
          return;
        }
      }

      if (!state.huiHttps) {
        state.dataForm.huiCrtPath = "";
        state.dataForm.huiKeyPath = "";
      }

      let configs: ConfigsUpdateDto[] = [
        {
          key: huiWebPortKey,
          value: state.dataForm.huiWebPort,
        },
        {
          key: huiWebContext,
          value: state.dataForm.huiWebContext,
        },
        {
          key: hysteria2TrafficTimeKey,
          value: state.dataForm.hysteria2TrafficTime,
        },
        {
          key: huiCrtPathKey,
          value: state.dataForm.huiCrtPath,
        },
        {
          key: huiKeyPathKey,
          value: state.dataForm.huiKeyPath,
        },
        {
          key: resetTrafficCronKey,
          value: state.dataForm.resetTrafficCron,
        },
      ];

      updateConfigsApi({ configUpdateDtos: configs }).then(() => {
        ElMessage.success(t("common.success"));
      });
    }
  });
};

const setConfig = async () => {
  const { data } = await listConfigApi({
    keys: [
      huiCrtPathKey,
      huiWebContext,
      huiKeyPathKey,
      huiWebPortKey,
      hysteria2TrafficTimeKey,
      resetTrafficCronKey,
    ],
  });

  data.forEach((configVo) => {
    if (configVo.key === huiWebPortKey) {
      state.dataForm.huiWebPort = configVo.value;
    } else if (configVo.key === huiWebContext) {
      state.dataForm.huiWebContext = configVo.value;
    } else if (configVo.key === hysteria2TrafficTimeKey) {
      state.dataForm.hysteria2TrafficTime = configVo.value;
    } else if (configVo.key === huiCrtPathKey) {
      state.dataForm.huiCrtPath = configVo.value;
    } else if (configVo.key === huiKeyPathKey) {
      state.dataForm.huiKeyPath = configVo.value;
    } else if (configVo.key === resetTrafficCronKey) {
      state.dataForm.resetTrafficCron = configVo.value;
    }
  });

  if (state.dataForm.huiCrtPath != "" && state.dataForm.huiKeyPath != "") {
    state.huiHttps = 1;
  }
};

const handleImport = async (params: UploadRequestOptions) => {
  if (state.fileList.length > 0) {
    try {
      let formData = new FormData();
      formData.append("file", params.file);
      await importConfigApi(formData);
      ElMessage.success(t("common.success"));
      state.fileList = [];
    } catch (e) {
      /* empty */
    } finally {
      await setConfig();
    }
  }
};
const beforeImport = (file: UploadRawFile) => {
  if (!file.name.endsWith(".json")) {
    ElMessage.error("file format not supported");
    return false;
  }
  if (file.size / 1024 / 1024 > 2) {
    ElMessage.error("the file is too big, less than 2 MB");
    return false;
  }
};

const handleExport = async () => {
  try {
    let response = await exportConfigApi();
    const blob = new Blob([response.data], {
      type: "application/octet-stream",
    });
    let url = window.URL.createObjectURL(blob);
    let a = document.createElement("a");
    document.body.appendChild(a);
    a.href = url;
    let dis = response.headers["content-disposition"];
    a.download = dis.split("attachment; filename=")[1];
    // 模拟点击下载
    a.click();
    window.URL.revokeObjectURL(url);
    ElMessage.success(t("common.success"));
  } catch (e) {
    /* empty */
  }
};

const setCertPath = async () => {
  try {
    const { data } = await hysteria2AcmePathApi();
    const { crtPath, keyPath } = data;
    state.dataForm.huiCrtPath = crtPath;
    state.dataForm.huiKeyPath = keyPath;
  } catch (e) {
    /* empty */
  }
};

const uploadCertFile = async (params: UploadRequestOptions) => {
  try {
    if (
      !params.file.name.endsWith(".crt") &&
      !params.file.name.endsWith(".key")
    ) {
      ElMessage.error("file format not supported");
      return;
    }
    if (params.file.size > 1024 * 1024) {
      ElMessage.error("the file is too big");
      return;
    }
    let formData = new FormData();
    formData.append("file", params.file);
    const { data } = await uploadCertFileApi(formData);
    if (params.file.name.endsWith(".crt")) {
      state.dataForm.huiCrtPath = data;
    } else if (params.file.name.endsWith(".key")) {
      state.dataForm.huiKeyPath = data;
    }
  } catch (e) {
    /* empty */
  }
};

const handleRestartServer = async () => {
  try {
    ElMessageBox.confirm("Are you sure to restart panel?", "Warning", {
      confirmButtonText: t("common.confirm"),
      cancelButtonText: t("common.cancel"),
      type: "warning",
    }).then(() => {
      restartServerApi();
      ElMessage.success(t("config.restartTip"));
    });
  } catch (e) {
    /* empty */
  }
};

onMounted(() => {
  setConfig();
  if (route.query.focus === "huiHttps") {
    nextTick(() => {
      const input = huiHttpsRef.value.$el.querySelector(".el-input__inner");
      if (input) {
        input.focus();
      }
    });
  }
});
</script>

<style lang="scss" scoped>
.service-settings-toggle {
  display: flex;
  width: 100%;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  border: 0;
  padding: 0;
  color: inherit;
  background: transparent;
  font: inherit;
  cursor: pointer;
}
.service-settings-toggle:focus-visible { outline: 2px solid var(--el-color-primary); }
.service-settings-toggle[aria-expanded="true"] .service-settings-arrow { transform: rotate(180deg); }

.appearance-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px 24px;
  max-width: 980px;
}

.appearance-item {
  display: flex;
  gap: 16px;
  align-items: center;
  justify-content: space-between;
  min-height: 48px;
  padding: 8px 12px;
  border: 1px solid var(--hui-border);
  border-radius: var(--hui-radius-sm);
  background: var(--hui-canvas);
}

.theme-item {
  grid-column: 1 / -1;
}

.theme-colors {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.theme-color {
  width: 28px;
  height: 28px;
  padding: 0;
  cursor: pointer;
  border: 2px solid transparent;
  border-radius: 50%;

  &.active {
    border-color: var(--el-text-color-primary);
    box-shadow: 0 0 0 2px var(--el-bg-color) inset;
  }
}

.panel-config-card .el-form {
  max-width: 980px;
}

@media (width <= 767px) {
  .appearance-grid {
    grid-template-columns: 1fr;
  }

  .theme-item {
    grid-column: auto;
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>
