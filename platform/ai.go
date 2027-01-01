package platform

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// AIModel is a model the platform can run inference on.
type AIModel struct {
	Name string `json:"name"`
	// Size is in bytes; zero when the platform does not publish it.
	Size   float64 `json:"size"`
	Status string  `json:"status"`
	// Loaded says whether the model answers at once. A request for a model
	// that is not loaded waits for it.
	Loaded bool `json:"loaded"`
	// Managed marks a model the platform provides and keeps: it is always
	// available and cannot be added or removed by a tenant.
	Managed      bool            `json:"managed"`
	Description  string          `json:"description"`
	ModifiedAt   *string         `json:"modifiedAt"`
	Details      *AIModelDetails `json:"details"`
	Capabilities []string        `json:"capabilities"`
}

// AIModelDetails describes the build of a model, where the platform knows it.
type AIModelDetails struct {
	Family            string `json:"family"`
	ParameterSize     string `json:"parameterSize"`
	QuantizationLevel string `json:"quantizationLevel"`
	Format            string `json:"format"`
}

const aiModelFields = `name size status loaded managed description modifiedAt details { family parameterSize quantizationLevel format } capabilities`

// ListAIModels lists the models available for inference.
func (c *Client) ListAIModels(ctx context.Context) ([]AIModel, error) {
	var out struct {
		Models struct {
			Items []AIModel `json:"items"`
		} `json:"aiModels"`
	}
	err := c.Do(ctx, `query { aiModels { items { `+aiModelFields+` } } }`, nil, &out)
	return out.Models.Items, err
}

// GetAIModel returns one model by its name, such as "qwen3:8b".
func (c *Client) GetAIModel(ctx context.Context, name string) (*AIModel, error) {
	var out struct {
		Model *AIModel `json:"aiModel"`
	}
	if err := c.Do(ctx, `query($name: String!) { aiModel(name: $name) { `+aiModelFields+` } }`, map[string]any{"name": name}, &out); err != nil {
		return nil, err
	}
	if out.Model == nil {
		return nil, notFound("AI model", name)
	}
	return out.Model, nil
}

// AIAPIKey is a static key for the inference routes. A client sends it as
// "Authorization: Bearer <key>" (the api_key of a client library for the
// chat completions format) or as "x-api-key". It belongs to the tenant,
// works for inference only, and its usage is metered under its name.
type AIAPIKey struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Preview is the start of the key, to tell keys apart. It is not a secret.
	Preview string `json:"preview"`
	// Models are the models the key may use; empty means every model. An
	// entry with a tag is that model, one without is every tag of it.
	Models     []string `json:"models"`
	CreatedBy  string   `json:"createdBy"`
	CreatedAt  string   `json:"createdAt"`
	ExpiresAt  *string  `json:"expiresAt"`
	LastUsedAt *string  `json:"lastUsedAt"`
	// MonthlyTokenLimit is how many tokens the key may use in a calendar
	// month (UTC); nil for no limit of its own. The tenant's aiTokens quota
	// holds either way.
	MonthlyTokenLimit *float64 `json:"monthlyTokenLimit"`
	// TokensThisMonth is what was used under the key's name this month; nil
	// when it cannot be read.
	TokensThisMonth *float64 `json:"tokensThisMonth"`
}

// AIAPIKeySecret is a new key with its secret, which the platform shows
// once and does not store.
type AIAPIKeySecret struct {
	APIKey AIAPIKey `json:"apiKey"`
	Secret string   `json:"secret"`
}

// AIAPIKeyInput describes a key to create.
type AIAPIKeyInput struct {
	// Name is unique among the tenant's keys: lower-case letters, digits
	// and dashes, at most 63 characters.
	Name string
	// Models restricts the key to these models; empty means every model.
	Models []string
	// ExpiresAt is when the key stops working; the zero time means never.
	ExpiresAt time.Time
	// MonthlyTokenLimit is how many tokens the key may use in a calendar
	// month; zero means no limit.
	MonthlyTokenLimit float64
}

const aiAPIKeyFields = `id name preview models createdBy createdAt expiresAt lastUsedAt monthlyTokenLimit tokensThisMonth`

// ListAIAPIKeys lists the tenant's inference keys. A revoked key is not
// listed.
func (c *Client) ListAIAPIKeys(ctx context.Context) ([]AIAPIKey, error) {
	var out struct {
		Keys []AIAPIKey `json:"aiApiKeys"`
	}
	err := c.Do(ctx, `query { aiApiKeys { `+aiAPIKeyFields+` } }`, nil, &out)
	return out.Keys, err
}

// FindAIAPIKey looks a key up in the list by its id: nil without an error
// when the tenant has no such key, or when it was revoked.
func (c *Client) FindAIAPIKey(ctx context.Context, id string) (*AIAPIKey, error) {
	keys, err := c.ListAIAPIKeys(ctx)
	if err != nil {
		return nil, err
	}
	for i := range keys {
		if keys[i].ID == id {
			return &keys[i], nil
		}
	}
	return nil, nil
}

// CreateAIAPIKey creates an inference key. The secret is in the answer and
// cannot be read again. Of a key only its token limit can be changed
// afterwards (SetAIAPIKeyTokenLimit): revoke it and create another for the
// rest.
func (c *Client) CreateAIAPIKey(ctx context.Context, in AIAPIKeyInput) (*AIAPIKeySecret, error) {
	input := map[string]any{"name": in.Name}
	if len(in.Models) > 0 {
		input["models"] = in.Models
	}
	if !in.ExpiresAt.IsZero() {
		input["expiresAt"] = in.ExpiresAt.UTC().Format(time.RFC3339)
	}
	if in.MonthlyTokenLimit != 0 { // the platform refuses a negative one
		input["monthlyTokenLimit"] = in.MonthlyTokenLimit
	}
	var out struct {
		Created AIAPIKeySecret `json:"createAiApiKey"`
	}
	if err := c.Do(ctx, `mutation($input: CreateAiApiKeyInput!) { createAiApiKey(input: $input) { secret apiKey { `+aiAPIKeyFields+` } } }`,
		map[string]any{"input": input}, &out); err != nil {
		return nil, err
	}
	return &out.Created, nil
}

// SetAIAPIKeyTokenLimit changes how many tokens a key may use in a calendar
// month; zero takes the limit away. The key itself stays the same.
func (c *Client) SetAIAPIKeyTokenLimit(ctx context.Context, id string, limit float64) (*AIAPIKey, error) {
	variables := map[string]any{"id": id, "limit": nil}
	if limit != 0 { // the platform refuses a negative one
		variables["limit"] = limit
	}
	var out struct {
		Key AIAPIKey `json:"setAiApiKeyTokenLimit"`
	}
	if err := c.Do(ctx, `mutation($id: ID!, $limit: Float) { setAiApiKeyTokenLimit(id: $id, monthlyTokenLimit: $limit) { `+aiAPIKeyFields+` } }`, variables, &out); err != nil {
		return nil, err
	}
	return &out.Key, nil
}

// AIModelTokenLimit is a limit the tenant set for one model, in tokens of a
// calendar month (UTC), beneath its aiTokens quota.
type AIModelTokenLimit struct {
	// Model is the name the model is metered under: "qwen3" is "qwen3:latest".
	Model string  `json:"model"`
	Limit float64 `json:"limit"`
	// Used is this month's tokens of the model.
	Used float64 `json:"used"`
}

// ListAIModelTokenLimits lists the models the tenant set a limit for.
func (c *Client) ListAIModelTokenLimits(ctx context.Context) ([]AIModelTokenLimit, error) {
	var out struct {
		Limits []AIModelTokenLimit `json:"aiModelTokenLimits"`
	}
	err := c.Do(ctx, `query { aiModelTokenLimits { model limit used } }`, nil, &out)
	return out.Limits, err
}

// SetAIModelTokenLimit limits the tokens the tenant may use of one model in a
// calendar month; zero switches the model off for the tenant. It returns the
// limits there are then.
func (c *Client) SetAIModelTokenLimit(ctx context.Context, model string, limit float64) ([]AIModelTokenLimit, error) {
	return c.setAIModelTokenLimit(ctx, model, limit)
}

// RemoveAIModelTokenLimit takes the limit of a model away. It succeeds when
// there was none.
func (c *Client) RemoveAIModelTokenLimit(ctx context.Context, model string) ([]AIModelTokenLimit, error) {
	return c.setAIModelTokenLimit(ctx, model, nil)
}

func (c *Client) setAIModelTokenLimit(ctx context.Context, model string, limit any) ([]AIModelTokenLimit, error) {
	var out struct {
		Limits []AIModelTokenLimit `json:"setAiModelTokenLimit"`
	}
	err := c.Do(ctx, `mutation($model: String!, $limit: Float) { setAiModelTokenLimit(model: $model, limit: $limit) { model limit used } }`, map[string]any{"model": model, "limit": limit}, &out)
	return out.Limits, err
}

// RevokeAIAPIKey revokes a key by its id: it stops working at once and its
// name is free again. Revoking a key that is already gone is a not-found
// error.
func (c *Client) RevokeAIAPIKey(ctx context.Context, id string) error {
	return c.Do(ctx, `mutation($id: ID!) { revokeAiApiKey(id: $id) }`, map[string]any{"id": id}, nil)
}

// ChatMessage is one turn of a conversation.
type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatUsage is the token count of one completion; it is what the tenant is
// metered for.
type ChatUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
}

// Chat asks a model for a completion and calls onText with each piece of
// the answer as it arrives. A request may wait its turn; the wait is silent.
// The route follows the widely used chat completions format, so existing
// client libraries work against it as well.
func (c *Client) Chat(ctx context.Context, model string, messages []ChatMessage, onText func(string)) (*ChatUsage, error) {
	payload, err := json.Marshal(map[string]any{"model": model, "messages": messages, "stream": true})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL()+"/ai/v1/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if err := c.authorize(ctx, req); err != nil {
		return nil, err
	}
	// A completion can outlast the default request timeout.
	streaming := *c.cfg.httpClient
	streaming.Timeout = 0
	resp, err := streaming.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return nil, restError(resp.StatusCode, body)
	}

	var usage *ChatUsage
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		// Comment lines keep the connection alive while the request waits.
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *ChatUsage `json:"usage"`
			Error *struct {
				Message string `json:"message"`
				Code    string `json:"code"`
			} `json:"error"`
		}
		if json.Unmarshal([]byte(data), &chunk) != nil {
			continue
		}
		if chunk.Error != nil {
			return usage, &Error{StatusCode: http.StatusBadGateway, Message: chunk.Error.Message, code: chunk.Error.Code}
		}
		for _, choice := range chunk.Choices {
			if choice.Delta.Content != "" && onText != nil {
				onText(choice.Delta.Content)
			}
		}
		if chunk.Usage != nil {
			usage = chunk.Usage
		}
	}
	return usage, scanner.Err()
}

// restError turns the JSON error body of a REST route into an Error. The
// routes answer {"error": "text"} or {"error": {"message", "code"}}.
func restError(status int, body []byte) error {
	e := &Error{StatusCode: status}
	var parsed struct {
		Error json.RawMessage `json:"error"`
		Code  string          `json:"code"`
	}
	if json.Unmarshal(body, &parsed) == nil && len(parsed.Error) > 0 {
		var text string
		var object struct {
			Message string `json:"message"`
			Code    string `json:"code"`
		}
		switch {
		case json.Unmarshal(parsed.Error, &text) == nil:
			e.Message, e.code = text, parsed.Code
		case json.Unmarshal(parsed.Error, &object) == nil:
			e.Message, e.code = object.Message, object.Code
		}
	}
	if e.Message == "" {
		e.Message = "the API answered " + http.StatusText(status) + ": " + truncate(string(body), 200)
	}
	return e
}
