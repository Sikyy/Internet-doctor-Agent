package router

import "time"

type RouterInfo struct {
	Brand    string `json:"brand"`
	Model    string `json:"model"`
	Firmware string `json:"firmware"`
	IP       string `json:"ip"`
}

type RouterStatus struct {
	Uptime   time.Duration `json:"uptime_seconds"`
	WANType  string        `json:"wan_type"`
	WANIP    string        `json:"wan_ip"`
	LANIP    string        `json:"lan_ip"`
	CPUUsage float64       `json:"cpu_usage"`
	MemUsage float64       `json:"mem_usage"`
}

type Client struct {
	MAC       string  `json:"mac"`
	IP        string  `json:"ip"`
	Hostname  string  `json:"hostname"`
	Online    bool    `json:"online"`
	Interface string  `json:"interface"`
	UpSpeed   float64 `json:"up_speed"`
	DownSpeed float64 `json:"down_speed"`
}

type WiFiBand struct {
	SSID    string `json:"ssid"`
	Channel int    `json:"channel"`
	Band    string `json:"band"`
	Clients int    `json:"clients"`
	Signal  int    `json:"signal_dbm"`
}

type MeshNode struct {
	MAC      string   `json:"mac"`
	IP       string   `json:"ip"`
	Model    string   `json:"model"`
	Role     string   `json:"role"`
	Band     string   `json:"band,omitempty"`
	Clients  []Client `json:"clients,omitempty"`
	Online   bool     `json:"online"`
	ConnType string   `json:"conn_type"`
}

type WANLink struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	IP       string `json:"ip,omitempty"`
	Status   string `json:"status"`
	Priority int    `json:"priority"`
}

type DiscoveredDevice struct {
	IP       string `json:"ip"`
	MAC      string `json:"mac,omitempty"`
	Hostname string `json:"hostname,omitempty"`
	Model    string `json:"model,omitempty"`
	Type     string `json:"type"`
	Source   string `json:"source"`
}

type Credentials struct {
	IP       string `json:"ip" yaml:"ip"`
	Username string `json:"username" yaml:"username"`
	Password string `json:"password,omitempty" yaml:"-"`
}

type MDNSService struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	IP       string `json:"ip"`
	Port     int    `json:"port,omitempty"`
	Hostname string `json:"hostname"`
	DevType  string `json:"dev_type"`
}

type WiFiNetwork struct {
	SSID     string `json:"ssid"`
	BSSID    string `json:"bssid"`
	Channel  int    `json:"channel"`
	Band     string `json:"band"`
	Signal   int    `json:"signal"`
	Security string `json:"security"`
}

type WiFiGroup struct {
	BSSIDPrefix string        `json:"bssid_prefix,omitempty"`
	SSIDStem    string        `json:"ssid_stem,omitempty"`
	Vendor      string        `json:"vendor,omitempty"`
	Networks    []WiFiNetwork `json:"networks"`
	IsMine      bool          `json:"is_mine"`
}

type UPnPWANInfo struct {
	ExternalIP     string `json:"external_ip"`
	ConnectionType string `json:"connection_type"`
	Status         string `json:"status"`
}

type TraceHop struct {
	Hop     int    `json:"hop"`
	IP      string `json:"ip"`
	RTT     string `json:"rtt"`
	IsLocal bool   `json:"is_local"`
}

type TraceResult struct {
	Hops      []TraceHop `json:"hops"`
	DoubleNAT bool       `json:"double_nat"`
	HopCount  int        `json:"hop_count"`
}

type DiscoveryResult struct {
	LANDevices  []LANDevice        `json:"lan_devices"`
	MDNSDevices []MDNSService      `json:"mdns_devices"`
	SSDPDevices []DiscoveredDevice `json:"ssdp_devices"`
	WiFiGroups  []WiFiGroup        `json:"wifi_groups"`
	WAN         *UPnPWANInfo       `json:"wan,omitempty"`
	Trace       *TraceResult       `json:"trace,omitempty"`
}
