<script setup lang="ts">
import { useI18n } from "vue-i18n";
import SvgIcon from "@/components/SvgIcon/index.vue";
import { useAppStore } from "@/store/modules/app";

const appStore = useAppStore();
const { locale } = useI18n();
const languages = [
  { code: "en", label: "English" },
  { code: "zh-cn", label: "简体中文" },
  { code: "ru", label: "Русский" },
];

function handleLanguageChange(lang: string) {
  if (lang === appStore.language) return;
  locale.value = lang;
  appStore.changeLanguage(lang);
}
</script>

<template>
  <el-dropdown trigger="click" @command="handleLanguageChange">
    <button type="button" class="language-trigger" :aria-label="$t('navbar.language')">
      <svg-icon icon-class="language" size="18px" />
      <span class="language-label">{{ $t("navbar.language") }}</span>
    </button>
    <template #dropdown>
      <el-dropdown-menu>
        <el-dropdown-item
          v-for="item in languages" :key="item.code" :command="item.code"
          :aria-current="appStore.language === item.code ? 'true' : undefined"
        >
          <span class="language-check" aria-hidden="true">{{ appStore.language === item.code ? "✓" : "" }}</span>
          {{ item.label }}
        </el-dropdown-item>
      </el-dropdown-menu>
    </template>
  </el-dropdown>
</template>

<style scoped>
.language-trigger {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding-inline: 8px;
  height: 38px;
  border-radius: var(--hui-radius-sm);
  background: transparent;
  color: var(--hui-muted, var(--el-text-color-regular));
  cursor: pointer;
}

.language-trigger:hover {
  background: var(--hui-hover, var(--el-fill-color-light));
}
.language-check { width: 1.4em; color: var(--hui-accent-ink); }
@media (width <= 600px) {
  .language-label { display: none; }
}
</style>
