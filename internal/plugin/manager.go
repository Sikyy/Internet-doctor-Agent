package plugin

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	pb "github.com/Sikyy/Internet-doctor-Agent/proto/pluginpb"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type Manager struct {
	pluginDir   string
	registry    *Registry
	maxRestarts int
	logger      *slog.Logger
}

func NewManager(pluginDir string, maxRestarts int, logger *slog.Logger) *Manager {
	return &Manager{
		pluginDir:   pluginDir,
		registry:    NewRegistry(),
		maxRestarts: maxRestarts,
		logger:      logger,
	}
}

func (m *Manager) Registry() *Registry {
	return m.registry
}

func (m *Manager) Discover() ([]*Manifest, error) {
	entries, err := os.ReadDir(m.pluginDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var manifests []*Manifest
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		yamlPath := filepath.Join(m.pluginDir, entry.Name(), "plugin.yaml")
		manifest, err := ParseManifest(yamlPath)
		if err != nil {
			m.logger.Warn("skipping plugin", "dir", entry.Name(), "error", err)
			continue
		}
		manifests = append(manifests, manifest)
	}
	return manifests, nil
}

func (m *Manager) Launch(manifest *Manifest) error {
	pluginDir := filepath.Join(m.pluginDir, manifest.Name)
	binaryName := manifest.Name
	if runtime.GOOS == "windows" {
		binaryName += ".exe"
	}
	binaryPath := filepath.Join(pluginDir, binaryName)

	socketPath := filepath.Join(os.TempDir(), fmt.Sprintf("idoctor-%s.sock", manifest.Name))

	cmd := exec.Command(binaryPath)
	cmd.Env = append(os.Environ(), "PLUGIN_SOCKET="+socketPath)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("launch plugin %s: %w", manifest.Name, err)
	}

	// Wait for socket to appear
	for i := 0; i < 50; i++ {
		if _, err := os.Stat(socketPath); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	conn, err := grpc.NewClient(
		"unix://"+socketPath,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		cmd.Process.Kill()
		return fmt.Errorf("connect to plugin %s: %w", manifest.Name, err)
	}

	client := pb.NewPluginServiceClient(conn)

	inst := &PluginInstance{
		Manifest:   manifest,
		Conn:       conn,
		Client:     client,
		Process:    cmd.Process,
		SocketPath: socketPath,
		Healthy:    true,
	}
	m.registry.Register(manifest.Name, inst)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err = client.Init(ctx, &pb.InitRequest{})
	if err != nil {
		m.logger.Warn("plugin init failed", "plugin", manifest.Name, "error", err)
	}

	m.logger.Info("plugin launched", "plugin", manifest.Name, "type", manifest.Type)
	return nil
}

func (m *Manager) HealthCheckAll(ctx context.Context) {
	for name, inst := range m.registry.All() {
		hctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		resp, err := inst.Client.HealthCheck(hctx, &pb.Empty{})
		cancel()

		if err != nil || !resp.Healthy {
			inst.Healthy = false
			m.logger.Warn("plugin unhealthy", "plugin", name, "error", err)
			if inst.Restarts < m.maxRestarts {
				m.logger.Info("restarting plugin", "plugin", name)
				m.Stop(name)
				inst.Restarts++
				m.Launch(inst.Manifest)
			}
		} else {
			inst.Healthy = true
		}
	}
}

func (m *Manager) Stop(name string) {
	inst, ok := m.registry.Get(name)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	inst.Client.Stop(ctx, &pb.Empty{})

	inst.Conn.Close()
	if inst.Process != nil {
		inst.Process.Kill()
	}
	os.Remove(inst.SocketPath)
	m.registry.Remove(name)
}

func (m *Manager) StopAll() {
	for name := range m.registry.All() {
		m.Stop(name)
	}
}
