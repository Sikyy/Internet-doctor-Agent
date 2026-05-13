package config

import (
	"os"
	"sync"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server  ServerConfig  `yaml:"server"`
	AI      AIConfig      `yaml:"ai"`
	Plugins PluginConfig  `yaml:"plugins"`
	Privacy  PrivacyConfig  `yaml:"privacy"`
	Router   RouterConfig   `yaml:"router"`
	Networks []NetworkEntry `yaml:"networks,omitempty"`
	mu       sync.RWMutex
}

type ServerConfig struct {
	Port int    `yaml:"port"`
	Host string `yaml:"host"`
}

type AIConfig struct {
	Provider       string  `yaml:"provider"`
	Model          string  `yaml:"model"`
	OllamaURL      string  `yaml:"ollama_url"`
	CustomBaseURL  string  `yaml:"custom_base_url"`
	CustomFormat   string  `yaml:"custom_format"`
	MaxReActRounds int     `yaml:"max_react_rounds"`
	MonthlyBudget  float64 `yaml:"monthly_budget"`
}

type PluginConfig struct {
	Dir            string `yaml:"dir"`
	HealthCheckSec int    `yaml:"health_check_sec"`
	MaxRestarts    int    `yaml:"max_restarts"`
}

type PrivacyConfig struct {
	AppIdentification bool `yaml:"app_identification"`
	ConsentGiven      bool `yaml:"consent_given"`
}

type RouterConfig struct {
	GatewayIP string `yaml:"gateway_ip"`
	Brand     string `yaml:"brand"`
	Username  string `yaml:"username"`
}

type NetworkEntry struct {
	SSID      string `yaml:"ssid"`
	GatewayIP string `yaml:"gateway_ip"`
	Brand     string `yaml:"brand"`
	Username  string `yaml:"username"`
}

func defaults() *Config {
	return &Config{
		Server:  ServerConfig{Port: 8120, Host: "127.0.0.1"},
		AI:      AIConfig{Provider: "ollama", OllamaURL: "http://localhost:11434", MaxReActRounds: 5},
		Plugins: PluginConfig{Dir: "plugins", HealthCheckSec: 30, MaxRestarts: 3},
		Privacy: PrivacyConfig{AppIdentification: false, ConsentGiven: false},
	}
}

func Load(path string) (*Config, error) {
	cfg := defaults()
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return nil, err
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) Save(path string) error {
	c.mu.RLock()
	defer c.mu.RUnlock()
	data, err := yaml.Marshal(c)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

func (c *Config) Update(fn func(*Config)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	fn(c)
}
