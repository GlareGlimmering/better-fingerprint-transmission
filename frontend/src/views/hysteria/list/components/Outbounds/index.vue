<template>
  <div class="flex flex-wrap gap-2">
    <el-tag
      :key="item"
      v-for="item in outbounds"
      @close.stop="handleClose(item)"
      @click="handleInfo(item)"
      size="large"
      :closable="!item.udpRelay?.clientAddr"
    >
      {{ item.name }}
    </el-tag>

    <el-button @click="handleAdd">+</el-button>

    <el-dialog
      :title="dialog.title"
      v-model="dialog.visible"
      width="min(600px, calc(100% - 2rem))" class="hui-dialog" align-center
      append-to-body
      @close="closeDialog"
    >
      <el-form
        ref="dataFormRef"
        label-position="top"
        :model="dataForm"
        :rules="dataFormRules"
      >
        <el-tooltip
          :content="$t('hysteria.config.outbounds.name')"
          placement="bottom"
        >
          <el-form-item label="name" prop="name">
            <el-input v-model="dataForm.name" clearable />
          </el-form-item>
        </el-tooltip>
        <el-tooltip
          :content="$t('hysteria.config.outbounds.type')"
          placement="bottom"
        >
          <el-form-item label="type" prop="type">
            <el-select
              v-model="dataForm.type"
              style="width: 100%"
              @change="handleTypeChange"
            >
              <el-option
                v-for="item in outboundTypes"
                :key="item"
                :label="item"
                :value="item"
              />
            </el-select>
          </el-form-item>
        </el-tooltip>
        <el-form-item v-if="dataForm.type === 'udpRelay' && dataForm.udpRelay" prop="udpRelay.addr" :label="$t('hysteria.relayEndpoint')">
          <el-input v-model="dataForm.udpRelay.addr" placeholder="192.0.2.10:51820" />
        </el-form-item>
        <template v-if="dataForm.type === 'socks5'">
          <el-tooltip
            :content="$t('hysteria.config.outbounds.socks5.addr')"
            placement="bottom"
          >
            <el-form-item label="socks5.addr" prop="socks5.addr">
              <el-input v-model="dataForm.socks5.addr" clearable />
            </el-form-item>
          </el-tooltip>
          <el-tooltip
            :content="$t('hysteria.config.outbounds.socks5.username')"
            placement="bottom"
          >
            <el-form-item label="socks5.username" prop="socks5.username">
              <el-input v-model="dataForm.socks5.username" clearable />
            </el-form-item>
          </el-tooltip>
          <el-tooltip
            :content="$t('hysteria.config.outbounds.socks5.password')"
            placement="bottom"
          >
            <el-form-item label="socks5.password" prop="socks5.password">
              <el-input
                v-model="dataForm.socks5.password"
                type="password"
                show-password
                clearable
              />
            </el-form-item>
          </el-tooltip>
        </template>
        <template v-if="dataForm.type === 'http'">
          <el-tooltip
            :content="$t('hysteria.config.outbounds.http.url')"
            placement="bottom"
          >
            <el-form-item label="http.url" prop="http.url">
              <el-input v-model="dataForm.http.url" clearable />
            </el-form-item>
          </el-tooltip>
          <el-tooltip
            :content="$t('hysteria.config.outbounds.http.insecure')"
            placement="bottom"
          >
            <el-form-item label="http.insecure" prop="http.insecure">
              <el-switch v-model="dataForm.http.insecure" />
            </el-form-item>
          </el-tooltip>
        </template>
        <template v-if="dataForm.type === 'direct'">
          <el-tooltip
            :content="$t('hysteria.config.outbounds.direct.mode')"
            placement="bottom"
          >
            <el-form-item label="direct.mode" prop="direct.mode">
              <el-select v-model="dataForm.direct.mode" style="width: 100%">
                <el-option
                  v-for="item in outboundDirectModes"
                  :key="item"
                  :label="item"
                  :value="item"
                />
              </el-select>
            </el-form-item>
          </el-tooltip>
          <el-tooltip
            :content="$t('hysteria.config.outbounds.direct.bindIPv4')"
            placement="bottom"
          >
            <el-form-item label="direct.bindIPv4" prop="direct.bindIPv4">
              <el-input v-model="dataForm.direct.bindIPv4" clearable />
            </el-form-item>
          </el-tooltip>
          <el-tooltip
            :content="$t('hysteria.config.outbounds.direct.bindIPv6')"
            placement="bottom"
          >
            <el-form-item label="direct.bindIPv6" prop="direct.bindIPv6">
              <el-input v-model="dataForm.direct.bindIPv6" clearable />
            </el-form-item>
          </el-tooltip>
          <el-tooltip
            :content="$t('hysteria.config.outbounds.direct.bindDevice')"
            placement="bottom"
          >
            <el-form-item label="direct.bindDevice" prop="direct.bindDevice">
              <el-input v-model="dataForm.direct.bindDevice" clearable />
            </el-form-item>
          </el-tooltip>
          <el-tooltip
            :content="$t('hysteria.config.outbounds.direct.fastOpen')"
            placement="bottom"
          >
            <el-form-item label="direct.fastOpen" prop="direct.fastOpen">
              <el-switch v-model="dataForm.direct.fastOpen" />
            </el-form-item>
          </el-tooltip>
        </template>
      </el-form>
      <template #footer>
        <div class="dialog-footer">
          <el-button type="primary" @click="submitForm"
            >{{ $t("common.confirm") }}
          </el-button>
          <el-button @click="closeDialog">{{ $t("common.cancel") }}</el-button>
        </div>
      </template>
    </el-dialog>

    <el-dialog
      :title="outboundInfoDialog.title"
      v-model="outboundInfoDialog.visible"
      width="min(600px, calc(100% - 2rem))" class="hui-dialog" align-center
      append-to-body
      @close="outboundInfoDialog.visible = false"
    >
      <el-form label-position="top">
        <el-tooltip
          :content="$t('hysteria.config.outbounds.name')"
          placement="bottom"
        >
          <el-form-item label="name" prop="name">
            <el-tag>{{ outboundInfo.name }}</el-tag>
          </el-form-item>
        </el-tooltip>
        <el-tooltip
          :content="$t('hysteria.config.outbounds.type')"
          placement="bottom"
        >
          <el-form-item label="type" prop="type">
            <el-tag>{{ outboundInfo.type }}</el-tag>
          </el-form-item>
        </el-tooltip>
        <el-form-item v-if="outboundInfo.type === 'udpRelay'" :label="$t('hysteria.relayEndpoint')">
          <el-tag>{{ outboundInfo.udpRelay?.clientAddr || outboundInfo.udpRelay?.addr }}</el-tag>
        </el-form-item>
        <template v-if="outboundInfo.type === 'socks5'">
          <el-tooltip
            :content="$t('hysteria.config.outbounds.socks5.addr')"
            placement="bottom"
          >
            <el-form-item label="socks5.addr" prop="socks5.addr">
              <el-tag>{{ outboundInfo.socks5.addr }}</el-tag>
            </el-form-item>
          </el-tooltip>
          <el-tooltip
            :content="$t('hysteria.config.outbounds.socks5.username')"
            placement="bottom"
          >
            <el-form-item label="socks5.username" prop="outboundInfo.username">
              <el-tag>{{ outboundInfo.socks5.username }}</el-tag>
            </el-form-item>
          </el-tooltip>
          <el-tooltip
            :content="$t('hysteria.config.outbounds.socks5.password')"
            placement="bottom"
          >
            <el-form-item label="socks5.password" prop="socks5.password">
              <el-tag>{{
                outboundInfo.socks5.password ? "••••••" : "-"
              }}</el-tag>
            </el-form-item>
          </el-tooltip>
        </template>
        <template v-if="outboundInfo.type === 'http'">
          <el-tooltip
            :content="$t('hysteria.config.outbounds.http.url')"
            placement="bottom"
          >
            <el-form-item label="http.url" prop="http.url">
              <el-tag>{{ outboundInfo.http.url }}</el-tag>
            </el-form-item>
          </el-tooltip>
          <el-tooltip
            :content="$t('hysteria.config.outbounds.http.insecure')"
            placement="bottom"
          >
            <el-form-item label="http.insecure" prop="http.insecure">
              <el-tag>{{ outboundInfo.http.insecure }}</el-tag>
            </el-form-item>
          </el-tooltip>
        </template>
        <template v-if="outboundInfo.type === 'direct'">
          <el-tooltip
            :content="$t('hysteria.config.outbounds.direct.mode')"
            placement="bottom"
          >
            <el-form-item label="direct.mode" prop="direct.mode">
              <el-tag>{{ outboundInfo.direct.mode }}</el-tag>
            </el-form-item>
          </el-tooltip>
          <el-tooltip
            :content="$t('hysteria.config.outbounds.direct.bindIPv4')"
            placement="bottom"
          >
            <el-form-item label="direct.bindIPv4" prop="direct.bindIPv4">
              <el-tag>{{ outboundInfo.direct.bindIPv4 }}</el-tag>
            </el-form-item>
          </el-tooltip>
          <el-tooltip
            :content="$t('hysteria.config.outbounds.direct.bindIPv6')"
            placement="bottom"
          >
            <el-form-item label="direct.bindIPv6" prop="direct.bindIPv6">
              <el-tag>{{ outboundInfo.direct.bindIPv6 }}</el-tag>
            </el-form-item>
          </el-tooltip>
          <el-tooltip
            :content="$t('hysteria.config.outbounds.direct.bindDevice')"
            placement="bottom"
          >
            <el-form-item label="direct.bindDevice" prop="direct.bindDevice">
              <el-tag>{{ outboundInfo.direct.bindDevice }}</el-tag>
            </el-form-item>
          </el-tooltip>
          <el-tooltip
            :content="$t('hysteria.config.outbounds.direct.fastOpen')"
            placement="bottom"
          >
            <el-form-item label="direct.fastOpen" prop="direct.fastOpen">
              <el-tag>{{ outboundInfo.direct.fastOpen }}</el-tag>
            </el-form-item>
          </el-tooltip>
        </template>
      </el-form>
      <template #footer>
        <div class="dialog-footer">
          <el-button
            v-if="
              outboundInfo.type === 'direct' || outboundInfo.type === 'socks5'
            "
            type="primary"
            @click="handleEdit(outboundInfo)"
          >
            {{ $t("common.update") }}
          </el-button>
          <el-button @click="outboundInfoDialog.visible = false"
            >{{ $t("common.cancel") }}
          </el-button>
        </div>
      </template>
    </el-dialog>
  </div>
</template>

<script lang="ts">
export default {
  name: "outbounds",
};
</script>

<script setup lang="ts">
import {
  defaultHysteria2ServerConfigOutbound,
  Hysteria2ServerConfigOutbound,
} from "@/api/config/types";
import { PropType } from "vue";
import { deepCopy } from "@/utils/copy";

const props = defineProps({
  relaySupported: Boolean,
  outbounds: {
    required: true,
    type: Array as PropType<Array<Hysteria2ServerConfigOutbound>>,
    default: (): Array<Hysteria2ServerConfigOutbound> => [],
  },
});

const emit = defineEmits<{
  (
    event: "update:outbounds",
    value: Array<Hysteria2ServerConfigOutbound>
  ): void;
}>();

const outbounds = useVModel(props, "outbounds", emit);

const dataFormRef = ref(ElForm);

const state = reactive({
  dataForm: deepCopy(
    defaultHysteria2ServerConfigOutbound
  ) as Hysteria2ServerConfigOutbound,
  editIndex: -1,
  dialog: {
    title: "Add Outbound",
    visible: false,
  } as DialogType,
  outboundInfoDialog: {
    title: "Outbound Info",
    visible: false,
  },
  outboundInfo: {} as Hysteria2ServerConfigOutbound,
});

const { dataForm, dialog, outboundInfoDialog, outboundInfo } = toRefs(state);

const outboundTypes = computed(() => props.relaySupported ? ["socks5", "direct", "udpRelay"] : ["socks5", "direct"]);

const outboundDirectModes = ["auto", "64", "46", "6", "4"];

const dataFormRules = {
  name: [
    { required: true, message: "Required", trigger: ["change", "blur"] },
    { max: 64, message: "Name is too long", trigger: ["change", "blur"] },
  ],
  type: [{ required: true, message: "Required", trigger: "change" }],
  "udpRelay.addr": [{ required: true, message: "Expected IPv4:port", trigger: ["change", "blur"] }],
  "socks5.addr": [
    { required: true, message: "Required", trigger: ["change", "blur"] },
    {
      pattern: /^(\[[0-9a-fA-F:]+\]|[^:\s]+):([1-9]\d{0,4})$/,
      message: "Expected host:port",
      trigger: ["change", "blur"],
    },
  ],
};

const handleAdd = () => {
  state.editIndex = -1;
  state.dataForm = deepCopy(defaultHysteria2ServerConfigOutbound);
  state.dialog.title = "Add Outbound";
  state.dialog.visible = true;
};

const handleClose = (outbound: Hysteria2ServerConfigOutbound): void => {
  ElMessageBox.confirm(
    `Delete outbound "${outbound.name}"? Referenced outbounds will be rejected by the server.`,
    "Warning",
    { type: "warning" }
  ).then(() => {
    const index = outbounds.value.indexOf(outbound);
    if (index !== -1) outbounds.value.splice(index, 1);
  }).catch(() => undefined);
};

const handleInfo = (outbound: Hysteria2ServerConfigOutbound) => {
  state.outboundInfo = outbound;
  state.outboundInfoDialog.visible = true;
};

const handleEdit = (outbound: Hysteria2ServerConfigOutbound) => {
  const index = outbounds.value.indexOf(outbound);
  if (index === -1) return;
  state.editIndex = index;
  state.dataForm = deepCopy(outbound);
  state.dialog.title = "Edit Outbound";
  state.outboundInfoDialog.visible = false;
  state.dialog.visible = true;
};

const handleTypeChange = (type: string) => {
  const defaults = deepCopy(defaultHysteria2ServerConfigOutbound);
  if (type === "udpRelay" && !state.dataForm.udpRelay) state.dataForm.udpRelay = { addr: "" };
  if (type === "socks5" && !state.dataForm.socks5) {
    state.dataForm.socks5 = defaults.socks5;
  }
  if (type === "direct" && !state.dataForm.direct) {
    state.dataForm.direct = defaults.direct;
  }
};

const submitForm = () => {
  dataFormRef.value.validate((valid: any) => {
    if (valid) {
      const normalizedName = state.dataForm.name.trim();
      if (
        outbounds.value.some(
          (item, index) =>
            index !== state.editIndex &&
            item.name.trim().toLowerCase() === normalizedName.toLowerCase()
        )
      ) {
        ElMessage.error("name cannot be repeated");
        return;
      }
      state.dataForm.name = normalizedName;
      if (state.dataForm.type !== "udpRelay") delete state.dataForm.udpRelay;
      if (state.dataForm.type === "udpRelay") {
        state.dataForm.direct = undefined;
        state.dataForm.socks5 = undefined;
        state.dataForm.http = undefined;
      } else if (state.dataForm.type === "socks5") {
        state.dataForm.http = undefined;
        state.dataForm.direct = undefined;
      } else if (state.dataForm.type === "direct") {
        state.dataForm.socks5 = undefined;
        state.dataForm.http = undefined;
      }

      let outbound = deepCopy(state.dataForm);
      if (state.editIndex === -1) {
        outbounds.value.push(outbound);
      } else {
        outbounds.value.splice(state.editIndex, 1, outbound);
      }
      closeDialog();
    }
  });
};

const closeDialog = (): void => {
  state.dialog.visible = false;
  state.editIndex = -1;
  state.dataForm = deepCopy(defaultHysteria2ServerConfigOutbound);
  dataFormRef.value?.resetFields();
  dataFormRef.value?.clearValidate();
};
</script>

<style lang="scss" scoped>
.flex.gap-2 {
  flex-wrap: wrap;
}
</style>
