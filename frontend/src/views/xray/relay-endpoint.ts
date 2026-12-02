export function relayEndpoint(address: string, port: number | undefined): string | undefined {
  const ip = address.trim();
  const octets = ip.split(".");
  if (
    octets.length !== 4 ||
    octets.some(octet => !/^(0|[1-9][0-9]{0,2})$/.test(octet) || Number(octet) > 255)
  ) return;

  const first = Number(octets[0]);
  if (ip === "0.0.0.0" || (first >= 224 && first <= 239) || ip === "255.255.255.255") return;
  if (port === undefined || !Number.isInteger(port) || port < 1 || port > 65535) return;
  return ip + ":" + port;
}
