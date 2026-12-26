package vo

type SystemMonitorVo struct {
	HUIVersion  string  `json:"huiVersion"`
	CpuPercent  float64 `json:"cpuPercent"`
	MemPercent  float64 `json:"memPercent"`
	DiskPercent float64 `json:"diskPercent"`
}

type UDPIngress struct {
	Port     int    `json:"port"`
	Socket   string `json:"socket"`
	Firewall string `json:"firewall"`
}
type Hysteria2MonitorVo struct {
	UDPFragments map[string]map[string]uint64 `json:"udpFragments"`
	Ingress     *UDPIngress `json:"ingress,omitempty"`
	UserTotal   int64       `json:"userTotal"`   // 在线用户数
	DeviceTotal int64       `json:"deviceTotal"` // 在线设备数
	Version     string      `json:"version"`     // 版本
	Running     bool        `json:"running"`     // 运行状态
}

type AccountTrafficVo struct {
	Username string `json:"username"`
	Upload   int64  `json:"upload"`
	Download int64  `json:"download"`
	Total    int64  `json:"total"`
}

type TrafficMonitorVo struct {
	Upload   int64              `json:"upload"`
	Download int64              `json:"download"`
	Total    int64              `json:"total"`
	TopUsers []AccountTrafficVo `json:"topUsers"`
}
