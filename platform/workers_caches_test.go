package platform

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestWorkerInputSendsWhatIsSet(t *testing.T) {
	c, variables := answering(t, `{"data":{"updateWorker":{"name":"mails"}}}`)
	empty, zero := "", 0
	if _, err := c.UpdateWorker(context.Background(), WorkerInput{Name: "mails", Image: "i", CPU: 0.5, MemoryMB: 256}); err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"name": "mails", "image": "i", "cpu": 0.5, "memoryMb": 256.0}; !reflect.DeepEqual((*variables)["input"], want) {
		t.Fatalf("sent %v", (*variables)["input"])
	}
	// An empty value and a delay of 0 are values, not defaults.
	if _, err := c.UpdateWorker(context.Background(), WorkerInput{
		Name: "mails", Image: "i", CPU: 0.5, MemoryMB: 256, Env: []WorkerEnv{{Name: "A", Value: &empty}, {Name: "B", SecretName: "s", SecretKey: "k"}},
		HealthCheck: &WorkerHealthCheckInput{Command: []string{"/ok"}, StartDelaySeconds: &zero},
	}); err != nil {
		t.Fatal(err)
	}
	input, _ := (*variables)["input"].(map[string]any)
	if want := []any{map[string]any{"name": "A", "value": ""}, map[string]any{"name": "B", "secretName": "s", "secretKey": "k"}}; !reflect.DeepEqual(input["env"], want) {
		t.Fatalf("sent %v", input["env"])
	}
	if want := map[string]any{"command": []any{"/ok"}, "startDelaySeconds": 0.0}; !reflect.DeepEqual(input["healthCheck"], want) {
		t.Fatalf("sent %v", input["healthCheck"])
	}
}

func TestWorkerIsReadWithItsProblems(t *testing.T) {
	c, _ := answering(t, `{"data":{"worker":{"name":"mails","status":"FAILING","replicas":2,"healthCheck":null,"createdAt":null,
		"env":[{"name":"A","value":"","secretName":null,"secretKey":null},{"name":"B","value":null,"secretName":"s","secretKey":"k"}],
		"problems":[{"reason":"CRASH_LOOP","message":"It ends.","exitCode":1,"replicas":2}]}}}`)
	w, err := c.GetWorker(context.Background(), "mails")
	if err != nil {
		t.Fatal(err)
	}
	if w.Env[0].Value == nil || *w.Env[0].Value != "" || w.Env[1].Value != nil || w.Env[1].SecretKey != "k" || w.HealthCheck != nil {
		t.Fatalf("%+v", w)
	}
	if p := w.Problems[0]; p.Reason != "CRASH_LOOP" || *p.ExitCode != 1 || p.Replicas != 2 {
		t.Fatalf("%+v", p)
	}
}

func TestCacheUpdateLeavesOutWhatStays(t *testing.T) {
	c, variables := answering(t, `{"data":{"updateCache":{"name":"sessions","diskGb":null}}}`)
	cache, err := c.UpdateCache(context.Background(), CacheUpdate{Name: "sessions", MemoryMB: 512})
	if err != nil || cache.DiskGB != nil {
		t.Fatalf("%+v, %v", cache, err)
	}
	if want := map[string]any{"name": "sessions", "memoryMb": 512.0}; !reflect.DeepEqual((*variables)["input"], want) {
		t.Fatalf("sent %v", (*variables)["input"])
	}
}

func TestWaitCacheReady(t *testing.T) {
	for status, want := range map[string]string{CacheReady: "", CacheIncomplete: "did not finish", CacheStarting: "still PENDING", CacheOutOfMemory: "still PENDING"} {
		c, _ := answering(t, `{"data":{"cache":{"name":"sessions","status":"`+status+`","statusMessage":"The creation did not finish"}}}`)
		cache, err := c.WaitCacheReady(context.Background(), "sessions", WaitOptions{Interval: time.Millisecond, Timeout: 5 * time.Millisecond})
		if cache == nil || (err == nil) != (want == "") || (err != nil && !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %+v, %v", status, cache, err)
		}
	}
}

func TestWorkerPausedIsSentOnlyWhenSaid(t *testing.T) {
	yes, no := true, false
	for want, paused := range map[string]*bool{"<nil>": nil, "true": &yes, "false": &no} {
		c, variables := answering(t, `{"data":{"updateWorker":{"name":"mails"}}}`)
		if _, err := c.UpdateWorker(context.Background(), WorkerInput{Name: "mails", Paused: paused}); err != nil {
			t.Fatal(err)
		}
		input, _ := (*variables)["input"].(map[string]any)
		if got := fmt.Sprint(input["paused"]); got != want {
			t.Errorf("sent %s, want %s", got, want)
		}
	}
}

func TestLeftoversOfACacheCanBeRetried(t *testing.T) {
	for extensions, want := range map[string]bool{
		`{"code":"CONFLICT","retryable":true}`:  true,
		`{"code":"CONFLICT","retryable":false}`: false,
		`{"code":"CONFLICT"}`:                   false,
	} {
		c, _ := answering(t, `{"errors":[{"message":"m","extensions":`+extensions+`}]}`)
		_, err := c.CreateCache(context.Background(), CacheInput{Name: "sessions"})
		if !HasCode(err, CodeConflict) || IsRetryable(err) != want {
			t.Errorf("%s: %v, retryable %v", extensions, err, IsRetryable(err))
		}
	}
	if IsRetryable(nil) || IsRetryable(errors.New("x")) {
		t.Error("not an answer of the API")
	}
}
