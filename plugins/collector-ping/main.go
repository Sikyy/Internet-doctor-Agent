package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	pb "github.com/Sikyy/Internet-doctor-Agent/proto/pluginpb"
	"google.golang.org/grpc"
)

type pingServer struct {
	pb.UnimplementedPluginServiceServer
}

func (s *pingServer) Init(ctx context.Context, req *pb.InitRequest) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true, Message: "ping collector plugin ready"}, nil
}

func (s *pingServer) Start(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *pingServer) Stop(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *pingServer) HealthCheck(ctx context.Context, _ *pb.Empty) (*pb.HealthResponse, error) {
	return &pb.HealthResponse{Healthy: true, Status: "ok"}, nil
}

func getGateway() (string, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("route", "-n", "get", "default")
	} else {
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

func executePing(target string) (float64, float64, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("ping", "-n", "4", target)
	} else {
		cmd = exec.Command("ping", "-c", "4", target)
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		// Ping failed, return high values
		return 0, 100, nil
	}

	outputStr := string(output)

	// Parse average latency
	avgRegex := regexp.MustCompile(`avg[^\d]*=\s*([0-9.]+)`)
	avgMatches := avgRegex.FindStringSubmatch(outputStr)
	var avgLatency float64
	if len(avgMatches) > 1 {
		avgLatency, _ = strconv.ParseFloat(avgMatches[1], 64)
	}

	// Parse packet loss
	lossRegex := regexp.MustCompile(`([0-9.]+)%.*loss`)
	lossMatches := lossRegex.FindStringSubmatch(outputStr)
	var packetLoss float64
	if len(lossMatches) > 1 {
		packetLoss, _ = strconv.ParseFloat(lossMatches[1], 64)
	}

	return avgLatency, packetLoss, nil
}

func executeTraceroute(target string) (int, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.Command("tracert", target)
	} else {
		cmd = exec.Command("traceroute", target)
	}

	output, err := cmd.CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("traceroute failed: %w", err)
	}

	// Count hops by counting lines with hop numbers
	outputStr := string(output)
	hopRegex := regexp.MustCompile(`^\s*(\d+)\s+`)
	hopCounts := hopRegex.FindAllStringSubmatch(outputStr, -1)

	return len(hopCounts), nil
}

func (s *pingServer) Collect(req *pb.CollectRequest, stream pb.PluginService_CollectServer) error {
	targets := []string{}

	// Get gateway
	gateway, err := getGateway()
	if err == nil {
		targets = append(targets, gateway)
	}

	// Add public DNS servers
	targets = append(targets, "8.8.8.8")
	targets = append(targets, "223.5.5.5")

	// Test ping to each target
	for _, target := range targets {
		avgLatency, packetLoss, err := executePing(target)
		if err != nil {
			continue
		}

		stream.Send(&pb.MetricData{
			Name:          "ping_latency",
			Value:         avgLatency,
			Unit:          "ms",
			Tags:          map[string]string{"target": target, "type": "avg"},
			TimestampUnix: time.Now().Unix(),
		})

		stream.Send(&pb.MetricData{
			Name:          "ping_loss",
			Value:         packetLoss,
			Unit:          "%",
			Tags:          map[string]string{"target": target},
			TimestampUnix: time.Now().Unix(),
		})
	}

	// Execute traceroute to one target
	if len(targets) > 0 {
		hopCount, err := executeTraceroute(targets[0])
		if err == nil {
			stream.Send(&pb.MetricData{
				Name:          "traceroute_hops",
				Value:         float64(hopCount),
				Unit:          "count",
				Tags:          map[string]string{"target": targets[0]},
				TimestampUnix: time.Now().Unix(),
			})
		}
	}

	return nil
}

func (s *pingServer) GetCapabilities(ctx context.Context, _ *pb.Empty) (*pb.Capabilities, error) {
	return &pb.Capabilities{
		Name:       "collector-ping",
		Type:       "collector",
		Version:    "0.1.0",
		Platforms:  []string{"linux", "darwin", "windows"},
		RiskLevel:  "low",
		Publishes:  []string{"ping.result"},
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
	pb.RegisterPluginServiceServer(srv, &pingServer{})

	go func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt)
		<-c
		srv.GracefulStop()
	}()

	log.Printf("collector-ping listening on %s", socketPath)
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
