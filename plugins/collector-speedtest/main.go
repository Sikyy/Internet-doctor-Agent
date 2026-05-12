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
	// Download test — read in chunks, report progress every 500ms
	dlResp, err := http.Get("https://speed.cloudflare.com/__down?bytes=25000000")
	if err != nil {
		return fmt.Errorf("cloudflare download test failed: %w", err)
	}
	defer dlResp.Body.Close()

	buf := make([]byte, 256*1024)
	var totalBytes int64
	dlStart := time.Now()
	lastReport := dlStart

	for {
		n, readErr := dlResp.Body.Read(buf)
		totalBytes += int64(n)
		now := time.Now()

		if now.Sub(lastReport) >= 500*time.Millisecond && totalBytes > 0 {
			elapsed := now.Sub(dlStart).Seconds()
			speed := float64(totalBytes) * 8 / elapsed / 1_000_000
			stream.Send(&pb.MetricData{
				Name:  "download_speed",
				Value: speed,
				Unit:  "Mbps",
				Tags:  map[string]string{"source": "cloudflare", "phase": "progress"},
			})
			lastReport = now
		}

		if readErr != nil {
			break
		}
	}

	dlElapsed := time.Since(dlStart).Seconds()
	dlMbps := float64(totalBytes) * 8 / dlElapsed / 1_000_000
	stream.Send(&pb.MetricData{
		Name:          "download_speed",
		Value:         dlMbps,
		Unit:          "Mbps",
		Tags:          map[string]string{"source": "cloudflare", "phase": "final"},
		TimestampUnix: time.Now().Unix(),
	})

	// Upload test — write chunks via counting reader, report progress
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

	bodyBytes := body.Bytes()
	bodyLen := len(bodyBytes)
	pr := &progressReader{
		reader:    bytes.NewReader(bodyBytes),
		total:     int64(bodyLen),
		stream:    stream,
		startTime: time.Now(),
	}

	ulResp, err := http.Post("https://speed.cloudflare.com/__up", writer.FormDataContentType(), pr)
	if err != nil {
		log.Printf("upload test failed: %v", err)
		return nil
	}
	io.Copy(io.Discard, ulResp.Body)
	ulResp.Body.Close()

	ulElapsed := time.Since(pr.startTime).Seconds()
	ulMbps := float64(len(payload)) * 8 / ulElapsed / 1_000_000
	stream.Send(&pb.MetricData{
		Name:          "upload_speed",
		Value:         ulMbps,
		Unit:          "Mbps",
		Tags:          map[string]string{"source": "cloudflare", "phase": "final"},
		TimestampUnix: time.Now().Unix(),
	})

	return nil
}

type progressReader struct {
	reader    io.Reader
	total     int64
	sent      int64
	stream    pb.PluginService_CollectServer
	startTime time.Time
	lastReport time.Time
}

func (pr *progressReader) Read(p []byte) (int, error) {
	n, err := pr.reader.Read(p)
	pr.sent += int64(n)
	now := time.Now()

	if now.Sub(pr.lastReport) >= 500*time.Millisecond && pr.sent > 0 {
		elapsed := now.Sub(pr.startTime).Seconds()
		speed := float64(pr.sent) * 8 / elapsed / 1_000_000
		pr.stream.Send(&pb.MetricData{
			Name:  "upload_speed",
			Value: speed,
			Unit:  "Mbps",
			Tags:  map[string]string{"source": "cloudflare", "phase": "progress"},
		})
		pr.lastReport = now
	}

	return n, err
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
