package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"sync"

	pb "github.com/Sikyy/Internet-doctor-Agent/proto/pluginpb"
	"google.golang.org/grpc"
)

// DNSBackup stores the previous DNS configuration for rollback
type DNSBackup struct {
	Interface  string
	DNSServers []string
}

type dnsExecutorServer struct {
	pb.UnimplementedPluginServiceServer
	mu        sync.Mutex
	dnsBackup *DNSBackup
}

func (s *dnsExecutorServer) Init(ctx context.Context, req *pb.InitRequest) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true, Message: "DNS executor plugin ready"}, nil
}

func (s *dnsExecutorServer) Start(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *dnsExecutorServer) Stop(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *dnsExecutorServer) HealthCheck(ctx context.Context, _ *pb.Empty) (*pb.HealthResponse, error) {
	return &pb.HealthResponse{Healthy: true, Status: "ok"}, nil
}

func (s *dnsExecutorServer) Collect(req *pb.CollectRequest, stream pb.PluginService_CollectServer) error {
	return fmt.Errorf("DNS executor does not support Collect")
}

func (s *dnsExecutorServer) Analyze(ctx context.Context, req *pb.AnalyzeRequest) (*pb.AnalysisResult, error) {
	return nil, fmt.Errorf("DNS executor does not support Analyze")
}

func (s *dnsExecutorServer) Execute(ctx context.Context, req *pb.ExecuteRequest) (*pb.ExecuteResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	action := req.Action

	switch action {
	case "switch_dns":
		return s.handleSwitchDNS(req.Params)
	case "rollback_dns":
		return s.handleRollbackDNS()
	default:
		return &pb.ExecuteResponse{
			Success: false,
			Message: fmt.Sprintf("unknown action: %s", action),
		}, nil
	}
}

func (s *dnsExecutorServer) handleSwitchDNS(params map[string]string) (*pb.ExecuteResponse, error) {
	dnsServer, ok := params["dns_server"]
	if !ok || dnsServer == "" {
		return &pb.ExecuteResponse{
			Success: false,
			Message: "dns_server parameter is required",
		}, nil
	}

	iface := params["interface"]
	if iface == "" {
		var err error
		iface, err = detectDefaultInterface()
		if err != nil {
			return &pb.ExecuteResponse{
				Success: false,
				Message: fmt.Sprintf("failed to detect default interface: %v", err),
			}, nil
		}
	}

	// Get current DNS for backup
	currentDNS, err := getCurrentDNS(iface)
	if err != nil {
		return &pb.ExecuteResponse{
			Success: false,
			Message: fmt.Sprintf("failed to get current DNS: %v", err),
		}, nil
	}

	// Set new DNS
	if err := setDNS(iface, dnsServer); err != nil {
		return &pb.ExecuteResponse{
			Success: false,
			Message: fmt.Sprintf("failed to set DNS: %v", err),
		}, nil
	}

	// Store backup for rollback
	s.dnsBackup = &DNSBackup{
		Interface:  iface,
		DNSServers: currentDNS,
	}

	backupJSON, _ := json.Marshal(s.dnsBackup)

	return &pb.ExecuteResponse{
		Success:      true,
		Message:      fmt.Sprintf("DNS switched to %s on interface %s", dnsServer, iface),
		RollbackInfo: string(backupJSON),
	}, nil
}

func (s *dnsExecutorServer) handleRollbackDNS() (*pb.ExecuteResponse, error) {
	if s.dnsBackup == nil {
		return &pb.ExecuteResponse{
			Success: false,
			Message: "no previous DNS configuration to rollback to",
		}, nil
	}

	// Restore all DNS servers
	for _, dns := range s.dnsBackup.DNSServers {
		if err := setDNS(s.dnsBackup.Interface, dns); err != nil {
			return &pb.ExecuteResponse{
				Success: false,
				Message: fmt.Sprintf("failed to rollback DNS: %v", err),
			}, nil
		}
	}

	msg := fmt.Sprintf("DNS restored to previous configuration on interface %s", s.dnsBackup.Interface)
	s.dnsBackup = nil

	return &pb.ExecuteResponse{
		Success: true,
		Message: msg,
	}, nil
}

func (s *dnsExecutorServer) GetCapabilities(ctx context.Context, _ *pb.Empty) (*pb.Capabilities, error) {
	return &pb.Capabilities{
		Name:      "executor-dns",
		Type:      "executor",
		Version:   "0.1.0",
		Platforms: []string{"linux", "darwin", "windows"},
		RiskLevel: "low",
		Publishes: []string{"action.completed"},
		Tools: []*pb.ToolDef{
			{
				Name:        "switch_dns",
				Description: "Switch system DNS server to a specified address",
				ParamsJsonSchema: `{"type":"object","properties":{"dns_server":{"type":"string","description":"DNS server IP"},"interface":{"type":"string","description":"Network interface (optional)"}},"required":["dns_server"]}`,
			},
			{
				Name:        "rollback_dns",
				Description: "Restore DNS to the previous configuration",
				ParamsJsonSchema: `{"type":"object","properties":{}}`,
			},
		},
	}, nil
}

func main() {
	socketPath := os.Getenv("PLUGIN_SOCKET")
	if socketPath == "" {
		log.Fatal("PLUGIN_SOCKET env var is required")
	}

	os.Remove(socketPath)
	lis, err := net.Listen("unix", socketPath)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}

	srv := grpc.NewServer()
	pb.RegisterPluginServiceServer(srv, &dnsExecutorServer{})

	go func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt)
		<-c
		srv.GracefulStop()
	}()

	log.Printf("executor-dns listening on %s", socketPath)
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
