package plugin

import (
	"os"
	"sync"

	pb "github.com/Sikyy/Internet-doctor-Agent/proto/pluginpb"
	"google.golang.org/grpc"
)

type PluginInstance struct {
	Manifest   *Manifest
	Conn       *grpc.ClientConn
	Client     pb.PluginServiceClient
	Process    *os.Process
	SocketPath string
	Healthy    bool
	Restarts   int
}

type Registry struct {
	mu      sync.RWMutex
	plugins map[string]*PluginInstance
}

func NewRegistry() *Registry {
	return &Registry{plugins: make(map[string]*PluginInstance)}
}

func (r *Registry) Register(name string, inst *PluginInstance) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.plugins[name] = inst
}

func (r *Registry) Get(name string) (*PluginInstance, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.plugins[name]
	return p, ok
}

func (r *Registry) All() map[string]*PluginInstance {
	r.mu.RLock()
	defer r.mu.RUnlock()
	cp := make(map[string]*PluginInstance, len(r.plugins))
	for k, v := range r.plugins {
		cp[k] = v
	}
	return cp
}

func (r *Registry) ByType(pluginType string) []*PluginInstance {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var result []*PluginInstance
	for _, p := range r.plugins {
		if p.Manifest.Type == pluginType {
			result = append(result, p)
		}
	}
	return result
}

func (r *Registry) Remove(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.plugins, name)
}
