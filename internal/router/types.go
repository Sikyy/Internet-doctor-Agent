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

type Credentials struct {
	IP       string `json:"ip" yaml:"ip"`
	Username string `json:"username" yaml:"username"`
	Password string `json:"password,omitempty" yaml:"-"`
}
