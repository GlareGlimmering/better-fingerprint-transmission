import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { needsXrayRuntime, parseHY2Credentials, validateOutboundEditor } from "../src/views/xray/outbound-form.ts";

import { relayEndpoint } from "../src/views/xray/relay-endpoint.ts";

test("relay IPv4 and port fields produce the existing endpoint format", () => {
  assert.equal(relayEndpoint(" 192.0.2.10 ", 51820), "192.0.2.10:51820");
  assert.equal(relayEndpoint("  My-Exit.Example.org. ", 65535), "my-exit.example.org:65535");
  assert.equal(relayEndpoint("a.example", 1), "a.example:1");
  for (const address of ["a..b", "-abc.test", "a.789", "name", "https://a.test", "x.t:3", "x".repeat(64) + ".test", "", "192.0.2.256", "192.168.01.2", "0.0.0.0", "224.0.0.1", "bad_label.net", "::1"]) {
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
const runtime = readFileSync(new URL("../src/views/xray/runtime.vue", import.meta.url), "utf8");

test("HY2 requires relay credentials and CA without requiring diagnostic destinations", () => {
  const node = {
    id: "", name: "HY2", protocol: "hy2", enabled: true, address: "exit.example", port: 443,
    uuid: "", uuidSet: false, username: "relay-a", password: "fixture", passwordSet: false,
    tcpSupported: true, udpSupported: true, network: "tcp", tlsSni: "exit.example",
    useCustomCa: false, socksListen: "127.0.0.1", socksPort: 11092, outboundTag: "",
    caMode: "custom", caPem: "PEM",
  } as const;
  assert.equal(needsXrayRuntime("hy2"), false);
  assert.equal(needsXrayRuntime("vless"), true);
  assert.equal(validateOutboundEditor(node, [], ""), undefined);
  assert.equal(validateOutboundEditor({ ...node, password: "" }, [], ""), "hy2CredentialsRequired");
  assert.equal(validateOutboundEditor({ ...node, caPem: "" }, [], ""), "customCARequired");
  assert.equal(validateOutboundEditor({ ...node, caMode: "shared", caPem: "" }, [], ""), undefined);
  assert.equal(validateOutboundEditor({ ...node, caSet: true, caPem: "" }, [], ""), undefined);
  assert.match(component, /label="HY2" value="hy2" \/>/);
  assert.match(component, /xray\.hy2\.optionalCheckHelp/);
  assert.doesNotMatch(component, /v-model="editor\.probe(Tcp|Udp)"/);
});

test("HY2 credential is split once and the editor offers the same certificate choices as VLESS", () => {
  assert.deepEqual(parseHY2Credentials("relay-a:key:with-colons"), { username: "relay-a", password: "key:with-colons" });
  for (const invalid of ["relay", "relay:", ":key", "invalid user:key", "relay:key\n"]) {
    assert.equal(parseHY2Credentials(invalid), undefined);
  }
  assert.match(component, /v-model="hy2Credential" type="password"/);
  assert.match(component, /editor\.protocol === 'vless' \|\| editor\.protocol === 'hy2'/);
  assert.match(component, /:on-change="selectNodeCA"/);
  assert.doesNotMatch(component, /xray\.systemCa/);
  assert.match(api, /\/xray\/ca\/import/);
});

test("shared CA opens one dialog and its subject is scoped to shared mode", () => {
  assert.match(component, /@click="sharedCADialogVisible = true"/);
  assert.match(component, /<el-dialog v-model="sharedCADialogVisible"[\s\S]*?:on-change="uploadCA"[\s\S]*?v-model="sharedCAPath"/);
  assert.match(component, /v-if="editor\.caMode === 'shared'" class="shared-certificate field-help">\s*\{\{ status\.ca\.valid \? status\.ca\.subject/);
  assert.match(component, /caSet: outbound\.caMode === "custom" && !!outbound\.caSet/);
});

test("Xray page groups service, outbound, and configuration actions", () => {
  assert.match(runtime, /xray\.serviceTitle/);
  assert.doesNotMatch(component, /xray\.serviceTitle/);
  assert.match(component, /xray\.outboundList/);
  assert.match(component, /xray\.configurationState/);
  assert.match(runtime, /v-if="!status\.running"/);
  assert.doesNotMatch(component, /xray\.advancedOperations/);
  assert.match(runtime, /xray\.installKernel/);
  assert.doesNotMatch(component, /xray\.saveDraft/);
  assert.doesNotMatch(component, /xray\.checkConfig/);
});

test("missing Xray runtime is explicit and cannot be started", () => {
  assert.match(runtime, /status\.runtimeReady \? \$t\('xray\.tipStart'\)/);
  assert.match(runtime, /:disabled="installLocked \|\| !status\.runtimeReady"/);
  assert.match(runtime, /status\.runtimeState === "not_installed"/);
  assert.match(runtime, /xray\.serviceMissingState/);
  assert.match(runtime, /xray\.notAppliedState/);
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
  assert.match(component, /await saveAppliedNodesApi\(settings\)/);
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
  assert.match(component, /await saveAndApply\(\);\s+editorVisible\.value = false/);
  assert.match(component, /catch \(error\)[\s\S]*settings\.outbounds\.splice\(index, 1, previous\)/);
});

test("native SOCKS5 tests are available without a running Xray", () => {
  assert.match(component, /:disabled="loading \|\| installLocked \|\| !scope\.row\.enabled \|\| \(needsXrayRuntime\(scope\.row\.protocol\) && !status\.running\) \|\| testing\[scope\.row\.id\]"/);
});

test("Xray install is a single action and node edits keep applying automatically", () => {
  assert.doesNotMatch(component, /@click="(?:saveAndApply|saveDraft|validateConfig)"/);
  assert.match(runtime, /emit\('install', version\)/);
  assert.match(api, /url: "\/xray\/installJob", method: "post"/);
});

test("uninstalled adapters are unavailable while native SOCKS5 is still selectable", () => {
  assert.match(component, /status\.serviceInstalled && status\.installedVersions\.includes\(settings\.version\)/);
  assert.match(component, /value="vless" :disabled="!adapterAvailable"/);
  assert.match(component, /value="http" :disabled="!adapterAvailable"/);
  assert.match(component, /protocol: adapterAvailable\.value \? "vless" : "socks5"/);
  assert.match(component, /needsXrayRuntime\(editor\.protocol\) && !adapterAvailable\.value/);
});

test("outbound page resumes the server-side installation and refreshes status after it finishes", () => {
  const nodes = readFileSync(new URL("../src/views/xray/nodes.vue", import.meta.url), "utf8");
  assert.match(nodes, /onMounted\(checkInstall\)/);
  assert.match(nodes, /await getXrayInstallStatusApi\(\)/);
  assert.match(nodes, /installResult\.value\?\.state === "pending"/);
  assert.match(nodes, /window\.clearTimeout\(timer\)/);
  assert.match(nodes, /<el-progress[^>]+:indeterminate="true"/);
  assert.match(nodes, /installResult\?\.state === 'succeeded'/);
  assert.match(nodes, /installResult\?\.state === 'failed'/);
  assert.match(runtime, /!installLocked && \(status\.error \|\| status\.lastApplyError\)/);
  assert.match(component, /if \(!locked && active\) void load\(/);
  assert.match(runtime, /installFailed \? "xray\.retryInstall"/);
});

test("Outbound Nodes manages fixed UDP relays through the HY2 apply job", () => {
  const relay = readFileSync(new URL("../src/views/xray/fixed-udp-relays.vue", import.meta.url), "utf8");
  const nodes = readFileSync(new URL("../src/views/xray/nodes.vue", import.meta.url), "utf8");
  assert.match(nodes, /const activeLane = ref\("standard"\)/);
  assert.match(nodes, /<el-tabs v-model="activeLane" class="route-tabs">/);
  assert.match(nodes, /<el-tab-pane :label="\$t\('xray\.standardRoutes'\)" name="standard" lazy>\s*<StandardRoutes :install-locked="installLocked"/);
  assert.match(nodes, /<el-tab-pane :label="\$t\('xray\.relayTitle'\)" name="strict" lazy>\s*<FixedUDPRelays :active="activeLane === 'strict'" \/>/);
  assert.match(nodes, /name="local" lazy>\s*<LocalExitPeers/);
  assert.match(relay, /xray\.relayTunnelSource/);
  assert.match(relay, /xray\.relayLocalTarget/);
  assert.match(relay, /xray\.forExit[\s\S]*?copyTarget\(inventory\.relayIP\)/);
  assert.match(relay, /copyTarget\(row\.clientAddr \|\| row\.addr\)[\s\S]*?xray\.forLocal/);
  assert.doesNotMatch(relay, /copyTarget\(row\.addr\)|copyTarget\(part\)/);
  assert.match(nodes, /name="runtime" lazy>\s*<OutboundRuntime/);
  assert.doesNotMatch(nodes, /el-collapse/);
  assert.doesNotMatch(nodes, /getXrayStatusApi|editor\.uuid/);
  assert.doesNotMatch(relay, /legacyAdapterAccounts|legacyAdapterCheckFailed/);
  assert.match(relay, /!inventory\?\.supported \|\| loading/);
  assert.doesNotMatch(relay, /installLocked/);
  assert.match(relay, /addFixedUDPRelayApi\(relay\)/);
  assert.match(relay, /class="hui-edit-value"[^>]+@click="openEditor\(row\)"/);
  assert.match(relay, /v-model="draft.endpoint"/);
  assert.match(relay, /updateFixedUDPRelayApi\(previousName.value, relay\)/);
  assert.match(relay, /await confirmDelete[\s\S]*?deleteFixedUDPRelayApi\(relay.name\)/);
  assert.doesNotMatch(relay, /openAdvanced|HysteriaList/);
  assert.match(relay, /await waitForHysteria2Job\(job, \(\) => pageClosed\)/);
  assert.match(relay, /result\.state === "failed"[\s\S]*?saveError\.value = result\.error/);
  assert.doesNotMatch(relay, /saveXrayDraftApi|applyXrayApi|getHysteria2ConfigApi/);
});

test("account rows and outbound tables use protocol-specific icons without an account search bar", () => {
  const accounts = readFileSync(new URL("../src/views/account/list/index.vue", import.meta.url), "utf8");
  const icon = readFileSync(new URL("../src/components/RouteIcon.vue", import.meta.url), "utf8");
  assert.match(component, /<RouteIcon :kind="scope\.row\.protocol"\s*\/>/);
  assert.match(accounts, /item\.source === "local_exit" \? "relay-local" : item\.type === "udprelay" \? "relay"/);
  assert.match(accounts, /#prefix>\s*<RouteIcon :kind="outboundIcon\(dataForm\.outbound\)"/);
  assert.match(accounts, /<RouteIcon v-if="relayAccount" :kind="outboundIcon\(item\.name\)"/);
  assert.doesNotMatch(accounts, /account-filters|common\.search/);
  for (const protocol of ["vless", "hy2", "socks5", "http", "relay"]) {
    assert.match(icon, new RegExp(`kind === '${protocol}'`));
  }
});
