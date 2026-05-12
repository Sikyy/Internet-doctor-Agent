package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"time"

	"github.com/Sikyy/Internet-doctor-Agent/internal/router"
	pb "github.com/Sikyy/Internet-doctor-Agent/proto/pluginpb"
	"google.golang.org/grpc"

	_ "github.com/Sikyy/Internet-doctor-Agent/internal/router"
)

type routerCollector struct {
	pb.UnimplementedPluginServiceServer
	adapter router.Adapter
	ip      string
	user    string
	pass    string
}

func (s *routerCollector) Init(ctx context.Context, req *pb.InitRequest) (*pb.StatusResponse, error) {
	s.ip = req.Config["router_ip"]
	s.user = req.Config["router_user"]
	s.pass = req.Config["router_pass"]
	return &pb.StatusResponse{Ok: true, Message: "router collector ready"}, nil
}

func (s *routerCollector) Start(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *routerCollector) Stop(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	if s.adapter != nil {
		s.adapter.Close()
	}
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *routerCollector) HealthCheck(ctx context.Context, _ *pb.Empty) (*pb.HealthResponse, error) {
	return &pb.HealthResponse{Healthy: true, Status: "ok"}, nil
}

func (s *routerCollector) ensureAdapter(ctx context.Context) error {
	if s.adapter != nil {
		return nil
	}
	if s.ip == "" {
		return nil
	}
	_, adapterPtr, err := router.AutoDetect(ctx, s.ip)
	if err != nil || adapterPtr == nil {
		return err
	}
	s.adapter = *adapterPtr
	if s.user != "" || s.pass != "" {
		return s.adapter.Login(ctx, router.Credentials{
			IP: s.ip, Username: s.user, Password: s.pass,
		})
	}
	return nil
}

func (s *routerCollector) Collect(req *pb.CollectRequest, stream grpc.ServerStreamingServer[pb.MetricData]) error {
	ctx := stream.Context()
	if err := s.ensureAdapter(ctx); err != nil || s.adapter == nil {
		return nil
	}
	now := time.Now().Unix()

	if status, err := s.adapter.GetStatus(ctx); err == nil {
		stream.Send(&pb.MetricData{
			Name: "router_uptime", Value: status.Uptime.Seconds(), Unit: "seconds",
			Tags: map[string]string{"brand": s.adapter.Name()}, TimestampUnix: now,
		})
		if status.CPUUsage > 0 {
			stream.Send(&pb.MetricData{
				Name: "router_cpu", Value: status.CPUUsage, Unit: "%",
				TimestampUnix: now,
			})
		}
		if status.MemUsage > 0 {
			stream.Send(&pb.MetricData{
				Name: "router_memory", Value: status.MemUsage, Unit: "%",
				TimestampUnix: now,
			})
		}
	}

	if clients, err := s.adapter.GetClients(ctx); err == nil {
		online := 0
		for _, c := range clients {
			if c.Online {
				online++
			}
		}
		stream.Send(&pb.MetricData{
			Name: "router_clients", Value: float64(online), Unit: "count",
			TimestampUnix: now,
		})
	}

	if bands, err := s.adapter.GetWiFi(ctx); err == nil {
		for _, b := range bands {
			stream.Send(&pb.MetricData{
				Name: "wifi_channel", Value: float64(b.Channel), Unit: "channel",
				Tags: map[string]string{"band": b.Band, "ssid": b.SSID}, TimestampUnix: now,
			})
		}
	}

	return nil
}

func (s *routerCollector) GetCapabilities(ctx context.Context, _ *pb.Empty) (*pb.Capabilities, error) {
	return &pb.Capabilities{
		Name:       "collector-router",
		Type:       "collector",
		Version:    "0.1.0",
		Platforms:  []string{"linux", "darwin", "windows"},
		RiskLevel:  "low",
		Publishes:  []string{"router.status", "router.clients"},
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
	pb.RegisterPluginServiceServer(srv, &routerCollector{})

	go func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt)
		<-c
		srv.GracefulStop()
	}()

	log.Printf("collector-router listening on %s", socketPath)
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
