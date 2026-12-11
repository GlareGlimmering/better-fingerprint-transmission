export function relayEndpoint(address: string, port: number | undefined): string | undefined {
  if (port === undefined || !Number.isInteger(port) || port < 1 || port > 65535) return;
  if (isRelayDomain(address)) return address.trim().toLowerCase().replace(/\.$/, "") + ":" + port;
  const ip = address.trim();
  const octets = ip.split(".");
  if (
    octets.length !== 4 ||
    octets.some(octet => !/^(0|[1-9][0-9]{0,2})$/.test(octet) || Number(octet) > 255)
  ) return;

  const first = Number(octets[0]);
  if (ip === "0.0.0.0" || (first >= 224 && first <= 239) || ip === "255.255.255.255") return;
  return ip + ":" + port;
}

export function isRelayDomain(address: string): boolean {
  const host = address.trim().replace(/\.$/, "");
  const labels = host.split(".");
  return host.length <= 253 && labels.length > 1 && !/^\d+$/.test(labels[labels.length - 1]) &&
    labels.every(label => /^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$/.test(label));
}
