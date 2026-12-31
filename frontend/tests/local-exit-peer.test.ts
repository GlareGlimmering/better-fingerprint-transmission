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

test("local Exit keeps the key masked and copies the complete endpoint", () => {
  const card = readFileSync(new URL("../src/views/xray/local-exit-peers.vue", import.meta.url), "utf8");
  const editor = readFileSync(new URL("../src/views/xray/local-exit-peer-editor.vue", import.meta.url), "utf8");
  assert.match(card, /@click="copyValue\(inventory\.targets\[peer\.id\]\)"/);
  assert.doesNotMatch(card, /targetIPv4|targetPort|installLocked/);
  assert.doesNotMatch(card, /key-mask|localExitPublicKey|localExitCopyKey/);
  assert.match(card, /class="source-blocks hui-edit-value" :disabled="saving" @click="open\(peer\)"/);
  assert.match(card, /await copyLocalExitSetupApi\(peer\.id\)/);
  assert.match(card, /await ElMessageBox\.confirm\(t\("xray\.localExitRotateConfirm",/);
  assert.match(card, /xray\.relayLocalTarget/);
  assert.match(card, /xray\.exitSetupLabel/);
  assert.doesNotMatch(card, /BFT Exit IP:Port|BFT Exit setup/);
  assert.match(card, /copyText\(data\.setup\)/);
  assert.match(card, /rotateLocalExitKeyApi\(peer\.id\)/);
  assert.ok(editor.includes('v-if="!peer || replaceLocalKey"'));
  assert.ok(editor.includes(`v-model="draft.publicKey" type="password" autocomplete="new-password"`));
  assert.doesNotMatch(editor, /show-password/);
  assert.ok(editor.includes('props.peer && !replaceLocalKey.value ? "" : draft.publicKey.trim()'));
  assert.ok(editor.includes('saving || replaceLocalKey'));
  assert.ok(editor.includes('replaceLocalKey.value = false'));
  assert.doesNotMatch(editor, /peer\?\.publicKey/);
  assert.doesNotMatch(card, /inventory\.publicKey/);
  assert.doesNotMatch(card, /copyValue.*peer[.]tunnelIPv4/);
  assert.equal(card.match(/hui-handoff-copy/g)?.length, 2);
  const remote = readFileSync(new URL("../src/views/xray/fixed-udp-relays.vue", import.meta.url), "utf8");
  assert.equal(remote.match(/hui-handoff-copy/g)?.length, 2);
  assert.match(editor, /v-model\.trim="draft\.requestedIPv4"/);
  assert.doesNotMatch(editor, /copyTunnelIPv4|copyText/);
});
