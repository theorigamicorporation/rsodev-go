package platform

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestAIModelsCarryWhoProvidesThem(t *testing.T) {
	g := newGateway(t)
	managed := map[string]any{
		"name": "atlas-large", "size": 0, "status": "READY", "loaded": true, "managed": true,
		"description": "A large general model", "modifiedAt": nil, "details": nil, "capabilities": []string{"completion", "tools"},
	}
	own := map[string]any{
		"name": "qwen3:8b", "size": 5.2e9, "status": "READY", "loaded": false, "managed": false,
		"description": nil, "modifiedAt": "2026-11-02T10:00:00.000Z",
		"details":      map[string]any{"family": "qwen3", "parameterSize": "8.2B", "quantizationLevel": "Q4_K_M", "format": "gguf"},
		"capabilities": []string{"completion"},
	}
	g.handle = func(query string, v map[string]any) (any, string, string) {
		switch {
		case strings.Contains(query, "{ aiModels {"):
			return map[string]any{"aiModels": map[string]any{"items": []map[string]any{managed, own}}}, "", ""
		case strings.Contains(query, "aiModel("):
			if v["name"] == "qwen3:8b" {
				return map[string]any{"aiModel": own}, "", ""
			}
			return map[string]any{"aiModel": nil}, "", ""
		}
		t.Errorf("unexpected query %s", query)
		return nil, "", ""
	}
	c := g.client()
	ctx := context.Background()
	models, err := c.ListAIModels(ctx)
	if err != nil || len(models) != 2 {
		t.Fatalf("list: %+v %v", models, err)
	}
	if m := models[0]; !m.Managed || !m.Loaded || m.Description != "A large general model" || m.Details != nil || m.ModifiedAt != nil {
		t.Errorf("a model of the platform: %+v", m)
	}
	if m := models[1]; m.Managed || m.Description != "" || m.Size != 5.2e9 || m.Details == nil || m.Details.ParameterSize != "8.2B" || m.Details.QuantizationLevel != "Q4_K_M" {
		t.Errorf("a model of the tenant: %+v", m)
	}
	one, err := c.GetAIModel(ctx, "qwen3:8b")
	if err != nil || one.Name != "qwen3:8b" || one.Details.Family != "qwen3" {
		t.Fatalf("get: %+v %v", one, err)
	}
	if _, err := c.GetAIModel(ctx, "other"); !IsNotFound(err) {
		t.Fatalf("a model that does not exist: %v", err)
	}
}

func TestAIAPIKeyLifecycle(t *testing.T) {
	g := newGateway(t)
	expires := "2027-06-30T00:00:00.000Z"
	key := map[string]any{
		"id": "k3y1d0000001", "name": "ci", "preview": "rso_ai_k3y1d0000001", "models": []string{"qwen3"},
		"createdBy": "ana", "createdAt": "2026-12-11T09:00:00.000Z", "expiresAt": expires, "lastUsedAt": nil,
	}
	revoked := false
	g.handle = func(query string, v map[string]any) (any, string, string) {
		switch {
		case strings.Contains(query, "createAiApiKey("):
			input := v["input"].(map[string]any)
			models, _ := input["models"].([]any)
			if input["name"] != "ci" || len(models) != 1 || models[0] != "qwen3" || input["expiresAt"] != "2027-06-30T00:00:00Z" {
				t.Errorf("input = %v", input)
			}
			return map[string]any{"createAiApiKey": map[string]any{"secret": "rso_ai_k3y1d0000001_secret", "apiKey": key}}, "", ""
		case strings.Contains(query, "{ aiApiKeys {"):
			if revoked {
				return map[string]any{"aiApiKeys": []map[string]any{}}, "", ""
			}
			return map[string]any{"aiApiKeys": []map[string]any{key}}, "", ""
		case strings.Contains(query, "revokeAiApiKey("):
			if revoked || v["id"] != "k3y1d0000001" {
				return nil, "NOT_FOUND", "API key not found"
			}
			revoked = true
			return map[string]any{"revokeAiApiKey": true}, "", ""
		}
		t.Errorf("unexpected query %s", query)
		return nil, "", ""
	}
	c := g.client()
	ctx := context.Background()
	created, err := c.CreateAIAPIKey(ctx, AIAPIKeyInput{
		Name: "ci", Models: []string{"qwen3"}, ExpiresAt: time.Date(2027, 6, 30, 2, 0, 0, 0, time.FixedZone("", 2*3600)),
	})
	if err != nil || created.Secret != "rso_ai_k3y1d0000001_secret" || created.APIKey.ID != "k3y1d0000001" {
		t.Fatalf("create: %+v %v", created, err)
	}
	if k := created.APIKey; k.ExpiresAt == nil || *k.ExpiresAt != expires || k.LastUsedAt != nil || k.CreatedBy != "ana" {
		t.Errorf("created key: %+v", k)
	}
	found, err := c.FindAIAPIKey(ctx, "k3y1d0000001")
	if err != nil || found == nil || found.Name != "ci" || found.Preview != "rso_ai_k3y1d0000001" || len(found.Models) != 1 {
		t.Fatalf("find: %+v %v", found, err)
	}
	if err := c.RevokeAIAPIKey(ctx, "k3y1d0000001"); err != nil {
		t.Fatal(err)
	}
	if gone, err := c.FindAIAPIKey(ctx, "k3y1d0000001"); err != nil || gone != nil {
		t.Fatalf("a revoked key: %+v %v", gone, err)
	}
	if err := c.RevokeAIAPIKey(ctx, "k3y1d0000001"); !IsNotFound(err) {
		t.Fatalf("revoking twice: %v", err)
	}
}

func TestAIAPIKeyInputOnlySendsWhatIsSet(t *testing.T) {
	g := newGateway(t)
	var seen map[string]any
	g.handle = func(_ string, v map[string]any) (any, string, string) {
		seen = v["input"].(map[string]any)
		return map[string]any{"createAiApiKey": map[string]any{"secret": "s", "apiKey": map[string]any{"id": "a", "name": "all", "models": []string{}}}}, "", ""
	}
	created, err := g.client().CreateAIAPIKey(context.Background(), AIAPIKeyInput{Name: "all"})
	if err != nil || created.APIKey.ExpiresAt != nil || len(created.APIKey.Models) != 0 {
		t.Fatalf("create: %+v %v", created, err)
	}
	if len(seen) != 1 || seen["name"] != "all" {
		t.Errorf("a key without a limit sent %v", seen)
	}
}
