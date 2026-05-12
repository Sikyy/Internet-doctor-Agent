package router

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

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

func detectByHTTP(ctx context.Context, ip string) (*RouterInfo, *Adapter, error) {
	client := &http.Client{
		Timeout: 5 * time.Second,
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

		html := strings.ToLower(string(body))
		server := strings.ToLower(resp.Header.Get("Server"))

		info := &RouterInfo{IP: ip}

		switch {
		case strings.Contains(html, "luci") || strings.Contains(server, "uhttpd"):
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
		default:
			info.Brand = "unknown"
			info.Model = "Router"
		}

		return info, nil, nil
	}

	return nil, nil, fmt.Errorf("no web interface found at %s", ip)
}
