package router

import (
	"context"
	"testing"
)

type mockAdapter struct{}

func (m *mockAdapter) Name() string                                              { return "mock" }
func (m *mockAdapter) Detect(ctx context.Context, ip string) (*RouterInfo, error) { return nil, nil }
func (m *mockAdapter) Login(ctx context.Context, creds Credentials) error        { return nil }
func (m *mockAdapter) GetStatus(ctx context.Context) (*RouterStatus, error)      { return nil, nil }
func (m *mockAdapter) GetClients(ctx context.Context) ([]Client, error)          { return nil, nil }
func (m *mockAdapter) GetWiFi(ctx context.Context) ([]WiFiBand, error)           { return nil, nil }
func (m *mockAdapter) Close() error                                              { return nil }

func TestRegistryRoundTrip(t *testing.T) {
	Register("mock", func() Adapter { return &mockAdapter{} })
	adapters := AllAdapters()
	found := false
	for _, a := range adapters {
		if a.Name() == "mock" {
			found = true
		}
	}
	if !found {
		t.Fatal("mock adapter not found in registry")
	}
}
