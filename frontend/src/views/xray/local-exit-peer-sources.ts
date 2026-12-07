export const maxPeerSources = 32;

export type PeerSourceError = "peerSourceInvalid" | "peerSourceDuplicate" | "peerSourceLimit";

export function addPeerSource(
  sources: readonly string[],
  input: string,
): { sources: string[] } | { error: PeerSourceError } {
  const value = input.trim();
  const host = value.endsWith("/32") ? value.slice(0, -3) : value;
  const octets = host.split(".");
  if (octets.length !== 4 || octets.some(part => !/^(0|[1-9][0-9]{0,2})$/.test(part) || Number(part) > 255)) {
    return { error: "peerSourceInvalid" };
  }
  const [first, second] = octets.map(Number);
  if (!(first === 10 || (first === 172 && second >= 16 && second <= 31) || (first === 192 && second === 168))) {
    return { error: "peerSourceInvalid" };
  }
  const source = host + "/32";
  if (sources.includes(source)) return { error: "peerSourceDuplicate" };
  if (sources.length >= maxPeerSources) return { error: "peerSourceLimit" };
  return { sources: [...sources, source] };
}

export function preparePeerSources(sources: readonly string[], pending: string) {
  return pending.trim() ? addPeerSource(sources, pending) : { sources: [...sources] };
}
