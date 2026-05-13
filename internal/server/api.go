package server

import (
	"io/fs"
	"net/http"

	"github.com/Sikyy/Internet-doctor-Agent/web"
)

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /api/health", s.handleHealth)
	s.mux.HandleFunc("GET /api/status", s.handleStatus)
	s.mux.HandleFunc("GET /api/events", s.handleGetEvents)
	s.mux.HandleFunc("GET /api/metrics/{plugin}", s.handleGetMetrics)
	s.mux.HandleFunc("POST /api/chat", s.handleChat)
	s.mux.HandleFunc("POST /api/diagnose", s.handleDiagnose)
	s.mux.HandleFunc("POST /api/diagnosis/{id}/feedback", s.handleDiagnosisFeedback)
	s.mux.HandleFunc("GET /api/plugins", s.handleListPlugins)
	s.mux.HandleFunc("GET /api/config", s.handleGetConfig)
	s.mux.HandleFunc("PUT /api/config", s.handleUpdateConfig)
	s.mux.HandleFunc("POST /api/config/verify", s.handleVerifyAPIKey)
	s.mux.HandleFunc("POST /api/config/models", s.handleListModels)
	s.mux.HandleFunc("GET /api/dashboard", s.handleDashboard)
	s.mux.HandleFunc("POST /api/collect", s.handleCollect)
	s.mux.HandleFunc("POST /api/metrics/speedtest", s.handleSpeedTestSubmit)
	s.mux.HandleFunc("GET /api/network-info", s.handleNetworkInfo)
	s.mux.HandleFunc("GET /api/metrics/history", s.handleMetricHistory)
	s.mux.HandleFunc("POST /api/router/detect", s.handleRouterDetect)
	s.mux.HandleFunc("POST /api/router/login", s.handleRouterLogin)
	s.mux.HandleFunc("GET /api/router/config", s.handleGetRouterConfig)
	s.mux.HandleFunc("GET /api/router/status", s.handleRouterStatus)
	s.mux.HandleFunc("GET /api/router/clients", s.handleRouterClients)
	s.mux.HandleFunc("GET /api/networks", s.handleGetNetworks)
	s.mux.HandleFunc("PUT /api/networks", s.handleSaveNetworks)
	s.mux.HandleFunc("POST /api/networks/login", s.handleNetworkLogin)
	s.mux.HandleFunc("GET /api/topology", s.handleTopology)
	s.mux.HandleFunc("GET /api/traffic", s.handleTraffic)
	s.mux.HandleFunc("POST /api/network/scan", s.handleFullDiscovery)
	s.mux.HandleFunc("GET /api/network/wifi", s.handleWiFiScan)
	s.mux.HandleFunc("GET /api/notifications", s.handleGetNotifications)
	s.mux.HandleFunc("POST /api/notifications/{id}/read", s.handleMarkNotifRead)
	s.mux.HandleFunc("DELETE /api/notifications/{id}", s.handleDismissNotif)
	s.mux.HandleFunc("/ws", s.wsHub.HandleWS)

	distFS, _ := fs.Sub(web.StaticFiles, "dist")
	s.mux.Handle("/", http.FileServer(http.FS(distFS)))
}
