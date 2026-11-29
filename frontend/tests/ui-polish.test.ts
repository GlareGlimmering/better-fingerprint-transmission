import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { failedTestResult, relativeTestTime, visibleExitIp } from "../src/views/xray/test-result.ts";
import { classifyServerAddress, isLiteralIp, serverAddressValue } from "../src/views/subscription/settings/server-address.ts";

import { logParts } from "../src/views/log/components/log-fields.ts";

test("log highlighting preserves the complete text and distinguishes fields, levels and addresses", () => {
  const fixtures = [
    '{"level":"error","msg":"request timed out","addr":"[2001:db8::1]:443","duration":2.5}',
    "2026/11/17 15:00:24.354460 from 192.0.2.1:5557 closed udp:198.51.100.1:443 [HY2_IN -> DIRECT] user: test",
    'unstructured message <script>alert("text")</script>',
  ];
  for (const line of fixtures) assert.equal(logParts(line).map(part => part.text).join(""), line);
  const [structured, access, plain] = fixtures.map(logParts);
  assert.deepEqual(structured.filter(part => part.tone).map(part => part.tone), [
    "field", "error", "field", "message", "field", "address", "field", "value",
  ]);
  assert.equal(access.filter(part => part.tone === "address").length, 2);
  assert.ok(plain.every(part => part.tone === undefined));
});

const read = (path: string) => readFileSync(new URL(path, import.meta.url), "utf8");
const xray = read("../src/views/xray/index.vue");
const accounts = read("../src/views/account/list/index.vue");
const settingsPage = read("../src/views/config/list/index.vue");
const settingsStore = read("../src/store/modules/settings.ts");
const subscription = read("../src/views/subscription/settings/index.vue");
const locales = ["zh-cn", "en", "ru"].map(language =>
  read(`../src/lang/package/${language}.ts`)
);

test("outbound tests render inline and retain explicit failure state", () => {
  assert.doesNotMatch(xray, /v-model="testVisible"/);
  assert.match(xray, /testing\[scope\.row\.id\]/);
  assert.match(xray, /protocolTestSummary\(scope\.row\.id, "tcp"\)/);
  assert.match(xray, /protocolTestSummary\(scope\.row\.id, "udp"\)/);
  const failure = failedTestResult("tcp", new Error("timeout"), 1000);
  assert.equal(failure.remoteConnectivity, false);
  assert.equal(failure.error, "timeout");
});

test("exit IP is shown only when its identity was verified", () => {
  const base = failedTestResult("tcp", "timeout");
  assert.equal(visibleExitIp({ ...base, remoteConnectivity: true, exitIp: "1.2.3.4" }), "");
  assert.equal(visibleExitIp({ ...base, remoteConnectivity: true, exitIdentityVerified: true, exitIp: "1.2.3.4" }), "1.2.3.4");
  assert.deepEqual(relativeTestTime(0, 65_000), { value: 1, unit: "minutes" });
});

test("account create and edit share a centered responsive dialog", () => {
  assert.doesNotMatch(accounts, /<el-drawer/);
  assert.match(accounts, /width="min\(42rem, calc\(100% - 2rem\)\)"/);
  assert.match(accounts, /class="hui-dialog account-editor"\s+align-center/);
  assert.match(accounts, /grid-template-columns: repeat\(2, minmax\(0, 1fr\)\)/);
  assert.match(accounts, /@media \(width < 38rem\)/);
  assert.match(accounts, /handleAdd/);
  assert.match(accounts, /handleUpdate/);
  assert.match(accounts, /account\.dangerZone/);
  assert.match(accounts, /const submitForm = async/);
  assert.match(accounts, /await updateAccountApi/);
  assert.match(accounts, /closeDialog\(\);[\s\S]*await Promise\.all/);
  assert.match(accounts, /:loading="accountSaving"/);
  assert.doesNotMatch(accounts, /class="account-dialog"/);
});

test("account dialog dismisses without saving and preserves the form on a save error", () => {
  assert.match(accounts, /:close-on-click-modal="!accountSaving"/);
  assert.match(accounts, /watch\(\(\) => dialog\.value\.visible/);
  assert.match(accounts, /v-if="accountSaveError" :title="accountSaveError"/);
  const close = accounts.slice(accounts.indexOf("const closeDialog ="), accounts.indexOf("const closeDialogKick ="));
  assert.match(close, /state\.dataForm = newAccountForm\(accountExpiryAfterMonths\(1\)\)/);
  assert.doesNotMatch(close, /saveAccountApi|updateAccountApi|submitForm/);
});

test("theme initializes globally and settings route has no color-mode mount side effects", () => {
  assert.match(read("../src/App.vue"), /const settingsStore = useSettingsStore\(\)/);
  assert.match(settingsStore, /useColorMode\(\{ emitAuto: true \}\)/);
  assert.match(settingsStore, /colorMode\.value = dark \? "dark" : "light"/);
  assert.match(settingsPage, /v-model="settingsStore\.isDark"/);
  assert.doesNotMatch(settingsPage, /useDark\(|useColorMode\(/);
});

test("subscription server address supports only automatic server IP or literal IP", () => {
  assert.equal(classifyServerAddress("{SERVER_IP}"), "auto");
  assert.equal(classifyServerAddress("203.0.113.8"), "custom");
  assert.equal(classifyServerAddress("2001:db8::1"), "custom");
  assert.equal(classifyServerAddress("legacy.example.com"), "legacy");
  assert.equal(isLiteralIp("999.1.1.1"), false);
  assert.equal(serverAddressValue("auto", ""), "{SERVER_IP}");
  assert.equal(serverAddressValue("custom", " 203.0.113.8 "), "203.0.113.8");
  assert.match(subscription, /subscriptionTemplate\.addressModeAuto/);
  assert.match(subscription, /subscriptionTemplate\.legacyAddressWarning/);
});

test("D9 labels exist in Chinese English and Russian", () => {
  for (const locale of locales) {
    assert.match(locale, /lastTestOnly:/);
    assert.match(locale, /trafficUsed:/);
    assert.match(locale, /dangerZone:/);
    assert.match(locale, /addressModeAuto:/);
    assert.match(locale, /legacyAddressWarning:/);
  }
});

test("shared dialogs keep the header and footer visible while the form scrolls", () => {
  const style = read("../src/styles/index.scss");
  assert.match(style, /max-height: calc\(100dvh - 2rem\)/);
  assert.match(style, /\.el-dialog__body \{ min-height: 0; overflow: auto/);
  assert.match(style, /prefers-reduced-motion: reduce/);
});
