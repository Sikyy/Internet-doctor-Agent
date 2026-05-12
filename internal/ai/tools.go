package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/Sikyy/Internet-doctor-Agent/internal/ai/llm"
	"github.com/Sikyy/Internet-doctor-Agent/internal/plugin"
	pb "github.com/Sikyy/Internet-doctor-Agent/proto/pluginpb"
)

type ToolRegistry struct {
	registry *plugin.Registry
}

func NewToolRegistry(registry *plugin.Registry) *ToolRegistry {
	return &ToolRegistry{registry: registry}
}

func (tr *ToolRegistry) GetToolDefs() []llm.ToolDef {
	if tr.registry == nil {
		return nil
	}
	var tools []llm.ToolDef
	for _, inst := range tr.registry.All() {
		if inst.Manifest.Type != "executor" && inst.Manifest.Type != "collector" {
			continue
		}
		ctx := context.Background()
		caps, err := inst.Client.GetCapabilities(ctx, &pb.Empty{})
		if err != nil {
			continue
		}
		for _, td := range caps.Tools {
			tools = append(tools, llm.ToolDef{
				Name:        td.Name,
				Description: td.Description,
				ParamsSchema: td.ParamsJsonSchema,
			})
		}
	}
	return tools
}

func (tr *ToolRegistry) Execute(ctx context.Context, call llm.ToolCall) (string, error) {
	if tr.registry == nil {
		return "", fmt.Errorf("no plugin registry")
	}
	for _, inst := range tr.registry.All() {
		caps, err := inst.Client.GetCapabilities(ctx, &pb.Empty{})
		if err != nil {
			continue
		}
		for _, td := range caps.Tools {
			if td.Name == call.Name {
				if inst.Manifest.RiskLevel == "high" {
					return "", fmt.Errorf("CONFIRM_REQUIRED: action %q requires user confirmation", call.Name)
				}
				params := make(map[string]string)
				json.Unmarshal([]byte(call.Args), &params)
				resp, err := inst.Client.Execute(ctx, &pb.ExecuteRequest{
					Action: call.Name,
					Params: params,
				})
				if err != nil {
					return "", err
				}
				result, _ := json.Marshal(map[string]any{
					"success":  resp.Success,
					"message":  resp.Message,
					"rollback": resp.RollbackInfo,
				})
				return string(result), nil
			}
		}
	}
	return "", fmt.Errorf("tool %q not found", call.Name)
}
