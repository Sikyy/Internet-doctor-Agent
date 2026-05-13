package router

import (
	"context"
	"sync"
	"time"
)

func FullDiscovery(ctx context.Context, gatewayIP string) *DiscoveryResult {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	result := &DiscoveryResult{}
	var mu sync.Mutex
	var wg sync.WaitGroup

	wg.Add(5)
	go func() {
		defer wg.Done()
		devs := ScanLAN(ctx, gatewayIP)
		mu.Lock()
		result.LANDevices = devs
		mu.Unlock()
	}()
	go func() {
		defer wg.Done()
		svcs := DiscoverMDNS(ctx, 4*time.Second)
		mu.Lock()
		result.MDNSDevices = svcs
		mu.Unlock()
	}()
	go func() {
		defer wg.Done()
		devs := DiscoverSSDP(ctx, 3*time.Second)
		mu.Lock()
		result.SSDPDevices = devs
		mu.Unlock()
	}()
	go func() {
		defer wg.Done()
		nets, _ := ScanWiFi(ctx)
		groups := GroupWiFiByDevice(nets)
		mu.Lock()
		result.WiFiGroups = groups
		mu.Unlock()
	}()
	go func() {
		defer wg.Done()
		tr := TraceToPublic(ctx)
		mu.Lock()
		result.Trace = tr
		mu.Unlock()
	}()

	wg.Wait()

	// Enrich LAN devices with mDNS hostnames
	mdnsMap := map[string]MDNSService{}
	for _, s := range result.MDNSDevices {
		if s.IP != "" {
			if _, exists := mdnsMap[s.IP]; !exists {
				mdnsMap[s.IP] = s
			}
		}
	}
	for i := range result.LANDevices {
		d := &result.LANDevices[i]
		if m, ok := mdnsMap[d.IP]; ok {
			if d.Hostname == "" {
				d.Hostname = m.Name
			}
		}
	}

	// UPnP WAN query (quick, runs after we have gateway)
	upnpCtx, upnpCancel := context.WithTimeout(context.Background(), 3*time.Second)
	result.WAN = QueryUPnPWAN(upnpCtx, gatewayIP)
	upnpCancel()

	return result
}
