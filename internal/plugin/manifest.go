package plugin

import (
	"os"

	"gopkg.in/yaml.v3"
)

type Manifest struct {
	Name         string   `yaml:"name"`
	Version      string   `yaml:"version"`
	Type         string   `yaml:"type"`
	Description  string   `yaml:"description"`
	Platforms    []string `yaml:"platforms"`
	Schedule     string   `yaml:"schedule"`
	Dependencies []string `yaml:"dependencies"`
	RiskLevel    string   `yaml:"risk_level"`
	Events       struct {
		Publishes  []string `yaml:"publishes"`
		Subscribes []string `yaml:"subscribes"`
	} `yaml:"events"`
}

func ParseManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := yaml.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return &m, nil
}
