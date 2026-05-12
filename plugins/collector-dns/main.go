package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"time"

	pb "github.com/Sikyy/Internet-doctor-Agent/proto/pluginpb"
	"google.golang.org/grpc"
)

type dnsServer struct {
	pb.UnimplementedPluginServiceServer
}

func (s *dnsServer) Init(ctx context.Context, req *pb.InitRequest) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true, Message: "DNS collector plugin ready"}, nil
}

func (s *dnsServer) Start(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *dnsServer) Stop(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *dnsServer) HealthCheck(ctx context.Context, _ *pb.Empty) (*pb.HealthResponse, error) {
	return &pb.HealthResponse{Healthy: true, Status: "ok"}, nil
}

func testDNSServer(resolver string, domain string, timeout time.Duration) (float64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	dialer := &net.Dialer{}
	netDialer := func(ctx context.Context, network, addr string) (net.Conn, error) {
		return dialer.DialContext(ctx, "udp", resolver+":53")
	}

	r := &net.Resolver{
		Dial: netDialer,
	}

	start := time.Now()
	_, err := r.LookupHost(ctx, domain)
	elapsed := time.Since(start).Seconds() * 1000 // Convert to ms

	if err != nil {
		return 0, err
	}

	return elapsed, nil
}

func (s *dnsServer) Collect(req *pb.CollectRequest, stream pb.PluginService_CollectServer) error {
	resolvers := []string{
		"8.8.8.8",      // Google
		"223.5.5.5",    // Alibaba
		"1.1.1.1",      // Cloudflare
	}

	domains := []string{
		"www.baidu.com",
		"www.google.com",
	}

	timeout := 5 * time.Second

	for _, resolver := range resolvers {
		for _, domain := range domains {
			latency, err := testDNSServer(resolver, domain, timeout)
			if err != nil {
				// Log error but continue
				log.Printf("DNS lookup failed for %s at %s: %v", domain, resolver, err)
				continue
			}

			stream.Send(&pb.MetricData{
				Name:          "dns_latency",
				Value:         latency,
				Unit:          "ms",
				Tags:          map[string]string{"resolver": resolver, "domain": domain},
				TimestampUnix: time.Now().Unix(),
			})
		}
	}

	// Check for DNS pollution by attempting to resolve a known-good domain
	// If NXDOMAIN is returned when it shouldn't be, it indicates pollution
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	r := &net.Resolver{}
	_, err := r.LookupHost(ctx, "example.com")
	if err != nil {
		// Potential DNS pollution
		stream.Send(&pb.MetricData{
			Name:          "dns_anomaly",
			Value:         1.0,
			Unit:          "flag",
			Tags:          map[string]string{"type": "pollution_detected", "error": err.Error()},
			TimestampUnix: time.Now().Unix(),
		})
	}

	return nil
}

func (s *dnsServer) GetCapabilities(ctx context.Context, _ *pb.Empty) (*pb.Capabilities, error) {
	return &pb.Capabilities{
		Name:       "collector-dns",
		Type:       "collector",
		Version:    "0.1.0",
		Platforms:  []string{"linux", "darwin", "windows"},
		RiskLevel:  "low",
		Publishes:  []string{"dns.result", "dns.anomaly"},
		Subscribes: []string{"schedule.trigger"},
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
	pb.RegisterPluginServiceServer(srv, &dnsServer{})

	go func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt)
		<-c
		srv.GracefulStop()
	}()

	log.Printf("collector-dns listening on %s", socketPath)
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
