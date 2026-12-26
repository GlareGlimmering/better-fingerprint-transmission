export interface SystemMonitorVo {
  huiVersion: string;
  cpuPercent: number;
  diskPercent: number;
  memPercent: number;
}

export interface UDPFragments {
  uplink: { received: number; fragments: number; reassembled: number; expired: number; conflicts: number; evicted: number };
  downlink: { original: number; fragmented: number; fragmentsSent: number; sendFailures: number; idExhausted: number; maxFragmentPayload: number; sendMicros: number };
}

export interface UDPIngress {
  port: number;
  socket: "listening" | "loopback" | "off" | "unknown";
  firewall: "allowed" | "blocked" | "unknown";
}

export interface Hysteria2MonitorVo {
  ingress?: UDPIngress;
  udpFragments?: UDPFragments | null;
  userTotal: number;
  deviceTotal: number;
  version: string;
  running: boolean;
}

export interface AccountTrafficVo {
  username: string;
  upload: number;
  download: number;
  total: number;
}

export interface TrafficMonitorVo {
  upload: number;
  download: number;
  total: number;
  topUsers: AccountTrafficVo[];
}
