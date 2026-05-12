package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"time"

	pb "github.com/Sikyy/Internet-doctor-Agent/proto/pluginpb"
	"google.golang.org/grpc"
)

type linkTestServer struct {
	pb.UnimplementedPluginServiceServer
}

func (s *linkTestServer) Init(ctx context.Context, req *pb.InitRequest) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true, Message: "link test plugin ready"}, nil
}

func (s *linkTestServer) Start(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *linkTestServer) Stop(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *linkTestServer) HealthCheck(ctx context.Context, _ *pb.Empty) (*pb.HealthResponse, error) {
	return &pb.HealthResponse{Healthy: true, Status: "ok"}, nil
}

func getGateway() (string, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		// macOS: route -n get default | grep gateway
		cmd = exec.Command("route", "-n", "get", "default")
	} else {
		// Linux: ip route | grep default
		cmd = exec.Command("ip", "route")
	}

	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("failed to get gateway: %w", err)
	}

	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if runtime.GOOS == "darwin" {
			if strings.Contains(line, "gateway:") {
				parts := strings.Fields(line)
				for i, part := range parts {
					if part == "gateway:" && i+1 < len(parts) {
						return parts[i+1], nil
					}
				}
			}
		} else {
			if strings.Contains(line, "default via") {
				parts := strings.Fields(line)
				if len(parts) >= 3 {
					return parts[2], nil
				}
			}
		}
	}

	return "", fmt.Errorf("gateway not found")
}

func (s *linkTestServer) Collect(req *pb.CollectRequest, stream pb.PluginService_CollectServer) error {
	gateway, err := getGateway()
	if err != nil {
		return fmt.Errorf("failed to get gateway: %w", err)
	}

	// Test LAN bandwidth by sending 1MB payload to gateway port 80
	addr := net.JoinHostPort(gateway, "80")
	start := time.Now()
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		return fmt.Errorf("failed to dial gateway: %w", err)
	}
	defer conn.Close()

	// Send 1MB payload
	payload := make([]byte, 1_000_000)
	written, err := conn.Write(payload)
	if err != nil {
		return fmt.Errorf("failed to write to gateway: %w", err)
	}

	// Read response to measure throughput
	buffer := make([]byte, 65536)
	totalRead := 0
	for {
		n, err := conn.Read(buffer)
		totalRead += n
		if err != nil && err != io.EOF {
			break
		}
		if err == io.EOF {
			break
		}
	}

	elapsed := time.Since(start).Seconds()
	if elapsed == 0 {
		elapsed = 0.001
	}

	// Calculate bandwidth based on written bytes
	mbps := float64(written) * 8 / elapsed / 1_000_000

	stream.Send(&pb.MetricData{
		Name:           "lan_bandwidth",
		Value:          mbps,
		Unit:           "Mbps",
		Tags:           map[string]string{"gateway": gateway, "target": addr},
		TimestampUnix:  time.Now().Unix(),
	})

	return nil
}

func (s *linkTestServer) GetCapabilities(ctx context.Context, _ *pb.Empty) (*pb.Capabilities, error) {
	return &pb.Capabilities{
		Name:       "collector-linktest",
		Type:       "collector",
		Version:    "0.1.0",
		Platforms:  []string{"linux", "darwin", "windows"},
		RiskLevel:  "low",
		Publishes:  []string{"link.result"},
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
	pb.RegisterPluginServiceServer(srv, &linkTestServer{})

	go func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt)
		<-c
		srv.GracefulStop()
	}()

	log.Printf("collector-linktest listening on %s", socketPath)
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
