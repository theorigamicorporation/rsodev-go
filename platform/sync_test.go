package platform

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// recording makes the gateway answer every call with data and hands back the
// variables of the last call, as they went over the wire.
func recording(t *testing.T, data map[string]any) (*Client, *map[string]any) {
	t.Helper()
	g := newGateway(t)
	last := map[string]any{}
	g.handle = func(_ string, v map[string]any) (any, string, string) {
		last = v
		return data, "", ""
	}
	return g.client(), &last
}

func wire(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestTokenLimitOfAKey(t *testing.T) {
	key := map[string]any{"id": "k", "name": "ci", "models": []string{}, "monthlyTokenLimit": 2000, "tokensThisMonth": nil}
	c, sent := recording(t, map[string]any{"setAiApiKeyTokenLimit": key, "setAiModelTokenLimit": []any{}})
	ctx := context.Background()
	got, err := c.SetAIAPIKeyTokenLimit(ctx, "k", 2000)
	if err != nil || got.MonthlyTokenLimit == nil || *got.MonthlyTokenLimit != 2000 || got.TokensThisMonth != nil {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := c.SetAIAPIKeyTokenLimit(ctx, "k", 0); err != nil || (*sent)["limit"] != nil {
		t.Fatalf("no limit is sent as null: %v %v", *sent, err)
	}
	// A mistake is the platform's to refuse: it does not take the limit away.
	if _, err := c.SetAIAPIKeyTokenLimit(ctx, "k", -5); err != nil || (*sent)["limit"] != float64(-5) {
		t.Fatalf("a negative limit: %v %v", *sent, err)
	}
	// Zero switches a model off; taking the limit away is another call.
	if _, err := c.SetAIModelTokenLimit(ctx, "qwen3", 0); err != nil || (*sent)["limit"] != float64(0) {
		t.Fatalf("zero: %v %v", *sent, err)
	}
	if _, err := c.RemoveAIModelTokenLimit(ctx, "qwen3"); err != nil || (*sent)["limit"] != nil {
		t.Fatalf("removed: %v %v", *sent, err)
	}
}

func TestALimitedStorageKeyNamesItsBuckets(t *testing.T) {
	c, sent := recording(t, map[string]any{
		"createObjectStorageKey": map[string]any{"name": "ci", "scope": []any{map[string]any{"name": "assets", "access": "READ"}}},
		"objectStorageKeys":      []any{map[string]any{"name": "all", "scope": nil}, map[string]any{"name": "none", "scope": []any{}}},
	})
	ctx := context.Background()
	// An empty list would make a key of every bucket.
	if _, err := c.CreateScopedStorageKey(ctx, "ci", nil); err == nil || len(*sent) != 0 {
		t.Fatalf("a key without buckets was asked for: %v %v", *sent, err)
	}
	key, err := c.CreateScopedStorageKey(ctx, "ci", []BucketGrant{{Name: "assets", Access: BucketRead}})
	if err != nil || len(key.Scope) != 1 || key.Scope[0] != (BucketGrant{"assets", "READ"}) {
		t.Fatalf("%+v %v", key, err)
	}
	keys, err := c.ListStorageKeys(ctx)
	if err != nil || keys[0].Scope != nil || keys[1].Scope == nil {
		t.Fatalf("a key of every bucket and one of none look the same: %+v %v", keys, err)
	}
}

func TestBucketAccessOfWorkloads(t *testing.T) {
	c, sent := recording(t, map[string]any{"access": map[string]any{"enabled": true, "buckets": []any{}, "image": "registry.example.com/w@sha256:1"}})
	ctx := context.Background()
	for _, workload := range []Workload{WorkloadApp, WorkloadWorker, WorkloadScheduledJob} {
		access, err := c.SetBucketAccess(ctx, workload, "w", nil)
		if err != nil || !access.Enabled || wire(t, *sent) != `{"buckets":[],"name":"w"}` {
			t.Fatalf("%s: %+v %v %v", workload, access, *sent, err)
		}
	}
	if _, err := c.GetBucketAccess(ctx, "instance", "w"); err == nil {
		t.Fatal("an unknown kind of workload was accepted")
	}
}

func TestAnAppUpdateSaysOnlyWhatItChanges(t *testing.T) {
	for input, want := range map[*AppContainer]string{
		{Image: "i"}: `{"image":"i"}`,
		{Image: "i", Command: []string{}, LivenessProbe: &Probe{Type: ProbeNone}}: `{"image":"i","command":[],"livenessProbe":{"type":"NONE"}}`,
	} {
		if got := wire(t, input); got != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}
	if got := wire(t, AppInput{Name: "a"}); strings.Contains(got, "visibility") {
		t.Errorf("an update that says nothing of the visibility changes it: %s", got)
	}
}

func TestTrafficOfAnApp(t *testing.T) {
	c, sent := recording(t, map[string]any{"setAppTraffic": map[string]any{"name": "web", "visibility": "PRIVATE",
		"traffic": []any{map[string]any{"revisionName": "web-1", "percent": 90}, map[string]any{"revisionName": nil, "percent": 10}}}})
	app, err := c.SetAppTraffic(context.Background(), "web", []AppTraffic{{Revision: "web-1", Percent: 90}, {Percent: 10}})
	if err != nil || app.Visibility != AppPrivate || app.Traffic[1] != (AppTraffic{Percent: 10}) {
		t.Fatalf("%+v %v", app, err)
	}
	if got := wire(t, (*sent)["traffic"]); got != `[{"percent":90,"revisionName":"web-1"},{"percent":10,"revisionName":null}]` {
		t.Error(got)
	}
}

func TestChannelsOfAnAlertRule(t *testing.T) {
	if got := wire(t, MetricAlertRuleInput{}); strings.Contains(got, "channelIds") {
		t.Errorf("nil has to keep the channels: %s", got)
	}
	if got := wire(t, MetricAlertRuleInput{ChannelIDs: []string{}}); !strings.Contains(got, `"channelIds":[]`) {
		t.Errorf("an empty list has to remove them: %s", got)
	}
}

func TestBucketRetentionAndRules(t *testing.T) {
	c, sent := recording(t, map[string]any{"settings": map[string]any{"name": "a", "versioning": "ENABLED", "objectLock": map[string]any{"defaultRetentionDays": nil}}})
	ctx := context.Background()
	settings, err := c.SetBucketDefaultRetention(ctx, "a", 0)
	if err != nil || settings.ObjectLock == nil || settings.ObjectLock.DefaultRetentionDays != nil || (*sent)["days"] != nil {
		t.Fatalf("%+v %v %v", settings, *sent, err)
	}
	if _, err := c.SetBucketLifecycleRules(ctx, "a", nil); err != nil || wire(t, (*sent)["rules"]) != "[]" {
		t.Fatalf("no rules are an empty list: %v %v", *sent, err)
	}
}

func TestWaitForAMarketplaceInstance(t *testing.T) {
	g := newGateway(t)
	states := []string{MarketplaceProvisioning, MarketplaceActive}
	g.handle = func(string, map[string]any) (any, string, string) {
		state := states[0]
		if len(states) > 1 {
			states = states[1:]
		}
		return map[string]any{"instance": map[string]any{"id": "abcdefgh", "state": state, "statusMessage": "The install did not finish"}}, "", ""
	}
	o := WaitOptions{Interval: time.Millisecond, Timeout: time.Second}
	instance, err := g.client().WaitMarketplaceInstanceReady(context.Background(), "abcdefgh", o)
	if err != nil || instance.State != MarketplaceActive {
		t.Fatalf("%+v %v", instance, err)
	}
	states = []string{MarketplaceFailed}
	if _, err := g.client().WaitMarketplaceInstanceReady(context.Background(), "abcdefgh", o); err == nil || !strings.Contains(err.Error(), "did not finish") {
		t.Fatalf("a failed install has to end the wait with its reason: %v", err)
	}
}
