package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"time"

	pb "github.com/Sikyy/Internet-doctor-Agent/proto/pluginpb"
	"google.golang.org/grpc"
)

type speedTestServer struct {
	pb.UnimplementedPluginServiceServer
}

func (s *speedTestServer) Init(ctx context.Context, req *pb.InitRequest) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true, Message: "speed test plugin ready"}, nil
}

func (s *speedTestServer) Start(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *speedTestServer) Stop(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *speedTestServer) HealthCheck(ctx context.Context, _ *pb.Empty) (*pb.HealthResponse, error) {
	return &pb.HealthResponse{Healthy: true, Status: "ok"}, nil
}

// Progressive test sizes inspired by Cloudflare's approach:
// multiple requests of increasing size, each producing a data point.
var dlSizes = []int{100_000, 1_000_000, 5_000_000, 10_000_000, 25_000_000}
var ulSizes = []int{100_000, 1_000_000, 5_000_000, 10_000_000}

func measureDownload(size int) (float64, time.Duration, error) {
	start := time.Now()
	resp, err := http.Get(fmt.Sprintf("https://speed.cloudflare.com/__down?bytes=%d", size))
	if err != nil {
		return 0, 0, err
	}
	n, _ := io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	elapsed := time.Since(start)
	bps := float64(n) * 8 / elapsed.Seconds() / 1_000_000
	return bps, elapsed, nil
}

func measureUpload(size int) (float64, time.Duration, error) {
	payload := make([]byte, size)
	rand.Read(payload)
	start := time.Now()
	resp, err := http.Post("https://speed.cloudflare.com/__up", "application/octet-stream", bytes.NewReader(payload))
	if err != nil {
		return 0, 0, err
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	elapsed := time.Since(start)
	bps := float64(size) * 8 / elapsed.Seconds() / 1_000_000
	return bps, elapsed, nil
}

func (s *speedTestServer) Collect(req *pb.CollectRequest, stream pb.PluginService_CollectServer) error {
	// Download — progressive sizes, stop escalating once a request takes >3s
	var dlSpeeds []float64
	for _, size := range dlSizes {
		speed, dur, err := measureDownload(size)
		if err != nil {
			continue
		}
		if dur >= 10*time.Millisecond {
			dlSpeeds = append(dlSpeeds, speed)
		}
		stream.Send(&pb.MetricData{
			Name:  "download_speed",
			Value: speed,
			Unit:  "Mbps",
			Tags:  map[string]string{"source": "cloudflare", "phase": "progress"},
		})
		if dur > 3*time.Second {
			break
		}
	}

	if len(dlSpeeds) > 0 {
		stream.Send(&pb.MetricData{
			Name:          "download_speed",
			Value:         percentile(dlSpeeds, 0.9),
			Unit:          "Mbps",
			Tags:          map[string]string{"source": "cloudflare", "phase": "final"},
			TimestampUnix: time.Now().Unix(),
		})
	}

	// Upload — progressive sizes, stop escalating once a request takes >3s
	var ulSpeeds []float64
	for _, size := range ulSizes {
		speed, dur, err := measureUpload(size)
		if err != nil {
			continue
		}
		if dur >= 10*time.Millisecond {
			ulSpeeds = append(ulSpeeds, speed)
		}
		stream.Send(&pb.MetricData{
			Name:  "upload_speed",
			Value: speed,
			Unit:  "Mbps",
			Tags:  map[string]string{"source": "cloudflare", "phase": "progress"},
		})
		if dur > 3*time.Second {
			break
		}
	}

	if len(ulSpeeds) > 0 {
		stream.Send(&pb.MetricData{
			Name:          "upload_speed",
			Value:         percentile(ulSpeeds, 0.9),
			Unit:          "Mbps",
			Tags:          map[string]string{"source": "cloudflare", "phase": "final"},
			TimestampUnix: time.Now().Unix(),
		})
	}

	return nil
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	s := make([]float64, len(sorted))
	copy(s, sorted)
	sort.Float64s(s)
	idx := p * float64(len(s)-1)
	lower := int(idx)
	frac := idx - float64(lower)
	if lower+1 >= len(s) {
		return s[lower]
	}
	return s[lower]*(1-frac) + s[lower+1]*frac
}

func (s *speedTestServer) GetCapabilities(ctx context.Context, _ *pb.Empty) (*pb.Capabilities, error) {
	return &pb.Capabilities{
		Name:       "collector-speedtest",
		Type:       "collector",
		Version:    "1.0.0",
		Platforms:  []string{"linux", "darwin", "windows"},
		RiskLevel:  "low",
		Publishes:  []string{"speed.result", "speed.anomaly"},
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
	pb.RegisterPluginServiceServer(srv, &speedTestServer{})

	go func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt)
		<-c
		srv.GracefulStop()
	}()

	log.Printf("collector-speedtest listening on %s", socketPath)
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
