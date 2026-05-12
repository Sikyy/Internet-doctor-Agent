package server

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Sikyy/Internet-doctor-Agent/internal/config"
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

func (s *Server) handleCollect(w http.ResponseWriter, r *http.Request) {
	if s.pluginMgr == nil {
		http.Error(w, "no plugin manager", 500)
		return
	}

	collectors := s.pluginMgr.Registry().ByType("collector")
	results := make([]map[string]any, 0)

	for _, inst := range collectors {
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
	}

	json.NewEncoder(w).Encode(map[string]any{
		"status":  "ok",
		"results": results,
	})
}
