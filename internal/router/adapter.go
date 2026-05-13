package router

import "context"

type Adapter interface {
	Name() string
	Detect(ctx context.Context, ip string) (*RouterInfo, error)
	Login(ctx context.Context, creds Credentials) error
	GetStatus(ctx context.Context) (*RouterStatus, error)
	GetClients(ctx context.Context) ([]Client, error)
	GetWiFi(ctx context.Context) ([]WiFiBand, error)
	Close() error
}

type MeshAdapter interface {
	GetMeshNodes(ctx context.Context) ([]MeshNode, error)
}

type WANAdapter interface {
	GetWANLinks(ctx context.Context) ([]WANLink, error)
}

type DetectFunc func(ctx context.Context, ip string) (*RouterInfo, error)

var registry []struct {
	name    string
	factory func() Adapter
}

func Register(name string, factory func() Adapter) {
	registry = append(registry, struct {
		name    string
		factory func() Adapter
	}{name, factory})
}

func AllAdapters() []Adapter {
	adapters := make([]Adapter, len(registry))
	for i, r := range registry {
		adapters[i] = r.factory()
	}
	return adapters
}
