package platform

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// tenantGateway answers the organisation operations and records, for each,
// the tenant header and the token it came with.
type tenantGateway struct {
	*httptest.Server
	mu      sync.Mutex
	calls   []tenantCall
	answer  func(call tenantCall) (data any, extensions map[string]any, message string)
	signIns int
}

type tenantCall struct {
	Query     string
	Variables map[string]any
	Tenant    string
	HasTenant bool
	Token     string
}

func newTenantGateway(t *testing.T) *tenantGateway {
	t.Helper()
	g := &tenantGateway{}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			g.mu.Lock()
			g.signIns++
			n := g.signIns
			g.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "token-" + string(rune('0'+n)), "expires_in": 3600})
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var req struct {
			Query     string         `json:"query"`
			Variables map[string]any `json:"variables"`
		}
		_ = json.Unmarshal(raw, &req)
		_, has := r.Header["X-Tenant"]
		call := tenantCall{Query: req.Query, Variables: req.Variables, Tenant: r.Header.Get("X-Tenant"), HasTenant: has,
			Token: strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")}
		g.mu.Lock()
		g.calls = append(g.calls, call)
		g.mu.Unlock()
		data, extensions, message := g.answer(call)
		if extensions != nil {
			_ = json.NewEncoder(w).Encode(map[string]any{"data": nil, "errors": []map[string]any{{"message": message, "extensions": extensions}}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	t.Cleanup(g.Close)
	return g
}

func (g *tenantGateway) serviceAccount(t *testing.T, opts ...Option) *Client {
	t.Helper()
	c, err := New(append([]Option{WithServiceAccount("ci", "secret"), WithEndpoint(g.URL + "/graphql"), WithTokenURL(g.URL + "/token"), WithClientID("cid")}, opts...)...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func status(state TenantState, selectable bool, message string) map[string]any {
	return map[string]any{"tenantStatus": map[string]any{
		"id": "t-1", "name": "Acme", "region": RegionBGCentral1, "state": state, "ready": state == TenantReady,
		"message": message, "selectable": selectable,
		"parts": []map[string]any{{"part": "NETWORK", "state": "READY", "detail": "Network abcdefgh", "error": nil}},
	}}
}

func TestCreateTenantWorksWithoutATenantAndRenewsTheToken(t *testing.T) {
	g := newTenantGateway(t)
	g.answer = func(call tenantCall) (any, map[string]any, string) {
		input := call.Variables["input"].(map[string]any)
		if input["name"] != "Acme" || input["region"] != RegionEUWest1 {
			t.Errorf("input = %v", input)
		}
		return map[string]any{"createTenant": map[string]any{"id": "t-1", "name": "Acme", "region": RegionEUWest1, "myRoles": []string{"ADMIN"}}}, nil, ""
	}
	// Scoped to another organisation: the creation still names none.
	c := g.serviceAccount(t, WithTenant("other"))
	tenant, err := c.CreateTenant(context.Background(), "Acme", RegionEUWest1)
	if err != nil || tenant.ID != "t-1" || tenant.Roles[0] != "ADMIN" {
		t.Fatalf("%+v, %v", tenant, err)
	}
	if g.calls[0].HasTenant {
		t.Errorf("X-Tenant %q was sent with the creation", g.calls[0].Tenant)
	}
	if g.signIns != 2 {
		t.Fatalf("the token was not renewed after the organisation was created: %d sign-ins", g.signIns)
	}
	if token, _ := c.Token(context.Background()); token != "token-2" {
		t.Errorf("token %q is the one from before the organisation existed", token)
	}
}

func TestCreateTenantLeavesTheRegionToThePlatform(t *testing.T) {
	g := newTenantGateway(t)
	g.answer = func(call tenantCall) (any, map[string]any, string) {
		if _, set := call.Variables["input"].(map[string]any)["region"]; set {
			t.Error("an empty region was sent")
		}
		return map[string]any{"createTenant": map[string]any{"id": "t-1", "name": "Acme", "region": RegionBGCentral1}}, nil, ""
	}
	// A ready token cannot be renewed, and that does not fail the call.
	c, err := New(WithAccessToken("token"), WithEndpoint(g.URL+"/graphql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateTenant(context.Background(), "Acme", ""); err != nil {
		t.Fatal(err)
	}
	if err := c.RenewToken(context.Background()); !errors.Is(err, ErrTokenNotRenewable) {
		t.Errorf("RenewToken on a ready token: %v", err)
	}
}

func TestWaitForTenant(t *testing.T) {
	g := newTenantGateway(t)
	polls := 0
	g.answer = func(call tenantCall) (any, map[string]any, string) {
		if call.Variables["id"] != "t-1" {
			t.Errorf("variables = %v", call.Variables)
		}
		polls++
		if polls < 3 {
			return status(TenantSettingUp, false, "Being set up: NETWORK"), nil, ""
		}
		// Ready; selectable only for a token issued after the organisation was created.
		return status(TenantReady, call.Token != "token-1", ""), nil, ""
	}
	c := g.serviceAccount(t)
	got, err := c.WaitForTenant(context.Background(), "t-1", WaitOptions{Interval: time.Millisecond})
	if err != nil || !got.Ready || got.State != TenantReady || got.Name != "Acme" || got.Parts[0].Part != "NETWORK" {
		t.Fatalf("%+v, %v", got, err)
	}
	if !got.Selectable || g.signIns != 2 {
		t.Fatalf("selectable=%v after %d sign-ins: the token should have been renewed once", got.Selectable, g.signIns)
	}
	for _, call := range g.calls {
		if call.HasTenant {
			t.Errorf("X-Tenant %q was sent with the status question", call.Tenant)
		}
	}
}

func TestWaitForTenantStopsOnFailureTimeoutAndContext(t *testing.T) {
	g := newTenantGateway(t)
	state, message := TenantFailed, "NETWORK: no free address range"
	g.answer = func(tenantCall) (any, map[string]any, string) { return status(state, true, message), nil, "" }
	c := g.serviceAccount(t)

	_, err := c.WaitForTenant(context.Background(), "t-1", WaitOptions{Interval: time.Millisecond})
	var notReady *TenantNotReadyError
	if !errors.As(err, &notReady) || notReady.Status.State != TenantFailed || !strings.Contains(err.Error(), "no free address range") {
		t.Fatalf("want the failure and its reason, got %v", err)
	}
	state, message = TenantNotSetUp, "Missing and not being set up: NETWORK"
	if _, err := c.WaitForTenant(context.Background(), "t-1", WaitOptions{Interval: time.Millisecond}); !errors.As(err, &notReady) {
		t.Fatalf("want NOT_SET_UP to end the wait, got %v", err)
	}
	state, message = TenantSettingUp, "Being set up: NETWORK"
	last, err := c.WaitForTenant(context.Background(), "t-1", WaitOptions{Interval: time.Millisecond, Timeout: 5 * time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "still SETTING_UP") || last == nil || last.State != TenantSettingUp {
		t.Fatalf("want a timeout with the last status, got %+v, %v", last, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.WaitForTenant(ctx, "t-1", WaitOptions{Interval: time.Hour}); !errors.Is(err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", err)
	}
	g.answer = func(tenantCall) (any, map[string]any, string) {
		return nil, map[string]any{"code": CodeNotFound}, "No such organisation"
	}
	if _, err := c.WaitForTenant(context.Background(), "nope", WaitOptions{}); !IsNotFound(err) {
		t.Fatalf("want not found, got %v", err)
	}
}

func TestDeleteTenantNamesTheOrganisationInTheHeader(t *testing.T) {
	g := newTenantGateway(t)
	refuse := true
	g.answer = func(call tenantCall) (any, map[string]any, string) {
		if strings.Contains(call.Query, "tenantDeletionBlockers") {
			return map[string]any{"tenantDeletionBlockers": []map[string]any{{"kind": "BUCKETS", "count": 1, "names": []string{"assets"}, "message": "1 bucket: assets"}}}, nil, ""
		}
		if call.Variables["id"] != "t-1" || call.Variables["confirm"] != "Acme" {
			t.Errorf("variables = %v", call.Variables)
		}
		if refuse {
			return nil, map[string]any{"code": CodeConflict, "blockers": []map[string]any{
				{"kind": "INSTANCES", "count": 2, "names": []string{"web", "db"}, "message": "2 instances: web, db"},
				{"kind": "BUCKETS", "count": nil, "names": []string{}, "message": "buckets could not be checked"},
			}}, "The organisation still holds resources"
		}
		return map[string]any{"deleteTenant": true}, nil, ""
	}
	// Scoped to another organisation: the deletion still goes out for the one it names.
	c := g.serviceAccount(t, WithTenant("other"))
	err := c.DeleteTenant(context.Background(), "t-1", "Acme")
	if !IsConflict(err) {
		t.Fatalf("want a conflict, got %v", err)
	}
	blockers := TenantBlockers(err)
	if len(blockers) != 2 || blockers[0].Kind != "INSTANCES" || *blockers[0].Count != 2 || blockers[0].Names[1] != "db" || blockers[1].Count != nil {
		t.Fatalf("blockers = %+v", blockers)
	}
	if TenantBlockers(errors.New("other")) != nil {
		t.Error("blockers from an error that carries none")
	}
	refuse = false
	if err := c.DeleteTenant(context.Background(), "t-1", "Acme"); err != nil {
		t.Fatal(err)
	}
	listed, err := c.TenantDeletionBlockers(context.Background(), "t-1")
	if err != nil || len(listed) != 1 || listed[0].Kind != "BUCKETS" {
		t.Fatalf("%+v, %v", listed, err)
	}
	for _, call := range g.calls {
		if call.Tenant != "t-1" {
			t.Errorf("X-Tenant %q, want the organisation being deleted", call.Tenant)
		}
	}
	if c.Tenant() != "other" {
		t.Errorf("the client's own tenant changed to %q", c.Tenant())
	}
	if err := c.DeleteTenant(context.Background(), "", "Acme"); err == nil || len(g.calls) != 3 {
		t.Error("a deletion without an id should be refused before any request")
	}
}

func TestGetAndListTenants(t *testing.T) {
	g := newTenantGateway(t)
	g.answer = func(call tenantCall) (any, map[string]any, string) {
		if strings.Contains(call.Query, "myUser") {
			return map[string]any{"myUser": map[string]any{"id": "1", "username": "ana", "tenants": []map[string]any{
				{"id": "t-1", "name": "Acme", "region": RegionBGCentral1, "myRoles": []string{"ADMIN"}},
			}}}, nil, ""
		}
		return status(TenantReady, true, ""), nil, ""
	}
	c := g.serviceAccount(t)
	tenants, err := c.ListTenants(context.Background())
	if err != nil || len(tenants) != 1 || tenants[0].ID != "t-1" || tenants[0].Roles[0] != "ADMIN" {
		t.Fatalf("%+v, %v", tenants, err)
	}
	tenant, err := c.GetTenant(context.Background(), "t-1")
	if err != nil || tenant.Name != "Acme" || tenant.Region != RegionBGCentral1 {
		t.Fatalf("%+v, %v", tenant, err)
	}
	scoped := c.ForTenant("t-1")
	if scoped.Tenant() != "t-1" || c.Tenant() != "" || scoped.tokens != c.tokens {
		t.Error("ForTenant should scope a copy and share the sign-in")
	}
}

func TestRefreshingSourceRenews(t *testing.T) {
	g := newTenantGateway(t)
	saved := 0
	source := &RefreshingSource{OAuth: OAuth{TokenURL: g.URL + "/token", ClientID: "cid"}.withDefaults(),
		Set: TokenSet{AccessToken: "old", RefreshToken: "refresh", Expiry: time.Now().Add(time.Hour)}, Save: func(TokenSet) error { saved++; return nil }}
	if err := source.Renew(context.Background()); err != nil {
		t.Fatal(err)
	}
	if token, _ := source.Token(context.Background()); token != "token-1" || saved != 1 || source.Set.RefreshToken != "refresh" {
		t.Fatalf("token %q, saved %d times, refresh %q", token, saved, source.Set.RefreshToken)
	}
	if err := (&RefreshingSource{Set: TokenSet{AccessToken: "old"}}).Renew(context.Background()); !errors.Is(err, ErrTokenNotRenewable) {
		t.Fatalf("a session without a refresh token: %v", err)
	}
}

func TestTenantCreationQuotaAndTheLimit(t *testing.T) {
	g := newTenantGateway(t)
	g.answer = func(call tenantCall) (any, map[string]any, string) {
		if strings.Contains(call.Query, "tenantCreationQuota") {
			return map[string]any{"tenantCreationQuota": map[string]any{"limit": 5, "used": 5}}, nil, ""
		}
		return nil, map[string]any{"code": CodeQuotaExceeded, "resource": "organisations", "used": 5, "limit": 5},
			"Quota exceeded for organisations: this account has created 5 that still exist, the limit is 5"
	}
	c := g.serviceAccount(t, WithTenant("other"))
	quota, err := c.TenantCreationQuota(context.Background())
	if err != nil || quota.Limit == nil || *quota.Limit != 5 || quota.Used != 5 {
		t.Fatalf("%+v, %v", quota, err)
	}
	if g.calls[0].HasTenant {
		t.Error("the quota question was sent with a tenant")
	}
	_, err = c.CreateTenant(context.Background(), "Acme", "")
	if !IsQuotaExceeded(err) || !strings.Contains(err.Error(), "the limit is 5") {
		t.Fatalf("want a quota refusal with the limit, got %v", err)
	}
	if g.signIns != 1 {
		t.Errorf("the token was renewed after a refused creation: %d sign-ins", g.signIns)
	}
}

func TestDeleteTenantWaitsForADeletionThatOutlastsTheRequest(t *testing.T) {
	g := newTenantGateway(t)
	defer func(wait, poll time.Duration) { tenantDeleteWait, tenantDeletePoll = wait, poll }(tenantDeleteWait, tenantDeletePoll)
	tenantDeleteWait, tenantDeletePoll = 2*time.Second, 10*time.Millisecond

	var mu sync.Mutex
	gone := false
	g.answer = func(call tenantCall) (any, map[string]any, string) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.Contains(call.Query, "deleteTenant"):
			// Another deletion is running: a conflict without blockers.
			return nil, map[string]any{"code": CodeConflict}, "This organisation is already being deleted"
		case strings.Contains(call.Query, "tenantStatus"):
			if gone {
				return nil, map[string]any{"code": "NOT_FOUND"}, "No such organisation"
			}
			gone = true
			return status(TenantReady, true, ""), nil, ""
		}
		return nil, nil, ""
	}
	if err := g.serviceAccount(t).DeleteTenant(context.Background(), "t-1", "Acme"); err != nil {
		t.Fatalf("want the wait to end in success, got %v", err)
	}
}

func TestDeleteTenantWaitsAfterARequestTimeout(t *testing.T) {
	g := newTenantGateway(t)
	defer func(wait, poll time.Duration) { tenantDeleteWait, tenantDeletePoll = wait, poll }(tenantDeleteWait, tenantDeletePoll)
	tenantDeleteWait, tenantDeletePoll = 2*time.Second, 10*time.Millisecond
	g.answer = func(call tenantCall) (any, map[string]any, string) {
		if strings.Contains(call.Query, "deleteTenant") {
			time.Sleep(200 * time.Millisecond)
			return map[string]any{"deleteTenant": true}, nil, ""
		}
		return nil, map[string]any{"code": "NOT_FOUND"}, "No such organisation"
	}
	c := g.serviceAccount(t, WithHTTPClient(&http.Client{Timeout: 50 * time.Millisecond}))
	if err := c.DeleteTenant(context.Background(), "t-1", "Acme"); err != nil {
		t.Fatalf("want the timeout followed by a successful wait, got %v", err)
	}
}

func TestDeleteTenantGivesUpWaitingWithTheOriginalError(t *testing.T) {
	g := newTenantGateway(t)
	defer func(wait, poll time.Duration) { tenantDeleteWait, tenantDeletePoll = wait, poll }(tenantDeleteWait, tenantDeletePoll)
	tenantDeleteWait, tenantDeletePoll = 50*time.Millisecond, 10*time.Millisecond
	g.answer = func(call tenantCall) (any, map[string]any, string) {
		if strings.Contains(call.Query, "deleteTenant") {
			return nil, map[string]any{"code": CodeConflict}, "This organisation is already being deleted"
		}
		return status(TenantReady, true, ""), nil, ""
	}
	err := g.serviceAccount(t).DeleteTenant(context.Background(), "t-1", "Acme")
	if !IsConflict(err) {
		t.Fatalf("want the conflict back after the wait, got %v", err)
	}
}

func TestDeleteTenantDoesNotWaitOnBlockers(t *testing.T) {
	g := newTenantGateway(t)
	statusCalls := 0
	g.answer = func(call tenantCall) (any, map[string]any, string) {
		if strings.Contains(call.Query, "tenantStatus") {
			statusCalls++
		}
		return nil, map[string]any{"code": CodeConflict, "blockers": []map[string]any{{"kind": "BUCKETS", "count": 1, "names": []string{"a"}, "message": "1 bucket: a"}}}, "holds resources"
	}
	err := g.serviceAccount(t).DeleteTenant(context.Background(), "t-1", "Acme")
	if !IsConflict(err) || TenantBlockers(err) == nil || statusCalls != 0 {
		t.Fatalf("err = %v, status calls = %d", err, statusCalls)
	}
}
