package server

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/Sikyy/Internet-doctor-Agent/internal/config"
	"github.com/Sikyy/Internet-doctor-Agent/internal/storage"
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
	if provider == "claude" {
		apiKeySet = claudeErr == nil
	} else if provider == "openai" {
		apiKeySet = openaiErr == nil
	}
	json.NewEncoder(w).Encode(map[string]any{
		"provider":    provider,
		"api_key_set": apiKeySet,
		"model":       s.cfg.AI.Model,
		"ollama_url":  s.cfg.AI.OllamaURL,
	})
}

func (s *Server) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	if s.cfg == nil {
		http.Error(w, "config not available", 500)
		return
	}
	var req struct {
		Provider  string `json:"provider"`
		APIKey    string `json:"api_key,omitempty"`
		Model     string `json:"model"`
		OllamaURL string `json:"ollama_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", 400)
		return
	}
	s.cfg.Update(func(c *config.Config) {
		c.AI.Provider = req.Provider
		c.AI.Model = req.Model
		c.AI.OllamaURL = req.OllamaURL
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
