package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"os/signal"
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

func (s *speedTestServer) Collect(req *pb.CollectRequest, stream pb.PluginService_CollectServer) error {
	// Download test
	dlStart := time.Now()
	dlResp, err := http.Get("https://speed.cloudflare.com/__down?bytes=25000000")
	if err != nil {
		return fmt.Errorf("cloudflare download test failed: %w", err)
	}
	defer dlResp.Body.Close()
	n, _ := io.Copy(io.Discard, dlResp.Body)
	dlElapsed := time.Since(dlStart).Seconds()
	dlMbps := float64(n) * 8 / dlElapsed / 1_000_000

	stream.Send(&pb.MetricData{
		Name:          "download_speed",
		Value:         dlMbps,
		Unit:          "Mbps",
		Tags:          map[string]string{"source": "cloudflare"},
		TimestampUnix: time.Now().Unix(),
	})

	// Upload test — Cloudflare expects multipart form data
	payload := make([]byte, 10_000_000)
	rand.Read(payload)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "upload.bin")
	if err != nil {
		log.Printf("upload: create form file: %v", err)
		return nil
	}
	part.Write(payload)
	writer.Close()

	ulStart := time.Now()
	ulResp, err := http.Post("https://speed.cloudflare.com/__up", writer.FormDataContentType(), &body)
	if err != nil {
		log.Printf("upload test failed: %v", err)
		return nil
	}
	io.Copy(io.Discard, ulResp.Body)
	ulResp.Body.Close()
	ulElapsed := time.Since(ulStart).Seconds()
	ulMbps := float64(len(payload)) * 8 / ulElapsed / 1_000_000

	stream.Send(&pb.MetricData{
		Name:          "upload_speed",
		Value:         ulMbps,
		Unit:          "Mbps",
		Tags:          map[string]string{"source": "cloudflare"},
		TimestampUnix: time.Now().Unix(),
	})

	return nil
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
