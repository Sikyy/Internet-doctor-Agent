package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/Sikyy/Internet-doctor-Agent/internal/ai/llm"
	"github.com/Sikyy/Internet-doctor-Agent/internal/config"
	"github.com/Sikyy/Internet-doctor-Agent/internal/eventbus"
	"github.com/Sikyy/Internet-doctor-Agent/internal/router"
	"github.com/Sikyy/Internet-doctor-Agent/internal/storage"
	pb "github.com/Sikyy/Internet-doctor-Agent/proto/pluginpb"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	plugins := make([]map[string]any, 0)
	if s.pluginMgr != nil {
		for name, inst := range s.pluginMgr.Registry().All() {
			plugins = append(plugins, map[string]any{
				"name":    name,
				"type":    inst.Manifest.Type,
				"healthy": inst.Healthy,
			})
		}
	}
	json.NewEncoder(w).Encode(map[string]any{
		"status":  "running",
		"plugins": plugins,
	})
}

func (s *Server) handleGetEvents(w http.ResponseWriter, r *http.Request) {
	limit := 20
	if l := r.URL.Query().Get("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil {
			limit = n
		}
	}
	events, err := s.db.GetRecentEvents(limit)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	if events == nil {
		events = []storage.Event{}
	}
	json.NewEncoder(w).Encode(events)
}

func (s *Server) handleGetMetrics(w http.ResponseWriter, r *http.Request) {
	pluginName := r.PathValue("plugin")
	metric, err := s.db.GetLatestMetric(pluginName, "")
	if err != nil {
		http.Error(w, err.Error(), 404)
		return
	}
	json.NewEncoder(w).Encode(metric)
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	output, err := s.orchestrator.Chat(r.Context(), req.Message)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	json.NewEncoder(w).Encode(output)
}

func (s *Server) handleDiagnose(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Trigger string `json:"trigger"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	output, err := s.orchestrator.Diagnose(r.Context(), req.Trigger)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	json.NewEncoder(w).Encode(output)
}

func (s *Server) handleDiagnosisFeedback(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "invalid id", 400)
		return
	}
	var req struct {
		Resolved bool `json:"resolved"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	if err := s.db.UpdateDiagnosisResolved(id, req.Resolved); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleListPlugins(w http.ResponseWriter, r *http.Request) {
	plugins := make([]map[string]any, 0)
	if s.pluginMgr != nil {
		for name, inst := range s.pluginMgr.Registry().All() {
			plugins = append(plugins, map[string]any{
				"name":        name,
				"type":        inst.Manifest.Type,
				"version":     inst.Manifest.Version,
				"description": inst.Manifest.Description,
				"healthy":     inst.Healthy,
				"risk_level":  inst.Manifest.RiskLevel,
			})
		}
	}
	json.NewEncoder(w).Encode(plugins)
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	if s.cfg == nil {
		json.NewEncoder(w).Encode(map[string]any{"provider": "ollama", "api_key_set": false, "model": "", "ollama_url": "http://localhost:11434"})
		return
	}
	provider := s.cfg.AI.Provider
	_, claudeErr := config.GetAPIKey("claude")
	_, openaiErr := config.GetAPIKey("openai")
	apiKeySet := false
	switch provider {
	case "claude":
		apiKeySet = claudeErr == nil
	case "openai":
		apiKeySet = openaiErr == nil
	case "custom":
		_, customErr := config.GetAPIKey("custom")
		apiKeySet = customErr == nil
	}
	json.NewEncoder(w).Encode(map[string]any{
		"provider":        provider,
		"api_key_set":     apiKeySet,
		"model":           s.cfg.AI.Model,
		"ollama_url":      s.cfg.AI.OllamaURL,
		"custom_base_url": s.cfg.AI.CustomBaseURL,
		"custom_format":   s.cfg.AI.CustomFormat,
	})
}

func (s *Server) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	if s.cfg == nil {
		http.Error(w, "config not available", 500)
		return
	}
	var req struct {
		Provider      string `json:"provider"`
		APIKey        string `json:"api_key,omitempty"`
		Model         string `json:"model"`
		OllamaURL     string `json:"ollama_url"`
		CustomBaseURL string `json:"custom_base_url"`
		CustomFormat  string `json:"custom_format"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	s.cfg.Update(func(c *config.Config) {
		c.AI.Provider = req.Provider
		c.AI.Model = req.Model
		c.AI.OllamaURL = req.OllamaURL
		c.AI.CustomBaseURL = req.CustomBaseURL
		c.AI.CustomFormat = req.CustomFormat
	})
	if req.APIKey != "" {
		if err := config.SetAPIKey(req.Provider, req.APIKey); err != nil {
			http.Error(w, "failed to save API key: "+err.Error(), 500)
			return
		}
	}
	if err := s.cfg.Save(s.cfgPath); err != nil {
		http.Error(w, "failed to save config: "+err.Error(), 500)
		return
	}

	var newProvider llm.Provider
	switch s.cfg.AI.Provider {
	case "claude":
		apiKey, _ := config.GetAPIKey("claude")
		newProvider = llm.NewClaude(apiKey, s.cfg.AI.Model)
	case "openai":
		apiKey, _ := config.GetAPIKey("openai")
		newProvider = llm.NewOpenAI(apiKey, s.cfg.AI.Model)
	case "custom":
		apiKey, _ := config.GetAPIKey("custom")
		if s.cfg.AI.CustomFormat == "claude" {
			newProvider = llm.NewClaudeWithBase(apiKey, s.cfg.AI.Model, s.cfg.AI.CustomBaseURL)
		} else {
			newProvider = llm.NewOpenAIWithBase(apiKey, s.cfg.AI.Model, s.cfg.AI.CustomBaseURL)
		}
	default:
		newProvider = llm.NewOllama(s.cfg.AI.OllamaURL, s.cfg.AI.Model)
	}
	s.orchestrator.SetProvider(newProvider)

	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleVerifyAPIKey(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Provider string `json:"provider"`
		APIKey   string `json:"api_key"`
		BaseURL  string `json:"base_url"`
		Format   string `json:"format"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", 400)
		return
	}

	client := &http.Client{Timeout: 15 * time.Second}
	var apiReq *http.Request

	switch req.Provider {
	case "claude":
		apiReq, _ = http.NewRequest("POST", "https://api.anthropic.com/v1/messages", strings.NewReader(
			`{"model":"claude-haiku-4-5-20251001","max_tokens":1,"messages":[{"role":"user","content":"hi"}]}`,
		))
		apiReq.Header.Set("x-api-key", req.APIKey)
		apiReq.Header.Set("anthropic-version", "2023-06-01")
		apiReq.Header.Set("content-type", "application/json")
	case "openai":
		apiReq, _ = http.NewRequest("GET", "https://api.openai.com/v1/models", nil)
		apiReq.Header.Set("Authorization", "Bearer "+req.APIKey)
	case "ollama":
		ollamaURL := "http://localhost:11434"
		if s.cfg != nil && s.cfg.AI.OllamaURL != "" {
			ollamaURL = s.cfg.AI.OllamaURL
		}
		apiReq, _ = http.NewRequest("GET", ollamaURL+"/api/tags", nil)
	case "custom":
		if req.APIKey == "" {
			if saved, err := config.GetAPIKey("custom"); err == nil {
				req.APIKey = saved
			}
		}
		if req.BaseURL == "" {
			json.NewEncoder(w).Encode(map[string]any{"valid": false, "error": "Base URL is required"})
			return
		}
		baseURL := strings.TrimRight(req.BaseURL, "/")
		if req.Format == "claude" {
			apiReq, _ = http.NewRequest("POST", baseURL+"/v1/messages", strings.NewReader(
				`{"model":"claude-haiku-4-5-20251001","max_tokens":1,"messages":[{"role":"user","content":"hi"}]}`,
			))
			apiReq.Header.Set("x-api-key", req.APIKey)
			apiReq.Header.Set("anthropic-version", "2023-06-01")
			apiReq.Header.Set("content-type", "application/json")
		} else {
			for _, path := range []string{"/models", "/v1/models"} {
				testReq, _ := http.NewRequest("GET", baseURL+path, nil)
				testReq.Header.Set("Authorization", "Bearer "+req.APIKey)
				resp, err := client.Do(testReq)
				if err != nil {
					continue
				}
				defer resp.Body.Close()
				if resp.StatusCode == 401 || resp.StatusCode == 403 {
					json.NewEncoder(w).Encode(map[string]any{"valid": false, "error": "Invalid API key"})
					return
				}
				if resp.StatusCode < 400 {
					json.NewEncoder(w).Encode(map[string]any{"valid": true})
					return
				}
			}
			json.NewEncoder(w).Encode(map[string]any{"valid": false, "error": "Could not reach API at " + baseURL})
			return
		}
	default:
		http.Error(w, "unknown provider", 400)
		return
	}

	resp, err := client.Do(apiReq)
	if err != nil {
		json.NewEncoder(w).Encode(map[string]any{"valid": false, "error": "Connection failed: " + err.Error()})
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		json.NewEncoder(w).Encode(map[string]any{"valid": false, "error": "Invalid API key"})
		return
	}
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		json.NewEncoder(w).Encode(map[string]any{"valid": false, "error": fmt.Sprintf("API error (%d): %s", resp.StatusCode, string(body))})
		return
	}
	json.NewEncoder(w).Encode(map[string]any{"valid": true})
}

type modelInfo struct {
	ID          string `json:"id"`
	Recommended bool   `json:"recommended"`
	Description string `json:"description"`
}

func (s *Server) handleListModels(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Provider string `json:"provider"`
		BaseURL  string `json:"base_url"`
		APIKey   string `json:"api_key"`
		Format   string `json:"format"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	provider := body.Provider

	switch provider {
	case "claude":
		json.NewEncoder(w).Encode([]modelInfo{
			{ID: "claude-sonnet-4-20250514", Recommended: true, Description: "Best balance of speed and quality"},
			{ID: "claude-haiku-4-5-20251001", Recommended: false, Description: "Fastest, lowest cost"},
			{ID: "claude-opus-4-20250514", Recommended: false, Description: "Most capable, highest cost"},
		})
	case "openai":
		json.NewEncoder(w).Encode([]modelInfo{
			{ID: "gpt-4o", Recommended: true, Description: "Best overall model"},
			{ID: "gpt-4o-mini", Recommended: false, Description: "Fast and affordable"},
			{ID: "gpt-4.1", Recommended: false, Description: "Latest flagship"},
			{ID: "gpt-4.1-mini", Recommended: false, Description: "Latest fast model"},
		})
	case "ollama":
		ollamaURL := "http://localhost:11434"
		if s.cfg != nil && s.cfg.AI.OllamaURL != "" {
			ollamaURL = s.cfg.AI.OllamaURL
		}
		client := &http.Client{Timeout: 5 * time.Second}
		resp, err := client.Get(ollamaURL + "/api/tags")
		if err != nil {
			json.NewEncoder(w).Encode([]modelInfo{
				{ID: "qwen2.5:7b", Recommended: true, Description: "Recommended — run: ollama pull qwen2.5:7b"},
				{ID: "llama3.1:8b", Recommended: false, Description: "General purpose — run: ollama pull llama3.1:8b"},
			})
			return
		}
		defer resp.Body.Close()
		var tagResp struct {
			Models []struct {
				Name string `json:"name"`
				Size int64  `json:"size"`
			} `json:"models"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&tagResp); err != nil || len(tagResp.Models) == 0 {
			json.NewEncoder(w).Encode([]modelInfo{
				{ID: "qwen2.5:7b", Recommended: true, Description: "Recommended — run: ollama pull qwen2.5:7b"},
			})
			return
		}
		models := make([]modelInfo, 0, len(tagResp.Models))
		for _, m := range tagResp.Models {
			desc := fmt.Sprintf("%.1f GB", float64(m.Size)/1e9)
			recommended := strings.Contains(m.Name, "qwen") || strings.Contains(m.Name, "llama")
			models = append(models, modelInfo{ID: m.Name, Recommended: recommended, Description: desc})
		}
		json.NewEncoder(w).Encode(models)
	case "custom":
		baseURL := body.BaseURL
		apiKey := body.APIKey
		if apiKey == "" {
			if saved, err := config.GetAPIKey("custom"); err == nil {
				apiKey = saved
			}
		}
		format := body.Format
		if baseURL == "" {
			json.NewEncoder(w).Encode([]modelInfo{})
			return
		}
		baseURL = strings.TrimRight(baseURL, "/")
		if format == "claude" {
			json.NewEncoder(w).Encode([]modelInfo{
				{ID: "claude-sonnet-4-20250514", Recommended: true, Description: "Sonnet 4"},
				{ID: "claude-haiku-4-5-20251001", Recommended: false, Description: "Haiku 4.5"},
				{ID: "claude-opus-4-20250514", Recommended: false, Description: "Opus 4"},
			})
			return
		}
		client := &http.Client{Timeout: 10 * time.Second}
		paths := []string{"/models", "/v1/models"}
		var models []modelInfo
		var lastErr string
		for _, path := range paths {
			req, _ := http.NewRequest("GET", baseURL+path, nil)
			if apiKey != "" {
				req.Header.Set("Authorization", "Bearer "+apiKey)
			}
			resp, err := client.Do(req)
			if err != nil {
				lastErr = "Connection failed: " + err.Error()
				continue
			}
			if resp.StatusCode >= 400 {
				errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
				resp.Body.Close()
				lastErr = fmt.Sprintf("%s%s returned %d: %s", baseURL, path, resp.StatusCode, string(errBody))
				continue
			}
			rawBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			resp.Body.Close()
			var wrapped struct {
				Data []struct {
					ID      string `json:"id"`
					OwnedBy string `json:"owned_by"`
				} `json:"data"`
			}
			if json.Unmarshal(rawBody, &wrapped) == nil && len(wrapped.Data) > 0 {
				for _, m := range wrapped.Data {
					models = append(models, modelInfo{ID: m.ID, Description: m.OwnedBy})
				}
				break
			}
			var flat []struct {
				ID      string `json:"id"`
				OwnedBy string `json:"owned_by"`
			}
			if json.Unmarshal(rawBody, &flat) == nil && len(flat) > 0 {
				for _, m := range flat {
					models = append(models, modelInfo{ID: m.ID, Description: m.OwnedBy})
				}
				break
			}
			lastErr = fmt.Sprintf("%s%s returned unexpected format", baseURL, path)
		}
		if len(models) == 0 && lastErr != "" {
			json.NewEncoder(w).Encode(map[string]any{"error": lastErr, "models": []modelInfo{}})
			return
		}
		json.NewEncoder(w).Encode(models)
	default:
		json.NewEncoder(w).Encode([]modelInfo{})
	}
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	metrics, _ := s.db.GetAllLatestMetrics()

	netMetrics := map[string]any{}
	for _, m := range metrics {
		key := m.PluginName + "." + m.Name
		netMetrics[key] = map[string]any{
			"value":     m.Value,
			"unit":      m.Unit,
			"tags":      m.Tags,
			"timestamp": m.Timestamp,
		}
	}

	plugins := make([]map[string]any, 0)
	if s.pluginMgr != nil {
		for name, inst := range s.pluginMgr.Registry().All() {
			plugins = append(plugins, map[string]any{
				"name":    name,
				"type":    inst.Manifest.Type,
				"healthy": inst.Healthy,
			})
		}
	}

	diagTotal := 0
	diagUnresolved := 0
	s.db.Get(&diagTotal, "SELECT COUNT(*) FROM diagnosis_records")
	s.db.Get(&diagUnresolved, "SELECT COUNT(*) FROM diagnosis_records WHERE resolved = false OR resolved IS NULL")

	json.NewEncoder(w).Encode(map[string]any{
		"metrics":          netMetrics,
		"plugins":          plugins,
		"diagnosis_total":  diagTotal,
		"diag_unresolved":  diagUnresolved,
		"has_data":         len(metrics) > 0,
	})
}

func (s *Server) handleSpeedTestSubmit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Download float64  `json:"download"`
		Upload   float64  `json:"upload"`
		Latency  *float64 `json:"latency,omitempty"`
		Jitter   *float64 `json:"jitter,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", 400)
		return
	}

	now := time.Now()
	tags := `{"source":"cloudflare-browser","phase":"final"}`

	if req.Download > 0 {
		s.db.InsertMetric(&storage.Metric{
			PluginName: "collector-speedtest",
			Name:       "download_speed",
			Value:      req.Download,
			Unit:       "Mbps",
			Tags:       tags,
			Timestamp:  now,
		})
	}
	if req.Upload > 0 {
		s.db.InsertMetric(&storage.Metric{
			PluginName: "collector-speedtest",
			Name:       "upload_speed",
			Value:      req.Upload,
			Unit:       "Mbps",
			Tags:       tags,
			Timestamp:  now,
		})
	}

	// Publish speed event so alert evaluator can check thresholds
	if s.bus != nil && (req.Download > 0 || req.Upload > 0) {
		s.bus.Publish(eventbus.Event{
			Type:   "speed.result",
			Source: "browser-speedtest",
			Payload: map[string]any{
				"download": req.Download,
				"upload":   req.Upload,
			},
		})
	}

	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleCollect(w http.ResponseWriter, r *http.Request) {
	if s.pluginMgr == nil {
		http.Error(w, "no plugin manager", 500)
		return
	}

	skipNames := map[string]bool{}
	if skip := r.URL.Query().Get("skip"); skip != "" {
		for _, name := range strings.Split(skip, ",") {
			skipNames[strings.TrimSpace(name)] = true
		}
	}

	collectors := s.pluginMgr.Registry().ByType("collector")
	results := make([]map[string]any, 0)

	for _, inst := range collectors {
		if skipNames[inst.Manifest.Name] {
			continue
		}
		ctx := r.Context()
		stream, err := inst.Client.Collect(ctx, &pb.CollectRequest{})
		if err != nil {
			results = append(results, map[string]any{
				"plugin": inst.Manifest.Name,
				"error":  err.Error(),
			})
			continue
		}

		var pluginMetrics []map[string]any
		for {
			md, err := stream.Recv()
			if err != nil {
				break
			}

			phase := ""
			if md.Tags != nil {
				phase = md.Tags["phase"]
			}

			if phase == "progress" {
				s.wsHub.Broadcast(map[string]any{
					"type":  "speed_progress",
					"metric": md.Name,
					"value":  md.Value,
					"unit":   md.Unit,
				})
				continue
			}

			metric := &storage.Metric{
				PluginName: inst.Manifest.Name,
				Name:       md.Name,
				Value:      md.Value,
				Unit:       md.Unit,
				Timestamp:  time.Now(),
			}
			if md.Tags != nil {
				tagsJSON, _ := json.Marshal(md.Tags)
				metric.Tags = string(tagsJSON)
			}
			s.db.InsertMetric(metric)
			pluginMetrics = append(pluginMetrics, map[string]any{
				"name":  md.Name,
				"value": md.Value,
				"unit":  md.Unit,
			})
		}
		results = append(results, map[string]any{
			"plugin":  inst.Manifest.Name,
			"metrics": pluginMetrics,
		})

		// Publish metric events for alert evaluation
		if s.bus != nil && len(pluginMetrics) > 0 {
			payload := map[string]any{}
			for _, m := range pluginMetrics {
				if name, ok := m["name"].(string); ok {
					// Use short key: "ping_latency" → "latency", "download_speed" → "download"
					short := name
					for _, prefix := range []string{"ping_", "dns_", "download_", "upload_"} {
						if len(name) > len(prefix) && name[:len(prefix)] == prefix {
							short = name[len(prefix):]
							break
						}
					}
					payload[short] = m["value"]
				}
			}
			evType := ""
			switch {
			case strings.Contains(inst.Manifest.Name, "speedtest"):
				evType = "speed.result"
			case strings.Contains(inst.Manifest.Name, "ping"):
				evType = "ping.result"
			case strings.Contains(inst.Manifest.Name, "dns"):
				evType = "dns.result"
			case strings.Contains(inst.Manifest.Name, "linktest"):
				evType = "link.result"
			}
			if evType != "" {
				s.bus.Publish(eventbus.Event{
					Type:    evType,
					Source:  inst.Manifest.Name,
					Payload: payload,
				})
			}
		}
	}

	json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"results": results,
	})
}

func (s *Server) handleNetworkInfo(w http.ResponseWriter, r *http.Request) {
	info := map[string]any{}

	// Local IP + interface
	if ifaces, err := net.Interfaces(); err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil || len(addrs) == 0 {
				continue
			}
			for _, addr := range addrs {
				if ipNet, ok := addr.(*net.IPNet); ok && ipNet.IP.To4() != nil {
					info["local_ip"] = ipNet.IP.String()
					info["interface"] = iface.Name
					if iface.Flags&net.FlagBroadcast != 0 {
						if strings.HasPrefix(iface.Name, "en") || strings.HasPrefix(iface.Name, "wl") {
							info["connection_type"] = "WiFi"
						} else {
							info["connection_type"] = "Ethernet"
						}
					}
					break
				}
			}
			if info["local_ip"] != nil {
				break
			}
		}
	}

	// Gateway
	var gatewayCmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		gatewayCmd = exec.Command("route", "-n", "get", "default")
	} else {
		gatewayCmd = exec.Command("ip", "route")
	}
	if out, err := gatewayCmd.Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			if runtime.GOOS == "darwin" && strings.Contains(line, "gateway:") {
				parts := strings.Fields(line)
				for i, p := range parts {
					if p == "gateway:" && i+1 < len(parts) {
						info["gateway"] = parts[i+1]
					}
				}
			} else if strings.Contains(line, "default via") {
				parts := strings.Fields(line)
				if len(parts) >= 3 {
					info["gateway"] = parts[2]
				}
			}
		}
	}

	// Public IP + ISP via ipinfo.io
	client := &http.Client{Timeout: 5 * time.Second}
	if resp, err := client.Get("https://ipinfo.io/json"); err == nil {
		defer resp.Body.Close()
		var ipInfo struct {
			IP    string `json:"ip"`
			Org   string `json:"org"`
			City  string `json:"city"`
			Country string `json:"country"`
		}
		if json.NewDecoder(resp.Body).Decode(&ipInfo) == nil {
			info["public_ip"] = ipInfo.IP
			info["isp"] = ipInfo.Org
			info["location"] = ipInfo.City + ", " + ipInfo.Country
		}
	}

	json.NewEncoder(w).Encode(info)
}

func (s *Server) handleMetricHistory(w http.ResponseWriter, r *http.Request) {
	name := r.URL.Query().Get("name")
	hoursStr := r.URL.Query().Get("hours")
	hours := 24
	if h, err := strconv.Atoi(hoursStr); err == nil && h > 0 {
		hours = h
	}
	if hours > 168 {
		hours = 168
	}

	since := time.Now().Add(-time.Duration(hours) * time.Hour)
	var metrics []storage.Metric
	err := s.db.Select(&metrics,
		`SELECT * FROM metrics WHERE name = ? AND timestamp >= ? ORDER BY timestamp ASC`,
		name, since,
	)
	if err != nil {
		metrics = []storage.Metric{}
	}
	if metrics == nil {
		metrics = []storage.Metric{}
	}

	points := make([]map[string]any, 0, len(metrics))
	for _, m := range metrics {
		points = append(points, map[string]any{
			"value":     m.Value,
			"unit":      m.Unit,
			"timestamp": m.Timestamp,
			"tags":      m.Tags,
		})
	}
	json.NewEncoder(w).Encode(points)
}

func (s *Server) handleRouterDetect(w http.ResponseWriter, r *http.Request) {
	gateway := ""
	if g := r.URL.Query().Get("ip"); g != "" {
		gateway = g
	} else {
		var gatewayCmd *exec.Cmd
		if runtime.GOOS == "darwin" {
			gatewayCmd = exec.Command("route", "-n", "get", "default")
		} else {
			gatewayCmd = exec.Command("ip", "route")
		}
		if out, err := gatewayCmd.Output(); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				if runtime.GOOS == "darwin" && strings.Contains(line, "gateway:") {
					parts := strings.Fields(line)
					for i, p := range parts {
						if p == "gateway:" && i+1 < len(parts) {
							gateway = parts[i+1]
						}
					}
				} else if strings.Contains(line, "default via") {
					parts := strings.Fields(line)
					if len(parts) >= 3 {
						gateway = parts[2]
					}
				}
			}
		}
	}
	if gateway == "" {
		http.Error(w, "could not detect gateway", 500)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	result := router.SmartDetect(ctx, gateway)
	s.lastDetect = result

	if result.Adapter != nil {
		s.routerAdapter = result.Adapter
	}

	if result.Router != nil && result.Router.Brand != "unknown" {
		s.cfg.Update(func(c *config.Config) {
			c.Router.GatewayIP = result.Router.IP
			c.Router.Brand = result.Router.Brand
		})
		s.cfg.Save(s.cfgPath)
	}

	json.NewEncoder(w).Encode(map[string]any{
		"detected":           result.Router != nil && result.Router.Brand != "unknown",
		"gateway":            gateway,
		"is_ont":             result.IsONT,
		"gateway_info":       result.Gateway,
		"router":             result.Router,
		"devices":            result.AllDevices,
		"lan_devices":        result.LANDevices,
		"discovered_devices": result.DiscoveredDevices,
		"mesh_nodes":         result.MeshNodes,
		"wan_links":          result.WANLinks,
		"isp":                result.ISP,
	})
}

func (s *Server) handleRouterLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IP       string `json:"ip"`
		Brand    string `json:"brand"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", 400)
		return
	}

	var adapter router.Adapter
	for _, a := range router.AllAdapters() {
		if a.Name() == req.Brand {
			adapter = a
			break
		}
	}
	if adapter == nil {
		http.Error(w, "unsupported router brand: "+req.Brand, 400)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	if err := adapter.Login(ctx, router.Credentials{
		IP: req.IP, Username: req.Username, Password: req.Password,
	}); err != nil {
		json.NewEncoder(w).Encode(map[string]any{"success": false, "error": err.Error()})
		return
	}

	s.routerAdapter = adapter
	s.cfg.Update(func(c *config.Config) {
		c.Router.GatewayIP = req.IP
		c.Router.Brand = req.Brand
		c.Router.Username = req.Username
	})
	if req.Password != "" {
		config.SetAPIKey("router", req.Password)
	}
	s.cfg.Save(s.cfgPath)

	json.NewEncoder(w).Encode(map[string]any{"success": true})
}

func (s *Server) handleRouterStatus(w http.ResponseWriter, r *http.Request) {
	if s.routerAdapter == nil {
		json.NewEncoder(w).Encode(map[string]any{"configured": false})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	status, err := s.routerAdapter.GetStatus(ctx)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	json.NewEncoder(w).Encode(status)
}

func (s *Server) handleRouterClients(w http.ResponseWriter, r *http.Request) {
	if s.routerAdapter == nil {
		json.NewEncoder(w).Encode([]any{})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	clients, err := s.routerAdapter.GetClients(ctx)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}

	now := time.Now()
	s.db.MarkAllDevicesOffline()
	for _, c := range clients {
		s.db.UpsertDevice(&storage.Device{
			MAC: c.MAC, IP: c.IP, Hostname: c.Hostname,
			Interface: c.Interface, Online: c.Online,
			FirstSeen: now, LastSeen: now,
		})
	}

	json.NewEncoder(w).Encode(clients)
}

func (s *Server) handleTopology(w http.ResponseWriter, r *http.Request) {
	type TopoNode struct {
		ID        string `json:"id"`
		Type      string `json:"type"`
		Label     string `json:"label"`
		IP        string `json:"ip,omitempty"`
		Online    bool   `json:"online"`
		Interface string `json:"interface,omitempty"`
		DevType   string `json:"dev_type,omitempty"`
	}
	type TopoEdge struct {
		From  string `json:"from"`
		To    string `json:"to"`
		Type  string `json:"type"`
		Label string `json:"label,omitempty"`
	}

	nodes := []TopoNode{}
	edges := []TopoEdge{}

	gateway := s.cfg.Router.GatewayIP
	if gateway == "" {
		var gatewayCmd *exec.Cmd
		if runtime.GOOS == "darwin" {
			gatewayCmd = exec.Command("route", "-n", "get", "default")
		} else {
			gatewayCmd = exec.Command("ip", "route")
		}
		if out, err := gatewayCmd.Output(); err == nil {
			for _, line := range strings.Split(string(out), "\n") {
				if runtime.GOOS == "darwin" && strings.Contains(line, "gateway:") {
					parts := strings.Fields(line)
					for i, p := range parts {
						if p == "gateway:" && i+1 < len(parts) {
							gateway = parts[i+1]
						}
					}
				} else if strings.Contains(line, "default via") {
					parts := strings.Fields(line)
					if len(parts) >= 3 {
						gateway = parts[2]
					}
				}
			}
		}
	}

	// WAN links — check if adapter supports multi-WAN
	var wanLinks []router.WANLink
	if d := s.lastDetect; d != nil && len(d.WANLinks) > 0 {
		wanLinks = d.WANLinks
	} else if s.routerAdapter != nil {
		if wa, ok := s.routerAdapter.(router.WANAdapter); ok {
			wanLinks, _ = wa.GetWANLinks(r.Context())
		}
	}

	if len(wanLinks) > 1 {
		for i, link := range wanLinks {
			ispID := fmt.Sprintf("isp-%d", i)
			label := link.Name
			if link.Type == "4g/5g" {
				label = "4G/5G"
			} else if link.Type == "backup" {
				label = "Backup WAN"
			} else {
				label = "Internet"
			}
			nodes = append(nodes, TopoNode{
				ID: ispID, Type: "isp", Label: label, IP: link.IP, Online: link.Status == "up",
			})
		}
	} else {
		nodes = append(nodes, TopoNode{ID: "isp", Type: "isp", Label: "Internet", Online: true})
	}

	parentID := "isp"
	if len(wanLinks) > 1 {
		parentID = "isp-0"
	}

	if d := s.lastDetect; d != nil && d.IsONT && d.Gateway != nil {
		ontLabel := d.Gateway.Model
		if ontLabel == "" {
			ontLabel = "ONT/Modem"
		}
		nodes = append(nodes, TopoNode{
			ID: "ont", Type: "ont", Label: ontLabel, IP: d.Gateway.IP, Online: true,
		})
		if len(wanLinks) > 1 {
			for i, link := range wanLinks {
				edges = append(edges, TopoEdge{
					From: fmt.Sprintf("isp-%d", i), To: "ont", Type: "wan", Label: link.Name,
				})
			}
		} else {
			edges = append(edges, TopoEdge{From: parentID, To: "ont", Type: "wan"})
		}
		parentID = "ont"

		if d.Router != nil && d.Router.IP != d.Gateway.IP {
			routerLabel := d.Router.Model
			if routerLabel == "" || routerLabel == "Router" {
				routerLabel = "Router"
			}
			nodes = append(nodes, TopoNode{
				ID: "router", Type: "router", Label: routerLabel, IP: d.Router.IP, Online: true,
			})
			edges = append(edges, TopoEdge{From: "ont", To: "router", Type: "lan"})
			parentID = "router"
		}

		for _, dev := range d.AllDevices {
			if dev.IP == d.Gateway.IP || (d.Router != nil && dev.IP == d.Router.IP) {
				continue
			}
			nodes = append(nodes, TopoNode{
				ID: "scan-" + dev.IP, Type: "router", Label: dev.Model, IP: dev.IP, Online: true,
			})
			edges = append(edges, TopoEdge{From: "ont", To: "scan-" + dev.IP, Type: "lan"})
		}
	} else {
		routerLabel := "Router"
		if s.cfg.Router.Brand != "" && s.cfg.Router.Brand != "unknown" {
			routerLabel = strings.ToUpper(s.cfg.Router.Brand[:1]) + s.cfg.Router.Brand[1:] + " Router"
		}
		if d := s.lastDetect; d != nil && d.Gateway != nil && d.Gateway.Model != "" && d.Gateway.Model != "Gateway" {
			routerLabel = d.Gateway.Model
		}

		routerIP := gateway
		if s.cfg.Router.GatewayIP != "" {
			routerIP = s.cfg.Router.GatewayIP
		}
		nodes = append(nodes, TopoNode{
			ID: "router", Type: "router", Label: routerLabel, IP: routerIP, Online: true,
		})
		if len(wanLinks) > 1 {
			for i, link := range wanLinks {
				edges = append(edges, TopoEdge{
					From: fmt.Sprintf("isp-%d", i), To: "router", Type: "wan", Label: link.Name,
				})
			}
		} else {
			edges = append(edges, TopoEdge{From: parentID, To: "router", Type: "wan"})
		}
		parentID = "router"
	}

	// Mesh nodes — AP nodes connect to the router, clients connect to their AP
	var meshNodes []router.MeshNode
	if d := s.lastDetect; d != nil && len(d.MeshNodes) > 0 {
		meshNodes = d.MeshNodes
	} else if s.routerAdapter != nil {
		if ma, ok := s.routerAdapter.(router.MeshAdapter); ok {
			meshNodes, _ = ma.GetMeshNodes(r.Context())
		}
	}

	meshClientIPs := map[string]string{}
	for i, mn := range meshNodes {
		apID := fmt.Sprintf("ap-%d", i)
		label := mn.Model
		if label == "" {
			label = "AP"
		}
		if mn.Band != "" {
			label += " (" + mn.Band + ")"
		}
		nodes = append(nodes, TopoNode{
			ID: apID, Type: "router", Label: label, IP: mn.IP, Online: mn.Online,
		})
		edgeType := "lan"
		if mn.ConnType == "wifi" {
			edgeType = "wifi"
		}
		edges = append(edges, TopoEdge{From: parentID, To: apID, Type: edgeType})

		for _, c := range mn.Clients {
			meshClientIPs[c.IP] = apID
		}
	}

	addedIPs := map[string]bool{}
	devices, _ := s.db.GetDevices()
	for _, d := range devices {
		ifType := "ethernet"
		if d.Interface == "wifi_2g" || d.Interface == "wifi_5g" || d.Interface == "wifi" {
			ifType = "wifi"
		}
		label := d.Hostname
		if label == "" {
			label = d.IP
		}
		connectTo := parentID
		if apID, ok := meshClientIPs[d.IP]; ok {
			connectTo = apID
		}
		nodes = append(nodes, TopoNode{
			ID: d.MAC, Type: "device", Label: label, IP: d.IP,
			Online: d.Online, Interface: d.Interface,
		})
		edges = append(edges, TopoEdge{From: connectTo, To: d.MAC, Type: ifType})
		addedIPs[d.IP] = true
	}

	var lanDevices []router.LANDevice
	if d := s.lastDetect; d != nil && len(d.LANDevices) > 0 {
		lanDevices = d.LANDevices
	} else {
		excludeIPs := []string{gateway}
		if gateway != "" {
			lanDevices = router.ScanLAN(r.Context(), excludeIPs...)
		}
	}
	for _, d := range lanDevices {
		if addedIPs[d.IP] {
			continue
		}
		nodeID := "lan-" + d.MAC
		if d.MAC == "" {
			nodeID = "lan-" + d.IP
		}
		label := d.Hostname
		if label == "" && d.Vendor != "" {
			label = d.Vendor
		}
		if label == "" {
			label = d.IP
		}
		if d.IsLocal {
			label += " (this device)"
		}
		edgeType := "lan"
		if d.ConnType == "wifi" {
			edgeType = "wifi"
		}
		connectTo := parentID
		if apID, ok := meshClientIPs[d.IP]; ok {
			connectTo = apID
		}
		nodes = append(nodes, TopoNode{
			ID: nodeID, Type: "device", Label: label, IP: d.IP, Online: true,
		})
		edges = append(edges, TopoEdge{From: connectTo, To: nodeID, Type: edgeType})
		addedIPs[d.IP] = true
	}

	// SSDP-discovered devices that aren't already in the topology
	if d := s.lastDetect; d != nil {
		for _, disc := range d.DiscoveredDevices {
			if addedIPs[disc.IP] || disc.IP == gateway {
				continue
			}
			nodeID := "ssdp-" + disc.IP
			label := disc.Hostname
			if label == "" && disc.Model != "" {
				label = disc.Model
			}
			if label == "" {
				label = disc.IP
			}
			nodeType := "device"
			if disc.Type == "router" {
				nodeType = "router"
			}
			nodes = append(nodes, TopoNode{
				ID: nodeID, Type: nodeType, Label: label, IP: disc.IP,
				Online: true, DevType: disc.Type,
			})
			edges = append(edges, TopoEdge{From: parentID, To: nodeID, Type: "lan"})
			addedIPs[disc.IP] = true
		}
	}

	json.NewEncoder(w).Encode(map[string]any{"nodes": nodes, "edges": edges})
}

func (s *Server) handleGetRouterConfig(w http.ResponseWriter, r *http.Request) {
	brands := []string{}
	for _, a := range router.AllAdapters() {
		brands = append(brands, a.Name())
	}
	json.NewEncoder(w).Encode(map[string]any{
		"gateway_ip":  s.cfg.Router.GatewayIP,
		"brand":       s.cfg.Router.Brand,
		"username":    s.cfg.Router.Username,
		"connected":   s.routerAdapter != nil,
		"adapters":    brands,
	})
}

func (s *Server) handleGetNetworks(w http.ResponseWriter, r *http.Request) {
	brands := []string{}
	for _, a := range router.AllAdapters() {
		brands = append(brands, a.Name())
	}

	type networkResp struct {
		SSID      string `json:"ssid"`
		GatewayIP string `json:"gateway_ip"`
		Brand     string `json:"brand"`
		Username  string `json:"username"`
		Connected bool   `json:"connected"`
	}

	var nets []networkResp
	for _, n := range s.cfg.Networks {
		_, connected := s.networkAdapters[n.SSID]
		nets = append(nets, networkResp{
			SSID:      n.SSID,
			GatewayIP: n.GatewayIP,
			Brand:     n.Brand,
			Username:  n.Username,
			Connected: connected,
		})
	}
	if nets == nil {
		nets = []networkResp{}
	}

	json.NewEncoder(w).Encode(map[string]any{
		"networks": nets,
		"adapters": brands,
	})
}

func (s *Server) handleSaveNetworks(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Networks []struct {
			SSID      string `json:"ssid"`
			GatewayIP string `json:"gateway_ip"`
			Brand     string `json:"brand"`
			Username  string `json:"username"`
		} `json:"networks"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", 400)
		return
	}

	s.cfg.Update(func(c *config.Config) {
		c.Networks = make([]config.NetworkEntry, len(req.Networks))
		for i, n := range req.Networks {
			c.Networks[i] = config.NetworkEntry{
				SSID:      n.SSID,
				GatewayIP: n.GatewayIP,
				Brand:     n.Brand,
				Username:  n.Username,
			}
		}
	})
	s.cfg.Save(s.cfgPath)

	json.NewEncoder(w).Encode(map[string]any{"ok": true})
}

func (s *Server) handleNetworkLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SSID     string `json:"ssid"`
		IP       string `json:"ip"`
		Brand    string `json:"brand"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", 400)
		return
	}

	var adapter router.Adapter
	for _, a := range router.AllAdapters() {
		if a.Name() == req.Brand {
			adapter = a
			break
		}
	}
	if adapter == nil {
		json.NewEncoder(w).Encode(map[string]any{"success": false, "error": "unsupported brand: " + req.Brand})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	if err := adapter.Login(ctx, router.Credentials{
		IP: req.IP, Username: req.Username, Password: req.Password,
	}); err != nil {
		json.NewEncoder(w).Encode(map[string]any{"success": false, "error": err.Error()})
		return
	}

	s.networkAdapters[req.SSID] = adapter

	// Also set as primary adapter if it's the first one
	if s.routerAdapter == nil {
		s.routerAdapter = adapter
	}

	// Save credentials
	if req.Password != "" {
		config.SetAPIKey("network-"+req.SSID, req.Password)
	}

	// Update config entry
	s.cfg.Update(func(c *config.Config) {
		found := false
		for i := range c.Networks {
			if c.Networks[i].SSID == req.SSID {
				c.Networks[i].GatewayIP = req.IP
				c.Networks[i].Brand = req.Brand
				c.Networks[i].Username = req.Username
				found = true
				break
			}
		}
		if !found {
			c.Networks = append(c.Networks, config.NetworkEntry{
				SSID:      req.SSID,
				GatewayIP: req.IP,
				Brand:     req.Brand,
				Username:  req.Username,
			})
		}
	})
	s.cfg.Save(s.cfgPath)

	json.NewEncoder(w).Encode(map[string]any{"success": true})
}

func (s *Server) handleTraffic(w http.ResponseWriter, r *http.Request) {
	stats := router.GetTrafficStats()
	if stats == nil {
		json.NewEncoder(w).Encode(map[string]any{"ok": false})
		return
	}
	json.NewEncoder(w).Encode(map[string]any{
		"ok":        true,
		"interface": stats.Interface,
		"rx_bytes":  stats.RxBytes,
		"tx_bytes":  stats.TxBytes,
	})
}

func (s *Server) detectGateway() string {
	if s.cfg.Router.GatewayIP != "" {
		return s.cfg.Router.GatewayIP
	}
	var gatewayCmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		gatewayCmd = exec.Command("route", "-n", "get", "default")
	} else {
		gatewayCmd = exec.Command("ip", "route")
	}
	if out, err := gatewayCmd.Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			if runtime.GOOS == "darwin" && strings.Contains(line, "gateway:") {
				parts := strings.Fields(line)
				for i, p := range parts {
					if p == "gateway:" && i+1 < len(parts) {
						return parts[i+1]
					}
				}
			} else if strings.Contains(line, "default via") {
				parts := strings.Fields(line)
				if len(parts) >= 3 {
					return parts[2]
				}
			}
		}
	}
	return ""
}

func (s *Server) handleFullDiscovery(w http.ResponseWriter, r *http.Request) {
	gateway := s.detectGateway()
	if gateway == "" {
		http.Error(w, "could not detect gateway", 500)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	result := router.FullDiscovery(ctx, gateway)
	s.lastDiscovery = result
	json.NewEncoder(w).Encode(result)
}

func (s *Server) handleWiFiScan(w http.ResponseWriter, r *http.Request) {
	networks, err := router.ScanWiFi(r.Context())
	if err != nil {
		json.NewEncoder(w).Encode(map[string]any{"groups": []any{}, "error": err.Error()})
		return
	}
	groups := router.GroupWiFiByDevice(networks)
	json.NewEncoder(w).Encode(map[string]any{"groups": groups})
}

// --- Notifications ---

func (s *Server) handleGetNotifications(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if l := r.URL.Query().Get("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}

	notifs, err := s.db.GetNotifications(limit)
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	unread, _ := s.db.GetUnreadCount()
	json.NewEncoder(w).Encode(map[string]any{
		"notifications": notifs,
		"unread":        unread,
	})
}

func (s *Server) handleMarkNotifRead(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	if idStr == "all" {
		if err := s.db.MarkAllRead(); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
		return
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "invalid id", 400)
		return
	}
	if err := s.db.MarkNotificationRead(id); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

func (s *Server) handleDismissNotif(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "invalid id", 400)
		return
	}
	if err := s.db.DismissNotification(id); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}
