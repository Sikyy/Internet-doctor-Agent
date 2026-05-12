package router

import (
	"context"
	"testing"
	"time"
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

func TestDetectTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, _, err := AutoDetect(ctx, "192.0.2.1")
	if err == nil {
		t.Fatal("expected error for unreachable host")
	}
}

func TestOpenWrtRegistered(t *testing.T) {
	adapters := AllAdapters()
	found := false
	for _, a := range adapters {
		if a.Name() == "openwrt" {
			found = true
		}
	}
	if !found {
		t.Fatal("openwrt adapter not registered")
	}
}

func TestTPLinkRegistered(t *testing.T) {
	adapters := AllAdapters()
	found := false
	for _, a := range adapters {
		if a.Name() == "tp-link" {
			found = true
		}
	}
	if !found {
		t.Fatal("tp-link adapter not registered")
	}
}
