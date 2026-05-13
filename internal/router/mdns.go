package router

import (
	"bufio"
	"context"
	"net"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

var mdnsServiceTypes = []struct {
	svc     string
	devType string
}{
	{"_airplay._tcp", "media"},
	{"_raop._tcp", "media"},
	{"_googlecast._tcp", "media"},
	{"_http._tcp", "device"},
	{"_printer._tcp", "printer"},
	{"_ipp._tcp", "printer"},
	{"_smb._tcp", "nas"},
	{"_afpovertcp._tcp", "nas"},
	{"_companion-link._tcp", "phone"},
	{"_hap._tcp", "iot"},
	{"_homekit._tcp", "iot"},
}

func DiscoverMDNS(ctx context.Context, timeout time.Duration) []MDNSService {
	if timeout == 0 {
		timeout = 4 * time.Second
	}
	if runtime.GOOS == "darwin" {
		return discoverMDNSDarwin(ctx, timeout)
	}
	return discoverMDNSLinux(ctx, timeout)
}

func discoverMDNSDarwin(ctx context.Context, timeout time.Duration) []MDNSService {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	type browseHit struct {
		name    string
		svc     string
		devType string
		iface   string
	}

	var mu sync.Mutex
	var hits []browseHit
	var wg sync.WaitGroup

	for _, st := range mdnsServiceTypes {
		wg.Add(1)
		go func(svc, devType string) {
			defer wg.Done()
			cmd := exec.CommandContext(ctx, "dns-sd", "-B", svc)
			out, err := cmd.StdoutPipe()
			if err != nil {
				return
			}
			if cmd.Start() != nil {
				return
			}
			scanner := bufio.NewScanner(out)
			for scanner.Scan() {
				line := scanner.Text()
				fields := strings.Fields(line)
				if len(fields) < 7 {
					continue
				}
				if fields[1] != "Add" {
					continue
				}
				name := strings.Join(fields[6:], " ")
				mu.Lock()
				hits = append(hits, browseHit{name: name, svc: svc, devType: devType, iface: fields[3]})
				mu.Unlock()
			}
			cmd.Wait()
		}(st.svc, st.devType)
	}
	wg.Wait()

	seen := map[string]bool{}
	var services []MDNSService
	for _, h := range hits {
		key := h.name + "|" + h.svc
		if seen[key] {
			continue
		}
		seen[key] = true

		svc := MDNSService{
			Name:    h.name,
			Type:    h.svc,
			DevType: h.devType,
		}

		rCtx, rCancel := context.WithTimeout(context.Background(), 1*time.Second)
		rCmd := exec.CommandContext(rCtx, "dns-sd", "-L", h.name, h.svc, "local.")
		rOut, _ := rCmd.Output()
		rCancel()

		for _, line := range strings.Split(string(rOut), "\n") {
			if idx := strings.Index(line, "can be reached at"); idx >= 0 {
				hostPort := strings.TrimSpace(line[idx+len("can be reached at"):])
				if colonIdx := strings.LastIndex(hostPort, ":"); colonIdx > 0 {
					svc.Hostname = strings.TrimSuffix(hostPort[:colonIdx], ".")
				}
			}
		}

		if svc.Hostname != "" {
			if addrs, err := net.LookupHost(svc.Hostname); err == nil && len(addrs) > 0 {
				svc.IP = addrs[0]
			}
		}

		services = append(services, svc)
	}
	return services
}

func discoverMDNSLinux(ctx context.Context, timeout time.Duration) []MDNSService {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	out, err := exec.CommandContext(ctx, "avahi-browse", "-apt", "--no-db-lookup").Output()
	if err != nil {
		return nil
	}

	seen := map[string]bool{}
	var services []MDNSService
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Split(line, ";")
		if len(fields) < 6 || fields[0] != "+" {
			continue
		}
		name := fields[3]
		svcType := fields[4]
		key := name + "|" + svcType
		if seen[key] {
			continue
		}
		seen[key] = true

		devType := "device"
		for _, st := range mdnsServiceTypes {
			if st.svc == svcType {
				devType = st.devType
				break
			}
		}

		svc := MDNSService{
			Name:    name,
			Type:    svcType,
			DevType: devType,
		}

		rOut, err := exec.CommandContext(ctx, "avahi-resolve", "-n", name+".local").Output()
		if err == nil {
			parts := strings.Fields(string(rOut))
			if len(parts) >= 2 {
				svc.IP = parts[1]
				svc.Hostname = name
			}
		}

		services = append(services, svc)
	}
	return services
}
