package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"

	pb "github.com/Sikyy/Internet-doctor-Agent/proto/pluginpb"
	"google.golang.org/grpc"
)

type dnsAnalyzerServer struct {
	pb.UnimplementedPluginServiceServer
}

func (s *dnsAnalyzerServer) Init(ctx context.Context, req *pb.InitRequest) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true, Message: "DNS analyzer plugin ready"}, nil
}

func (s *dnsAnalyzerServer) Start(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *dnsAnalyzerServer) Stop(ctx context.Context, _ *pb.Empty) (*pb.StatusResponse, error) {
	return &pb.StatusResponse{Ok: true}, nil
}

func (s *dnsAnalyzerServer) HealthCheck(ctx context.Context, _ *pb.Empty) (*pb.HealthResponse, error) {
	return &pb.HealthResponse{Healthy: true, Status: "ok"}, nil
}

func (s *dnsAnalyzerServer) Analyze(ctx context.Context, req *pb.AnalyzeRequest) (*pb.AnalysisResult, error) {
	const highLatencyThreshold = 200.0 // ms

	var findings []string
	var highLatencyResolvers []string
	resolverLatencies := make(map[string]float64)

	// Parse DNS metrics
	for _, metric := range req.Metrics {
		if metric.Name == "dns_latency" {
			resolver := metric.Tags["resolver"]
			value := metric.Value

			// Track latencies per resolver
			if prevValue, exists := resolverLatencies[resolver]; !exists {
				resolverLatencies[resolver] = value
			} else {
				// Average if multiple measurements
				resolverLatencies[resolver] = (prevValue + value) / 2
			}

			// Flag high latency
			if value > highLatencyThreshold {
				highLatencyResolvers = append(highLatencyResolvers, fmt.Sprintf("%s (%.0f ms)", resolver, value))
			}
		}
	}

	anomalyDetected := false
	if len(highLatencyResolvers) > 0 {
		anomalyDetected = true
		findings = append(findings, fmt.Sprintf("High DNS latency detected on: %v", highLatencyResolvers))
	}

	// Check for DNS hijacking (variance across resolvers)
	if len(resolverLatencies) > 1 {
		var maxLatency, minLatency float64
		var maxResolver, minResolver string

		for resolver, latency := range resolverLatencies {
			if maxLatency == 0 || latency > maxLatency {
				maxLatency = latency
				maxResolver = resolver
			}
			if minLatency == 0 || latency < minLatency {
				minLatency = latency
				minResolver = resolver
			}
		}

		// If variance is significant (>100ms difference), it might indicate hijacking
		variance := maxLatency - minLatency
		if variance > 100 {
			anomalyDetected = true
			findings = append(findings, fmt.Sprintf(
				"DNS hijacking suspected: large variance (%.0f ms) between resolvers (%s: %.0f ms vs %s: %.0f ms)",
				variance, minResolver, minLatency, maxResolver, maxLatency,
			))
		}
	}

	// Check for pollution (anomaly metrics)
	for _, metric := range req.Metrics {
		if metric.Name == "dns_anomaly" {
			anomalyDetected = true
			findings = append(findings, fmt.Sprintf("DNS pollution detected: %v", metric.Tags["error"]))
		}
	}

	result := &pb.AnalysisResult{
		AnomalyDetected: anomalyDetected,
		Severity:        "info",
	}

	if anomalyDetected {
		result.Severity = "warning"
		result.Summary = fmt.Sprintf("DNS issues detected: %d findings", len(findings))
	} else {
		result.Summary = "DNS resolution healthy"
	}

	details := map[string]interface{}{
		"findings":           findings,
		"resolver_latencies": resolverLatencies,
		"anomaly_detected":   anomalyDetected,
	}

	detailsJSON, _ := json.Marshal(details)
	result.DetailsJson = string(detailsJSON)

	return result, nil
}

func (s *dnsAnalyzerServer) GetCapabilities(ctx context.Context, _ *pb.Empty) (*pb.Capabilities, error) {
	return &pb.Capabilities{
		Name:       "analyzer-dns",
		Type:       "analyzer",
		Version:    "0.1.0",
		Platforms:  []string{"linux", "darwin", "windows"},
		RiskLevel:  "low",
		Publishes:  []string{},
		Subscribes: []string{"dns.result"},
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
	pb.RegisterPluginServiceServer(srv, &dnsAnalyzerServer{})

	go func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt)
		<-c
		srv.GracefulStop()
	}()

	log.Printf("analyzer-dns listening on %s", socketPath)
	if err := srv.Serve(lis); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
