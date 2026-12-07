import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { addPeerSource, preparePeerSources } from "../src/views/xray/local-exit-peer-sources.ts";

test("a peer source is normalized without changing the previous draft", () => {
  const earlier = ["10.0.0.1/32"];
  assert.deepEqual(addPeerSource(earlier, " 192.168.50.10 "), {
    sources: ["10.0.0.1/32", "192.168.50.10/32"],
  });
  assert.deepEqual(earlier, ["10.0.0.1/32"]);
});

test("peer sources reject public, ambiguous, duplicate and non-host addresses", () => {
  for (const item of ["1.1.1.1", "192.168.50.256", "10.00.0.1", "192.168.50.1/24", "2001:db8::1", "172.32.0.1"]) {
    assert.deepEqual(addPeerSource([], item), { error: "peerSourceInvalid" });
  }
  assert.deepEqual(addPeerSource(["172.16.0.1/32"], "172.16.0.1"), { error: "peerSourceDuplicate" });
  const full = Array.from({ length: 32 }, (_, i) => "10.0.0." + (i + 1) + "/32");
  assert.deepEqual(addPeerSource(full, "10.0.0.33"), { error: "peerSourceLimit" });
});

test("saving includes a pending address or reports why it cannot be included", () => {
  assert.deepEqual(preparePeerSources([], "192.168.50.10/32"), { sources: ["192.168.50.10/32"] });
  assert.deepEqual(preparePeerSources(["10.0.0.1/32"], ""), { sources: ["10.0.0.1/32"] });
  assert.deepEqual(preparePeerSources([], "not an address"), { error: "peerSourceInvalid" });
});

test("local Exit keeps the key masked and offers separate click-to-copy targets", () => {
  const card = readFileSync(new URL("../src/views/xray/local-exit-peers.vue", import.meta.url), "utf8");
  const editor = readFileSync(new URL("../src/views/xray/local-exit-peer-editor.vue", import.meta.url), "utf8");
  assert.match(card, /@click="copyValue\(targetIPv4\)"/);
  assert.match(card, /@click="copyValue\(targetPort\)"/);
  assert.match(card, /type="password"[\s\S]*?readonly/);
  assert.match(card, /await copyLocalExitPublicKeyApi\(\)/);
  assert.match(card, /await ElMessageBox\.confirm\(t\("xray\.localExitRotateConfirm"\)/);
  assert.doesNotMatch(card, /inventory\.publicKey/);
  assert.match(card, /@click="copyValue\(row\.tunnelIPv4\)"/);
  assert.match(editor, /:model-value="peer\.tunnelIPv4" readonly/);
  assert.match(editor, /const address = props\.peer\?\.tunnelIPv4;[\s\S]*?copyText\(address\)/);
});
