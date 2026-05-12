package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"

	pb "github.com/Sikyy/Internet-doctor-Agent/proto/pluginpb"
	"google.golang.org/grpc"
)

type bandwidthAnalyzerServer struct {
	pb.UnimplementedPluginServiceServer
}

func (s *bandwidthAnalyzerServer) Init(ctx context.Context, req *pb.InitRequest) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true, Message: "bandwidth analyzer plugin ready"}, nil
}

func (s *bandwidthAnalyzerServer) Start(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *bandwidthAnalyzerServer) Stop(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *bandwidthAnalyzerServer) HealthCheck(ctx context.Context, _ *pb.Empty) (*pb.HealthResponse, error) {
	return &pb.HealthResponse{Healthy: true, Status: "ok"}, nil
}

func (s *bandwidthAnalyzerServer) Analyze(ctx context.Context, req *pb.AnalyzeRequest) (*pb.AnalysisResult, error) {
	// Default contracted bandwidth in Mbps
	contractedBandwidth := 100.0

	// Try to read from context config
	if req.Context != nil {
		if bandwidthStr, ok := req.Context["contracted_bandwidth"]; ok {
			if bw, err := strconv.ParseFloat(bandwidthStr, 64); err == nil {
				contractedBandwidth = bw
			}
		}
	}

	// Parse metrics from MetricData
	var measuredSpeed float64
	var metricsFound bool

	for _, metric := range req.Metrics {
		if metric.Name == "download_speed" || metric.Name == "lan_bandwidth" {
			measuredSpeed = metric.Value
			metricsFound = true
			break
		}
	}

	if !metricsFound {
		return &pb.AnalysisResult{
			AnomalyDetected: false,
			Summary:         "No bandwidth metrics found",
			Severity:        "info",
			DetailsJson:     "{}",
		}, nil
	}

	// Check if measured speed is below 70% of contracted
	threshold := contractedBandwidth * 0.7
	anomalyDetected := measuredSpeed < threshold

	result := &pb.AnalysisResult{
		AnomalyDetected: anomalyDetected,
		Severity:        "info",
	}

	if anomalyDetected {
		result.Summary = fmt.Sprintf("Bandwidth below threshold: %.2f Mbps (contracted: %.2f Mbps, threshold: %.2f Mbps)",
			measuredSpeed, contractedBandwidth, threshold)
		result.Severity = "warning"
	} else {
		result.Summary = fmt.Sprintf("Bandwidth normal: %.2f Mbps (contracted: %.2f Mbps)", measuredSpeed, contractedBandwidth)
	}

	details := map[string]interface{}{
		"measured_speed":        measuredSpeed,
		"contracted_bandwidth":  contractedBandwidth,
		"threshold":             threshold,
		"anomaly_detected":      anomalyDetected,
		"percentage_of_contract": (measuredSpeed / contractedBandwidth) * 100,
	}

	detailsJSON, _ := json.Marshal(details)
	result.DetailsJson = string(detailsJSON)

	return result, nil
}

func (s *bandwidthAnalyzerServer) GetCapabilities(ctx context.Context, _ *pb.Empty) (*pb.Capabilities, error) {
	return &pb.Capabilities{
		Name:       "analyzer-bandwidth",
		Type:       "analyzer",
		Version:    "0.1.0",
		Platforms:  []string{"linux", "darwin", "windows"},
		RiskLevel:  "low",
		Publishes:  []string{},
		Subscribes: []string{"speed.result", "link.result"},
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
	pb.RegisterPluginServiceServer(srv, &bandwidthAnalyzerServer{})

	go func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt)
		<-c
		srv.GracefulStop()
	}()

	log.Printf("analyzer-bandwidth listening on %s", socketPath)
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
