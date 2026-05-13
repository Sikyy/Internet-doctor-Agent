package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/Sikyy/Internet-doctor-Agent/internal/ai"
	"github.com/Sikyy/Internet-doctor-Agent/internal/config"
	"github.com/Sikyy/Internet-doctor-Agent/internal/plugin"
	"github.com/Sikyy/Internet-doctor-Agent/internal/router"
	"github.com/Sikyy/Internet-doctor-Agent/internal/storage"
)

type Server struct {
	db            *storage.DB
	cfg           *config.Config
	cfgPath       string
	orchestrator  *ai.Orchestrator
	pluginMgr     *plugin.Manager
	routerAdapter  router.Adapter
	networkAdapters map[string]router.Adapter
	lastDetect     *router.DetectResult
	lastDiscovery *router.DiscoveryResult
	wsHub         *WSHub
	port          int
	mux           *http.ServeMux
	logger        *slog.Logger
}

func NewServer(
	db *storage.DB,
	cfg *config.Config,
	cfgPath string,
	orchestrator *ai.Orchestrator,
	pluginMgr *plugin.Manager,
	logger *slog.Logger,
	port int,
) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{
		db:              db,
		cfg:             cfg,
		cfgPath:         cfgPath,
		orchestrator:    orchestrator,
		pluginMgr:       pluginMgr,
		networkAdapters: make(map[string]router.Adapter),
		wsHub:           NewWSHub(logger),
		port:            port,
		mux:             http.NewServeMux(),
		logger:          logger,
	}
	s.registerRoutes()
	return s
}

func (s *Server) Router() *http.ServeMux { return s.mux }
func (s *Server) WSHub() *WSHub          { return s.wsHub }

func (s *Server) Start(ctx context.Context) error {
	srv := &http.Server{
		Addr:    fmt.Sprintf(":%d", s.port),
		Handler: s.mux,
	}
	go func() {
		<-ctx.Done()
		srv.Shutdown(context.Background())
	}()
	s.logger.Info("server starting", "port", s.port)
	return srv.ListenAndServe()
}

func (s *Server) SetRouterAdapter(a router.Adapter) {
	s.routerAdapter = a
}
