export interface AccountOutboundOption {
  name: string;
  label?: string;
  source?: string;
  type: string;
}

export function hasUnavailableBinding(outbounds: AccountOutboundOption[], binding: string | undefined): boolean {
  return !!binding && !outbounds.some(item => item.name.toLowerCase() === binding.toLowerCase());
}

export interface AccountOutboundFormState {
  options: AccountOutboundOption[];
  disabled: boolean;
  noOptions: boolean;
  admin: boolean;
}

export function buildAccountOutboundFormState(
  outbounds: AccountOutboundOption[],
  role: string | undefined,
  relay = false
): AccountOutboundFormState {
  const options = outbounds.filter((item) => {
    const type = item.type.trim().toLowerCase();
    return relay ? type === "udprelay" : ["direct", "socks5", "vless", "http", "hy2"].includes(type);
  });
  const admin = role === "admin";
  return {
    options,
    disabled: admin || options.length === 0,
    noOptions: options.length === 0,
    admin,
  };
}
