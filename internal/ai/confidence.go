package ai

import (
	"encoding/json"
	"strings"
)

type ConfidenceLevel string

const (
	ConfidenceHigh   ConfidenceLevel = "high"
	ConfidenceMedium ConfidenceLevel = "medium"
	ConfidenceLow    ConfidenceLevel = "low"
)

type DiagnosisOutput struct {
	RootCause    string          `json:"root_cause"`
	Confidence   ConfidenceLevel `json:"confidence"`
	Explanation  string          `json:"explanation"`
	Actions      []ActionItem    `json:"actions,omitempty"`
	Excluded     []string        `json:"excluded,omitempty"`
	NextSteps    []string        `json:"next_steps,omitempty"`
}

type ActionItem struct {
	ToolName    string            `json:"tool_name"`
	Params      map[string]string `json:"params"`
	Description string            `json:"description"`
	RiskLevel   string            `json:"risk_level"`
}

func ParseDiagnosisOutput(content string) (*DiagnosisOutput, error) {
	jsonStart := strings.Index(content, "{")
	jsonEnd := strings.LastIndex(content, "}")
	if jsonStart >= 0 && jsonEnd > jsonStart {
		var output DiagnosisOutput
		if err := json.Unmarshal([]byte(content[jsonStart:jsonEnd+1]), &output); err == nil {
			return &output, nil
		}
	}
	return &DiagnosisOutput{
		Confidence:  ConfidenceLow,
		Explanation: content,
	}, nil
}

func (d *DiagnosisOutput) ShouldAutoExecute() bool {
	return d.Confidence == ConfidenceHigh
}

func (d *DiagnosisOutput) ShouldSuggestOnly() bool {
	return d.Confidence == ConfidenceMedium
}

func (d *DiagnosisOutput) ShouldFallback() bool {
	return d.Confidence == ConfidenceLow
}
