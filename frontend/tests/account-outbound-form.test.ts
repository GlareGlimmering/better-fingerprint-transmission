import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";

import {
  buildAccountOutboundFormState,
  hasUnavailableBinding,
} from "../src/views/account/list/outbound-form.ts";

const direct = { name: "DIRECT", type: "direct" };
const socks5 = { name: "TEST_VLESS", type: "socks5" };

test("account dialog always renders the outbound field", () => {
  const component = readFileSync(
    new URL("../src/views/account/list/index.vue", import.meta.url),
    "utf8"
  );
  assert.match(
    component,
    /<el-form-item :label="\$t\('account\.outbound'\)" prop="outbound"[^>]*>/
  );
  assert.doesNotMatch(
    component,
    /<el-form-item[^>]*v-if="dataForm\.role !== 'admin'"[^>]*account\.outbound/
  );
  assert.match(component, /getAccountOutboundOptionsApi/);
  assert.doesNotMatch(component, /getXraySettingsApi|getHysteria2ConfigApi/);
  assert.match(component, /router\.resolve\(\{ name: "XrayOutbound", query: \{ lane: relayAccount\.value \? "strict" : "standard"/);
});

test("edit form preserves an existing account binding", () => {
  const component = readFileSync(
    new URL("../src/views/account/list/index.vue", import.meta.url),
    "utf8"
  );
  assert.match(component, /v-model="dataForm\.outbound"/);
  assert.match(component, /state\.dataForm = editAccountForm\(data\)/);
});

test("new and edit forms stay visible without outbounds", () => {
  const state = buildAccountOutboundFormState([], "user");
  assert.equal(state.disabled, true);
  assert.equal(state.noOptions, true);
});

test("DIRECT is offered without creating an automatic binding", () => {
  const state = buildAccountOutboundFormState([direct], "user");
  assert.equal(state.disabled, false);
  assert.deepEqual(state.options, [direct]);
});

test("DIRECT and SOCKS5 are both offered", () => {
  const state = buildAccountOutboundFormState([direct, socks5], "user");
  assert.deepEqual(state.options, [direct, socks5]);
});

test("managed protocols remain selectable with their real type while unsupported types stay hidden", () => {
  const vless = { name: "VLESS", type: "vless" };
  const hy2 = { name: "HY2", type: "hy2" };
  const http = { name: "HTTP", type: "http" };
  const state = buildAccountOutboundFormState(
    [direct, vless, hy2, http, { name: "Unsupported", type: "unknown" }],
    "user"
  );
  assert.deepEqual(state.options, [direct, vless, hy2, http]);
});

test("administrator form shows the field but cannot bind an outbound", () => {
  const state = buildAccountOutboundFormState([direct], "admin");
  assert.equal(state.admin, true);
  assert.equal(state.disabled, true);
});

test("deleted and renamed bindings warn without rewriting an account to DIRECT", () => {
  const account = { outbound: "OLD" };
  assert.equal(hasUnavailableBinding([direct, socks5], account.outbound), true);
  assert.equal(account.outbound, "OLD");
  assert.equal(hasUnavailableBinding([direct], "DIRECT"), false);
  assert.equal(hasUnavailableBinding([direct], ""), false);
  assert.equal(hasUnavailableBinding([direct, { name: "OLD", type: "socks5" }], account.outbound), false);
});

test("selector fetches authoritative options on each open and clears failed stale results", () => {
  const component = readFileSync(new URL("../src/views/account/list/index.vue", import.meta.url), "utf8");
  assert.match(component, /@visible-change="refreshOutboundOptions"/);
  assert.match(component, /if \(visible\) void loadOutboundOptions\(\)/);
  const add = component.slice(component.indexOf("const handleAdd ="), component.indexOf("const handleUpdate ="));
  assert.match(add, /visible: true[\s\S]*void generatePassword\(\)[\s\S]*await Promise\.all\(\[loadOutboundOptions\(\)/);
  assert.doesNotMatch(add.split("visible: true")[0], /await /);
  assert.match(component, /accountSaving \|\| preparingAccount \|\| passwordGenerating/);
  assert.match(component, /const handleUpdate = async[\s\S]*await Promise\.all\(\[loadOutboundOptions\(\)/);
  assert.match(component, /catch \{\s*state\.outboundOptions = \[\]/);
  assert.match(component, /outboundBindingUnavailable/);
});

test("WireGuard accounts select only fixed relays", () => {
  const nodes = [{ name: "DIRECT", type: "direct" }, { name: "WG", type: "udprelay" }];
  assert.deepEqual(buildAccountOutboundFormState(nodes, "user").options, [nodes[0]]);
  assert.deepEqual(buildAccountOutboundFormState(nodes, "user", true).options, [nodes[1]]);
  assert.equal(buildAccountOutboundFormState([nodes[0]], "user", true).disabled, true);
});

test("new accounts can discover WireGuard relays before configuring an outbound", () => {
  const account = readFileSync(new URL("../src/views/account/list/index.vue", import.meta.url), "utf8");
  const hysteria = readFileSync(new URL("../src/views/hysteria/list/index.vue", import.meta.url), "utf8");

  assert.match(account, /<el-radio-group v-if="!savedRelayBinding" v-model="relayAccount"/);
  assert.doesNotMatch(account, /relayOptionsAvailable/);
  assert.match(account, /relayAccount && outboundFormState\.noOptions && !outboundOptionsLoading && !outboundOptionsFailed/);
  assert.match(account, /account\.relayOutboundMissing[\s\S]*?@click="openHysteriaSettings"/);
  assert.match(account, /router\.resolve\(\{ name: "XrayOutbound", query: \{ lane: relayAccount\.value \? "strict" : "standard"/);
  assert.match(account, /:disabled="accountSaving[^"]*\|\| !relayBindingReady"/);
  assert.match(account, /if \(!relayBindingReady\.value\)/);
  assert.match(hysteria, /watch\(\(\) => route\.query\.section/);
  assert.match(hysteria, /if \(section === "outbounds"\) \{\s*state\.activeName = "outbounds"/);
  assert.match(hysteria, /state\.expandedGroups\.push\("advancedRules"\)/);
});

test("the account editor omits the fixed relay tip and profile export controls", () => {
  const account = readFileSync(new URL("../src/views/account/list/index.vue", import.meta.url), "utf8");
  assert.doesNotMatch(account, /account\.relayHelp|account\.relayExport|exportRelayClientProfileApi/);
});
