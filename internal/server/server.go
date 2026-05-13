package server

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/Sikyy/Internet-doctor-Agent/internal/ai"
	"github.com/Sikyy/Internet-doctor-Agent/internal/config"
	"github.com/Sikyy/Internet-doctor-Agent/internal/eventbus"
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
	bus           *eventbus.Bus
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
	bus *eventbus.Bus,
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
		bus:             bus,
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

// GetNetworkSnapshot implements ai.NetworkSnapshotProvider.
func (s *Server) GetNetworkSnapshot() *ai.NetworkSnapshot {
	snap := &ai.NetworkSnapshot{
		GatewayIP: s.detectGateway(),
	}

	if s.lastDetect != nil {
		if s.lastDetect.Gateway != nil {
			snap.RouterBrand = s.lastDetect.Gateway.Brand
			snap.RouterModel = s.lastDetect.Gateway.Model
		}
		for _, d := range s.lastDetect.LANDevices {
			snap.Devices = append(snap.Devices, ai.NetworkDevice{
				IP:       d.IP,
				MAC:      d.MAC,
				Hostname: d.Hostname,
				Vendor:   d.Vendor,
				DevType:  d.DevType,
				ConnType: d.ConnType,
				IsLocal:  d.IsLocal,
			})
		}
	}

	if s.lastDiscovery != nil {
		if s.lastDiscovery.WAN != nil {
			snap.WANIP = s.lastDiscovery.WAN.ExternalIP
		}
		if s.lastDiscovery.Trace != nil {
			snap.DoubleNAT = s.lastDiscovery.Trace.DoubleNAT
			snap.HopCount = s.lastDiscovery.Trace.HopCount
		}
		// Enrich device types from mDNS
		mdnsMap := map[string]string{}
		for _, m := range s.lastDiscovery.MDNSDevices {
			if m.IP != "" && m.DevType != "" {
				mdnsMap[m.IP] = m.DevType
			}
		}
		for i := range snap.Devices {
			if dt, ok := mdnsMap[snap.Devices[i].IP]; ok {
				snap.Devices[i].DevType = dt
			}
		}
	}

	for _, n := range s.cfg.Networks {
		snap.WiFiSSIDs = append(snap.WiFiSSIDs, n.SSID)
	}

	snap.DeviceCount = len(snap.Devices)
	return snap
}
