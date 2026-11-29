import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { validateOutboundEditor } from "../src/views/xray/outbound-form.ts";

import { relayEndpoint } from "../src/views/xray/relay-endpoint.ts";

test("relay IPv4 and port fields produce the existing endpoint format", () => {
  assert.equal(relayEndpoint(" 192.0.2.10 ", 51820), "192.0.2.10:51820");
  for (const address of ["", "192.0.2.256", "192.168.01.2", "0.0.0.0", "224.0.0.1", "example.net", "::1"]) {
    assert.equal(relayEndpoint(address, 51820), undefined);
  }
  for (const port of [undefined, 0, -1, 1.2, 65536]) {
    assert.equal(relayEndpoint("192.0.2.10", port), undefined);
  }
});

const component = readFileSync(
  new URL("../src/views/xray/index.vue", import.meta.url),
  "utf8"
);
const api = readFileSync(
  new URL("../src/api/xray/index.ts", import.meta.url),
  "utf8"
);

test("Xray page groups service, outbound, and configuration actions", () => {
  assert.match(component, /xray\.serviceTitle/);
  assert.match(component, /xray\.outboundList/);
  assert.match(component, /xray\.configurationState/);
  assert.match(component, /v-if="!status\.running"/);
  assert.doesNotMatch(component, /xray\.advancedOperations/);
  assert.match(component, /xray\.installKernel/);
  assert.doesNotMatch(component, /xray\.saveDraft/);
  assert.doesNotMatch(component, /xray\.checkConfig/);
});

test("missing Xray runtime is explicit and cannot be started", () => {
  assert.match(component, /status\.runtimeReady \? \$t\('xray\.tipStart'\)/);
  assert.match(component, /:disabled="!status\.runtimeReady"/);
  assert.match(component, /status\.runtimeState === "not_installed"/);
  assert.match(component, /xray\.serviceMissingState/);
  assert.match(component, /xray\.notAppliedState/);
});

test("each outbound exposes test edit delete and explanatory tooltips", () => {
  assert.match(component, /testOutbound\(scope\.row\)/);
  assert.match(component, /openEdit\(scope\.row\)/);
  assert.match(component, /removeOutbound\(scope\.row\)/);
  assert.match(component, /<el-tooltip/g);
});

test("per-outbound tests send stable ID and protocol to the backend", () => {
  assert.match(api, /testXrayOutboundApi/);
  assert.match(api, /data: \{ id, protocol \}/);
  assert.match(component, /testXrayOutboundApi\(outbound\.id, "tcp"\)/);
  assert.match(component, /testXrayOutboundApi\(outbound\.id, "udp"\)/);
});

test("ordinary editor saves and applies without four manual steps", () => {
  assert.match(component, /await saveXrayDraftApi\(settings\); await applyXrayApi\(\)/);
  assert.match(component, /await saveAndApply\(\)/);
});

test("unified node editor exposes VLESS HTTP and SOCKS5 without leaking backend details", () => {
  assert.match(component, /value="vless"/);
  assert.match(component, /value="http"/);
  assert.match(component, /value="socks5"/);
  assert.match(component, /editor\.protocol === 'vless'/);
  assert.match(component, /editor\.protocol !== 'socks5'/);
  assert.match(component, /xray\.totalNodes/);
});

test("outbound editor validates protocol fields and case-insensitive duplicates", () => {
  const base = {
    id: "one", name: "TEST_VLESS", protocol: "vless" as const, enabled: true,
    address: "example.com", port: 443, uuid: "uuid", uuidSet: false,
    username: "", password: "", passwordSet: false, tcpSupported: true,
    udpSupported: true, network: "tcp", tlsSni: "example.com",
    useCustomCa: false, socksListen: "127.0.0.1", socksPort: 10808,
    outboundTag: "",
  };
  assert.equal(validateOutboundEditor({ ...base, id: "", name: "test_vless" }, [base], ""), "duplicateName");
  assert.equal(validateOutboundEditor({ ...base, id: "", name: "TM_2", socksPort: 10808 }, [base], ""), "duplicateSocksPort");
  assert.equal(validateOutboundEditor({ ...base, protocol: "vless", uuid: "", uuidSet: false }, [], "one"), "uuidRequired");
  assert.equal(validateOutboundEditor({ ...base, protocol: "http", tlsSni: "", uuid: "" }, [], "one"), undefined);
  assert.equal(validateOutboundEditor({ ...base, protocol: "socks5", socksPort: 0, tlsSni: "", uuid: "" }, [], "one"), undefined);
});

test("failed node apply keeps the editor open and restores the local row", () => {
  assert.match(component, /const previous = index >= 0/);
  assert.match(component, /await saveAndApply\(\); editorVisible\.value = false/);
  assert.match(component, /catch \(error\)[\s\S]*settings\.outbounds\.splice\(index, 1, previous\)/);
});

test("native SOCKS5 tests are available without a running Xray", () => {
  assert.match(component, /:disabled="!scope\.row\.enabled \|\| \(scope\.row\.protocol !== 'socks5' && !status\.running\) \|\| testing\[scope\.row\.id\]"/);
});

test("Xray install is a single action and node edits keep applying automatically", () => {
  assert.doesNotMatch(component, /@click="(?:saveAndApply|saveDraft|validateConfig)"/);
  const install = component.slice(component.indexOf("const install ="), component.indexOf("const runAction ="));
  assert.match(install, /await installXrayApi\(settings.version\)/);
  assert.doesNotMatch(install, /ElMessageBox|applyXrayApi/);
});

test("Outbound Nodes manages fixed UDP relays through the HY2 apply job", () => {
  const relay = readFileSync(new URL("../src/views/xray/fixed-udp-relays.vue", import.meta.url), "utf8");
  const nodes = readFileSync(new URL("../src/views/xray/nodes.vue", import.meta.url), "utf8");
  assert.match(nodes, /const activeLane = ref\("standard"\)/);
  assert.match(nodes, /<el-tabs v-model="activeLane" class="route-tabs">/);
  assert.match(nodes, /<el-tab-pane :label="\$t\('xray\.standardRoutes'\)" name="standard" lazy>\s*<StandardRoutes \/>/);
  assert.match(nodes, /<el-tab-pane :label="\$t\('xray\.strictRoutes'\)" name="strict" lazy>\s*<FixedUDPRelays\s*\/>/);
  assert.doesNotMatch(nodes, /el-collapse/);
  assert.doesNotMatch(nodes, /getXrayStatusApi|installXrayApi|editor\.uuid/);
  assert.doesNotMatch(relay, /legacyAdapterAccounts|legacyAdapterCheckFailed/);
  assert.match(relay, /!inventory\?\.supported \|\| loading/);
  assert.match(relay, /addFixedUDPRelayApi\(relay\)/);
  assert.match(relay, /@click="openEditor\(row\)"/);
  assert.match(relay, /updateFixedUDPRelayApi\(previousName.value, relay\)/);
  assert.match(relay, /await ElMessageBox.confirm[\s\S]*?deleteFixedUDPRelayApi\(relay.name\)/);
  assert.doesNotMatch(relay, /openAdvanced|HysteriaList/);
  assert.match(relay, /await waitForHysteria2Job\(job, \(\) => pageClosed\)/);
  assert.match(relay, /result\.state === "failed"[\s\S]*?saveError\.value = result\.error/);
  assert.doesNotMatch(relay, /saveXrayDraftApi|applyXrayApi|getHysteria2ConfigApi/);
});
