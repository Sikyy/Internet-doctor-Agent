package main

import (
	"context"
	"encoding/json"
	"log"
	"net"
	"os"
	"os/signal"

	pb "github.com/Sikyy/Internet-doctor-Agent/proto/pluginpb"
	"google.golang.org/grpc"
)

type wsNotifierServer struct {
	pb.UnimplementedPluginServiceServer
	coreAPIURL string
}

func (s *wsNotifierServer) Init(ctx context.Context, req *pb.InitRequest) (*pb.StatusResponse, error) {
	// Store core API URL from config
	if req.Config != nil {
		if url, ok := req.Config["core_api_url"]; ok {
			s.coreAPIURL = url
		}
	}

	if s.coreAPIURL == "" {
		s.coreAPIURL = "http://localhost:8080"
	}

	return &pb.StatusResponse{Ok: true, Message: "WebSocket notifier plugin ready"}, nil
}

func (s *wsNotifierServer) Start(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *wsNotifierServer) Stop(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *wsNotifierServer) HealthCheck(ctx context.Context, _ *pb.Empty) (*pb.HealthResponse, error) {
	return &pb.HealthResponse{Healthy: true, Status: "ok"}, nil
}

// FormatNotificationCard formats an event into a notification card
func (s *wsNotifierServer) formatNotificationCard(analysis *pb.AnalysisResult) map[string]interface{} {
	card := map[string]interface{}{
		"type":       "notification",
		"title":      analysis.Summary,
		"severity":   analysis.Severity,
		"details":    analysis.DetailsJson,
		"timestamp":  0, // Will be set by caller
	}

	// Parse details if available
	if analysis.DetailsJson != "" {
		var details map[string]interface{}
		if err := json.Unmarshal([]byte(analysis.DetailsJson), &details); err == nil {
			card["details_object"] = details
		}
	}

	return card
}

// Analyze acts as a pass-through, formatting events for notification
func (s *wsNotifierServer) Analyze(ctx context.Context, req *pb.AnalyzeRequest) (*pb.AnalysisResult, error) {
	// For notifiers, this typically formats the incoming data for display
	// The actual notification sending would happen via WebSocket connection
	// which is managed outside the gRPC interface

	card := s.formatNotificationCard(&pb.AnalysisResult{
		Summary:        "Event received for notification",
		Severity:       "info",
		AnomalyDetected: false,
	})

	cardJSON, _ := json.Marshal(card)

	return &pb.AnalysisResult{
		Summary:        "Notification formatted",
		Severity:       "info",
		DetailsJson:    string(cardJSON),
		AnomalyDetected: false,
	}, nil
}

func (s *wsNotifierServer) GetCapabilities(ctx context.Context, _ *pb.Empty) (*pb.Capabilities, error) {
	return &pb.Capabilities{
		Name:       "notifier-ws",
		Type:       "notifier",
		Version:    "0.1.0",
		Platforms:  []string{"linux", "darwin", "windows"},
		RiskLevel:  "low",
		Publishes:  []string{},
		Subscribes: []string{"diagnosis.result", "action.completed", "speed.anomaly"},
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
	pb.RegisterPluginServiceServer(srv, &wsNotifierServer{})

	go func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt)
		<-c
		srv.GracefulStop()
	}()

	log.Printf("notifier-ws listening on %s", socketPath)
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
