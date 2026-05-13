package router

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type ISPInfo struct {
	Name    string `json:"name"`
	Country string `json:"country"`
	City    string `json:"city"`
	ASN     string `json:"asn"`
}

type ISPHint struct {
	ONTModels     []string `json:"ont_models,omitempty"`
	CommonRouters []string `json:"common_routers,omitempty"`
	Tip           string   `json:"tip,omitempty"`
}

type DetectResult struct {
	Gateway           *RouterInfo        `json:"gateway"`
	Router            *RouterInfo        `json:"router,omitempty"`
	IsONT             bool               `json:"is_ont"`
	Adapter           Adapter            `json:"-"`
	AllDevices        []RouterInfo       `json:"devices,omitempty"`
	LANDevices        []LANDevice        `json:"lan_devices,omitempty"`
	DiscoveredDevices []DiscoveredDevice `json:"discovered_devices,omitempty"`
	MeshNodes         []MeshNode         `json:"mesh_nodes,omitempty"`
	WANLinks          []WANLink          `json:"wan_links,omitempty"`
	ISP               *ISPInfo           `json:"isp,omitempty"`
	Hint              *ISPHint           `json:"hint,omitempty"`
}

func AutoDetect(ctx context.Context, gatewayIP string) (*RouterInfo, *Adapter, error) {
	for _, entry := range registry {
		adapter := entry.factory()
		info, err := adapter.Detect(ctx, gatewayIP)
		if err == nil && info != nil {
			a := Adapter(adapter)
			return info, &a, nil
		}
	}
	return detectByHTTP(ctx, gatewayIP)
}

func SmartDetect(ctx context.Context, gatewayIP string) *DetectResult {
	clearHTMLCache()
	result := &DetectResult{}

	type ispResult struct{ info *ISPInfo }
	ispCh := make(chan ispResult, 1)
	go func() {
		ispCh <- ispResult{info: FetchISPInfo(ctx)}
	}()

	lanCh := make(chan []LANDevice, 1)
	go func() {
		lanCh <- ScanLAN(ctx, gatewayIP)
	}()

	ssdpCh := make(chan []DiscoveredDevice, 1)
	go func() {
		ssdpCh <- DiscoverSSDP(ctx, 3*time.Second)
	}()

	html, raw, htmlOK := fetchHTML(ctx, gatewayIP)

	gwInfo := &RouterInfo{IP: gatewayIP, Brand: "unknown", Model: "Gateway"}
	if htmlOK {
		info, _ := identifyBrand(gatewayIP, html)
		if info != nil {
			gwInfo = info
		}
	}
	result.Gateway = gwInfo

	if gwInfo.Brand != "unknown" && gwInfo.Brand != "" {
		for _, entry := range registry {
			adapter := entry.factory()
			if adapter.Name() == gwInfo.Brand {
				result.Adapter = adapter
				break
			}
		}
		result.Router = gwInfo
		if ir := <-ispCh; ir.info != nil {
			result.ISP = ir.info
		}
		result.LANDevices = filterLANDevices(<-lanCh, result.Router)
		result.DiscoveredDevices = <-ssdpCh
		return result
	}

	if htmlOK {
		ontDetail := probeONTContent(ctx, gatewayIP, html, raw)
		if ontDetail != nil {
			result.IsONT = true
			gwInfo.Brand = ontDetail.Brand
			gwInfo.Model = ontDetail.Model
			gwInfo.Firmware = ontDetail.Serial

			secondaryIPs := buildScanList(gatewayIP)
			found := scanForRouters(ctx, secondaryIPs)
			result.AllDevices = found

			for i := range found {
				if found[i].Brand != "unknown" && found[i].Brand != "" {
					result.Router = &found[i]
					for _, entry := range registry {
						adapter := entry.factory()
						if adapter.Name() == found[i].Brand {
							result.Adapter = adapter
							break
						}
					}
					break
				}
			}
			if result.Router == nil && len(found) > 0 {
				result.Router = &found[0]
			}
		} else {
			result.Router = gwInfo
		}
	} else {
		result.Router = gwInfo
	}

	if ir := <-ispCh; ir.info != nil {
		result.ISP = ir.info
		result.Hint = matchISPHint(ir.info)
	}
	result.LANDevices = filterLANDevices(<-lanCh, result.Router)
	result.DiscoveredDevices = <-ssdpCh
	return result
}

func filterLANDevices(devices []LANDevice, routerInfo *RouterInfo) []LANDevice {
	if routerInfo == nil {
		return devices
	}
	filtered := make([]LANDevice, 0, len(devices))
	for _, d := range devices {
		if d.IP != routerInfo.IP {
			filtered = append(filtered, d)
		}
	}
	return filtered
}

func identifyBrand(ip string, html string) (*RouterInfo, *Adapter) {
	info := &RouterInfo{IP: ip}
	switch {
	case strings.Contains(html, "luci") || strings.Contains(html, "uhttpd"):
		info.Brand = "openwrt"
		info.Model = "OpenWrt Router"
	case strings.Contains(html, "tp-link") || strings.Contains(html, "tplinkwifi"):
		info.Brand = "tp-link"
		info.Model = "TP-Link Router"
	case strings.Contains(html, "xiaomi") || strings.Contains(html, "miwifi"):
		info.Brand = "xiaomi"
		info.Model = "Xiaomi Router"
	case strings.Contains(html, "asus") || strings.Contains(html, "asusrouter"):
		info.Brand = "asus"
		info.Model = "ASUS Router"
	case strings.Contains(html, "netgear"):
		info.Brand = "netgear"
		info.Model = "Netgear Router"
	case strings.Contains(html, "mercury") || strings.Contains(html, "melogin"):
		info.Brand = "mercury"
		info.Model = "Mercury Router"
	case strings.Contains(html, "tenda") || strings.Contains(html, "tendawifi"):
		info.Brand = "tenda"
		info.Model = "Tenda Router"
	case strings.Contains(html, "fast") && strings.Contains(html, "falogin"):
		info.Brand = "fast"
		info.Model = "FAST Router"
	case strings.Contains(html, "h3c") || strings.Contains(html, "magic"):
		info.Brand = "h3c"
		info.Model = "H3C Router"
	default:
		return nil, nil
	}
	return info, nil
}

type ONTDetail struct {
	Brand    string
	Model    string
	Serial   string
	Operator string
	HasWiFi  bool
}

func probeONTContent(ctx context.Context, ip string, html string, raw string) *ONTDetail {
	ontKeywords := []string{
		"get_operator", "operators_code", "operator_name",
		"gpon", "epon", "ont", "onu",
		"huawei", "hg8", "hg6", "zte", "zxhn", "f6",
		"fiberhome", "nokia", "alcatel",
		"china telecom", "china unicom", "china mobile",
		"中国电信", "中国联通", "中国移动",
		"pldt", "3bb", "ais", "true",
	}
	isONT := false
	for _, kw := range ontKeywords {
		if strings.Contains(html, kw) {
			isONT = true
			break
		}
	}
	if !isONT {
		return nil
	}

	detail := &ONTDetail{Brand: "unknown", Model: "ONT/Modem"}

	switch {
	case strings.Contains(html, "get_operator") && strings.Contains(html, "operators_code"):
		detail.Brand = "fiberhome"
		detail.Model = "FiberHome ONT"
		probeFiberHome(ctx, ip, detail)
	case strings.Contains(html, "hg8") || (strings.Contains(html, "huawei") && (strings.Contains(html, "gpon") || strings.Contains(html, "ont"))):
		detail.Brand = "huawei"
		detail.Model = "Huawei ONT"
		probeHuaweiONT(raw, detail)
	case strings.Contains(html, "zxhn") || strings.Contains(html, "f6") && strings.Contains(html, "zte"):
		detail.Brand = "zte"
		detail.Model = "ZTE ONT"
		probeZTEONT(raw, detail)
	case strings.Contains(html, "nokia") || strings.Contains(html, "alcatel"):
		detail.Brand = "nokia"
		detail.Model = "Nokia ONT"
	}

	return detail
}

func probeFiberHome(ctx context.Context, ip string, d *ONTDetail) {
	client := &http.Client{
		Timeout:   3 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	}
	url := fmt.Sprintf("http://%s/cgi-bin/ajax?ajaxmethod=get_operator&_=0.1", ip)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return
	}
	resp, err := client.Do(req)
	if err != nil {
		return
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	resp.Body.Close()

	var data struct {
		SerialNumber string `json:"SerialNumber"`
		OperatorName string `json:"operator_name"`
	}
	if json.Unmarshal(body, &data) != nil {
		return
	}
	if data.SerialNumber != "" {
		d.Serial = data.SerialNumber
		prefix := strings.ToUpper(data.SerialNumber)
		switch {
		case strings.HasPrefix(prefix, "FHTT"):
			d.Model = "FiberHome AN5506"
		case strings.HasPrefix(prefix, "ALCL"):
			d.Model = "FiberHome AN5506-04"
		default:
			d.Model = "FiberHome ONT (S/N: " + data.SerialNumber + ")"
		}
	}
	if data.OperatorName != "" {
		d.Operator = data.OperatorName
	}
}

func probeHuaweiONT(html string, d *ONTDetail) {
	lower := strings.ToLower(html)
	models := []struct {
		keyword string
		model   string
	}{
		{"hg8245", "Huawei HG8245"},
		{"hg8145", "Huawei HG8145V"},
		{"hg8045", "Huawei HG8045Q"},
		{"hg8346", "Huawei HG8346M"},
		{"hs8145", "Huawei HS8145V"},
		{"hg8546", "Huawei HG8546M"},
		{"hg6543", "Huawei HG6543C"},
		{"hg8010", "Huawei HG8010H"},
	}
	for _, m := range models {
		if strings.Contains(lower, m.keyword) {
			d.Model = m.model
			return
		}
	}
}

func probeZTEONT(html string, d *ONTDetail) {
	lower := strings.ToLower(html)
	models := []struct {
		keyword string
		model   string
	}{
		{"f609", "ZTE F609"},
		{"f660", "ZTE F660"},
		{"f670", "ZTE F670L"},
		{"f677", "ZTE F677"},
		{"f663", "ZTE F663N"},
		{"f450", "ZTE F450"},
		{"f627", "ZTE F627"},
		{"f668", "ZTE F668"},
	}
	for _, m := range models {
		if strings.Contains(lower, m.keyword) {
			d.Model = m.model
			return
		}
	}
}

func buildScanList(gatewayIP string) []string {
	gatewayPrefix := ""
	if idx := strings.LastIndex(gatewayIP, "."); idx > 0 {
		gatewayPrefix = gatewayIP[:idx]
	}

	candidates := []string{
		"192.168.0.1",
		"192.168.31.1",  // Xiaomi/Redmi
		"192.168.2.1",
		"192.168.3.1",   // Huawei consumer
		"192.168.10.1",
		"192.168.100.1",
		"10.0.0.1",
		"10.0.0.138",    // some TP-Link repeaters
		"192.168.68.1",  // TP-Link Deco
		"192.168.50.1",  // ASUS
	}

	if gatewayPrefix != "" {
		hasGWSubnet := false
		for _, c := range candidates {
			if strings.HasPrefix(c, gatewayPrefix+".") {
				hasGWSubnet = true
				break
			}
		}
		if !hasGWSubnet {
			candidates = append([]string{gatewayPrefix + ".1"}, candidates...)
		}
	}

	var filtered []string
	for _, c := range candidates {
		if c != gatewayIP {
			filtered = append(filtered, c)
		}
	}
	return filtered
}

func scanForRouters(ctx context.Context, ips []string) []RouterInfo {
	type result struct {
		info RouterInfo
		ok   bool
	}

	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	results := make([]result, len(ips))
	var wg sync.WaitGroup

	for i, ip := range ips {
		wg.Add(1)
		go func(idx int, addr string) {
			defer wg.Done()

			conn, err := net.DialTimeout("tcp", addr+":80", 800*time.Millisecond)
			if err != nil {
				return
			}
			conn.Close()

			info, _, _ := detectByHTTP(ctx, addr)
			if info != nil {
				results[idx] = result{info: *info, ok: true}
			}
		}(i, ip)
	}
	wg.Wait()

	var found []RouterInfo
	for _, r := range results {
		if r.ok {
			found = append(found, r.info)
		}
	}
	return found
}

var (
	htmlCacheMu sync.Mutex
	htmlCache   = map[string]string{}
)

func fetchHTML(ctx context.Context, ip string) (html string, raw string, ok bool) {
	htmlCacheMu.Lock()
	if cached, found := htmlCache[ip]; found {
		htmlCacheMu.Unlock()
		return strings.ToLower(cached), cached, true
	}
	htmlCacheMu.Unlock()

	client := &http.Client{
		Timeout: 3 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	for _, scheme := range []string{"http", "https"} {
		url := fmt.Sprintf("%s://%s/", scheme, ip)
		req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
		if err != nil {
			continue
		}
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		resp.Body.Close()

		raw = string(body)
		htmlCacheMu.Lock()
		htmlCache[ip] = raw
		htmlCacheMu.Unlock()
		return strings.ToLower(raw), raw, true
	}
	return "", "", false
}

func clearHTMLCache() {
	htmlCacheMu.Lock()
	htmlCache = map[string]string{}
	htmlCacheMu.Unlock()
}

func detectByHTTP(ctx context.Context, ip string) (*RouterInfo, *Adapter, error) {
	html, _, ok := fetchHTML(ctx, ip)
	if !ok {
		return nil, nil, fmt.Errorf("no web interface found at %s", ip)
	}

	info := &RouterInfo{IP: ip}

	switch {
	case strings.Contains(html, "luci") || strings.Contains(html, "uhttpd"):
		info.Brand = "openwrt"
		info.Model = "OpenWrt Router"
	case strings.Contains(html, "tp-link") || strings.Contains(html, "tplinkwifi"):
		info.Brand = "tp-link"
		info.Model = "TP-Link Router"
	case strings.Contains(html, "xiaomi") || strings.Contains(html, "miwifi"):
		info.Brand = "xiaomi"
		info.Model = "Xiaomi Router"
	case strings.Contains(html, "asus") || strings.Contains(html, "asusrouter"):
		info.Brand = "asus"
		info.Model = "ASUS Router"
	case strings.Contains(html, "netgear"):
		info.Brand = "netgear"
		info.Model = "Netgear Router"
	case strings.Contains(html, "mercury") || strings.Contains(html, "melogin"):
		info.Brand = "mercury"
		info.Model = "Mercury Router"
	case strings.Contains(html, "tenda") || strings.Contains(html, "tendawifi"):
		info.Brand = "tenda"
		info.Model = "Tenda Router"
	case strings.Contains(html, "fast") && strings.Contains(html, "falogin"):
		info.Brand = "fast"
		info.Model = "FAST Router"
	case strings.Contains(html, "h3c") || strings.Contains(html, "magic"):
		info.Brand = "h3c"
		info.Model = "H3C Router"
	default:
		info.Brand = "unknown"
		info.Model = "Router"
	}

	return info, nil, nil
}

func probeONTFromHTML(ctx context.Context, ip string) *ONTDetail {
	html, raw, ok := fetchHTML(ctx, ip)
	if !ok {
		return nil
	}
	return probeONTContent(ctx, ip, html, raw)
}

func FetchISPInfo(ctx context.Context) *ISPInfo {
	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequestWithContext(ctx, "GET", "https://ipinfo.io/json", nil)
	if err != nil {
		return nil
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	var raw struct {
		IP      string `json:"ip"`
		City    string `json:"city"`
		Country string `json:"country"`
		Org     string `json:"org"`
	}
	if json.NewDecoder(resp.Body).Decode(&raw) != nil {
		return nil
	}

	asn := ""
	if parts := strings.SplitN(raw.Org, " ", 2); len(parts) > 0 {
		asn = parts[0]
	}
	return &ISPInfo{Name: raw.Org, Country: raw.Country, City: raw.City, ASN: asn}
}

type ispProfile struct {
	keywords      []string
	ontModels     []string
	commonRouters []string
}

var ispDB = []ispProfile{
	// Indonesia
	{keywords: []string{"telkom", "indihome", "as7713"}, ontModels: []string{"ZTE F609/F660A", "Huawei HG8245H"}, commonRouters: []string{"TP-Link", "Tenda", "Xiaomi"}},
	{keywords: []string{"biznet", "as17451"}, ontModels: []string{"Nokia G-240W", "ZTE F670L"}, commonRouters: []string{"TP-Link", "ASUS", "Xiaomi"}},
	// China
	{keywords: []string{"china telecom", "chinanet", "中国电信", "as4134", "as4812"}, ontModels: []string{"Huawei HG8145V/HG8245H", "ZTE F450/F627"}, commonRouters: []string{"TP-Link", "Xiaomi", "Huawei", "Mercury", "Tenda", "H3C"}},
	{keywords: []string{"china unicom", "中国联通", "as4837", "as9929"}, ontModels: []string{"Huawei HG8346M", "ZTE F677"}, commonRouters: []string{"TP-Link", "Xiaomi", "Huawei", "Mercury", "Tenda"}},
	{keywords: []string{"china mobile", "中国移动", "as9808", "as56040"}, ontModels: []string{"Huawei HS8145V", "ZTE F663N"}, commonRouters: []string{"TP-Link", "Xiaomi", "Huawei", "Mercury", "H3C"}},
	// Thailand
	{keywords: []string{"3bb", "as45758"}, ontModels: []string{"ZTE F668", "Huawei HG8245H"}, commonRouters: []string{"TP-Link", "Tenda", "ASUS"}},
	{keywords: []string{"ais fibre", "as131445"}, ontModels: []string{"Nokia", "Huawei HG8145V"}, commonRouters: []string{"TP-Link", "ASUS", "Xiaomi"}},
	{keywords: []string{"true online", "true corp", "as7470"}, ontModels: []string{"ZTE F670L", "Huawei"}, commonRouters: []string{"TP-Link", "ASUS", "Tenda"}},
	// Philippines
	{keywords: []string{"pldt", "as9299"}, ontModels: []string{"Huawei HG8145V", "ZTE F670L"}, commonRouters: []string{"TP-Link", "Tenda", "ASUS"}},
	{keywords: []string{"globe", "as4775"}, ontModels: []string{"Huawei HG8145V", "ZTE"}, commonRouters: []string{"TP-Link", "Xiaomi", "Tenda"}},
	// Malaysia
	{keywords: []string{"tm net", "unifi", "as4788"}, ontModels: []string{"Huawei HG8145V", "Nokia G-240W"}, commonRouters: []string{"TP-Link", "ASUS", "Xiaomi"}},
	// Vietnam
	{keywords: []string{"vnpt", "as45899"}, ontModels: []string{"Huawei HG8145V", "Nokia G-240W"}, commonRouters: []string{"TP-Link", "Tenda", "Xiaomi"}},
	{keywords: []string{"viettel", "as7552"}, ontModels: []string{"Huawei", "ZTE"}, commonRouters: []string{"TP-Link", "Tenda"}},
	// Japan
	{keywords: []string{"ntt", "as2516", "as4713"}, ontModels: []string{"Huawei HG8045Q", "NTT ONU"}, commonRouters: []string{"Buffalo", "NEC", "ASUS", "TP-Link"}},
	{keywords: []string{"softbank", "as17676"}, ontModels: []string{"Huawei HG8045D"}, commonRouters: []string{"Buffalo", "NEC", "TP-Link"}},
	// South Korea
	{keywords: []string{"as4766", "korea telecom", "kt "}, ontModels: []string{"Huawei", "Samsung ONT"}, commonRouters: []string{"ipTIME", "ASUS", "TP-Link"}},
	{keywords: []string{"as9318", "sk broadband", "skt"}, ontModels: []string{"Huawei", "Samsung ONT"}, commonRouters: []string{"ipTIME", "ASUS"}},
	// India
	{keywords: []string{"jio", "as55836"}, ontModels: []string{"Nokia G-010G", "Huawei"}, commonRouters: []string{"TP-Link", "Tenda", "Netgear"}},
	{keywords: []string{"airtel", "as9498"}, ontModels: []string{"Nokia", "ZTE"}, commonRouters: []string{"TP-Link", "Tenda", "Netgear"}},
	// US / Europe (generic)
	{keywords: []string{"comcast", "xfinity", "as7922"}, ontModels: []string{"Arris/Motorola Gateway"}, commonRouters: []string{"Netgear", "ASUS", "TP-Link", "Linksys"}},
	{keywords: []string{"at&t", "as7018"}, ontModels: []string{"Nokia/Alcatel ONT"}, commonRouters: []string{"Netgear", "ASUS", "TP-Link"}},
	{keywords: []string{"verizon", "as701"}, ontModels: []string{"Nokia/Alcatel ONT"}, commonRouters: []string{"Netgear", "ASUS", "TP-Link"}},
	{keywords: []string{"deutsche telekom", "as3320"}, ontModels: []string{"Speedport"}, commonRouters: []string{"FRITZ!Box", "TP-Link", "ASUS"}},
}

func matchISPHint(isp *ISPInfo) *ISPHint {
	if isp == nil {
		return nil
	}
	name := strings.ToLower(isp.Name)
	asn := strings.ToLower(isp.ASN)
	for _, p := range ispDB {
		for _, kw := range p.keywords {
			if strings.Contains(name, kw) || (asn != "" && kw == asn) {
				return &ISPHint{ONTModels: p.ontModels, CommonRouters: p.commonRouters}
			}
		}
	}

	hint := &ISPHint{}
	switch strings.ToUpper(isp.Country) {
	case "CN":
		hint.CommonRouters = []string{"TP-Link", "Xiaomi", "Huawei", "Mercury", "Tenda", "H3C"}
		hint.Tip = "中国地区常见光猫品牌为华为/中兴，可在光猫底部标签查看型号"
	case "ID":
		hint.CommonRouters = []string{"TP-Link", "Tenda", "Xiaomi", "ASUS"}
	case "TH":
		hint.CommonRouters = []string{"TP-Link", "ASUS", "Tenda"}
	case "PH":
		hint.CommonRouters = []string{"TP-Link", "Tenda", "ASUS"}
	case "VN":
		hint.CommonRouters = []string{"TP-Link", "Tenda", "Xiaomi"}
	case "JP":
		hint.CommonRouters = []string{"Buffalo", "NEC", "ASUS", "TP-Link"}
	case "KR":
		hint.CommonRouters = []string{"ipTIME", "ASUS", "TP-Link"}
	case "IN":
		hint.CommonRouters = []string{"TP-Link", "Tenda", "Netgear"}
	default:
		hint.CommonRouters = []string{"TP-Link", "ASUS", "Netgear"}
	}
	return hint
}
