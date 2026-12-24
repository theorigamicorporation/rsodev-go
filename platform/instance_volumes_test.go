package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// answering starts an API that gives every operation the same answer and
// keeps the last variables it was sent.
func answering(t *testing.T, body string) (*Client, *map[string]any) {
	t.Helper()
	variables := map[string]any{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var call recorded
		_ = json.NewDecoder(r.Body).Decode(&call)
		variables = call.Variables
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	c, err := New(WithTenant("acme"), WithAccessToken("token"), WithEndpoint(server.URL))
	if err != nil {
		t.Fatal(err)
	}
	return c, &variables
}

func TestInstanceDisksAreToldFromAppVolumes(t *testing.T) {
	c, _ := answering(t, `{"data":{"volumes":{"items":[
		{"kind":"INSTANCE_DISK","name":"disk-1","sizeGb":21.475,"sizeKnown":true,"vmid":100,"device":"scsi1","root":false,"attached":true},
		{"kind":"KUBERNETES","name":"data","sizeGb":10,"sizeKnown":true,"vmid":null,"device":null,"root":null,"attached":null}]}}}`)
	disks, err := c.ListInstanceDisks(context.Background())
	if err != nil || len(disks) != 1 {
		t.Fatalf("%+v, %v", disks, err)
	}
	if d := disks[0]; d.InstanceID != 100 || d.Device != "scsi1" || !d.Attached || d.SizeGiB() != 20 {
		t.Fatalf("%+v is %d GiB", d, d.SizeGiB())
	}
}

func TestSizeGiBUndoesTheRoundingOfTheMeteredSize(t *testing.T) {
	for gib := 1; gib <= 2048; gib++ {
		// The platform rounds decimal gigabytes to three places.
		metered := float64(int64(float64(gib)*(1<<30)/1e6+0.5)) / 1e3
		if got := (&InstanceDisk{SizeGB: metered}).SizeGiB(); got != gib {
			t.Fatalf("%d GiB read back as %d", gib, got)
		}
	}
}

func TestTurningAutoscalingOffSendsNull(t *testing.T) {
	c, variables := answering(t, `{"data":{"setTenantClusterPoolAutoscaling":{"name":"k","pools":[{"name":"w","replicas":2,"autoscaling":null}]}}}`)
	cluster, err := c.SetNodePoolAutoscaling(context.Background(), "k", "w", nil)
	if err != nil || cluster.Pools[0].Autoscaling != nil {
		t.Fatalf("%+v, %v", cluster, err)
	}
	if bounds, sent := (*variables)["autoscaling"]; !sent || bounds != nil {
		t.Fatalf("variables: %v", *variables)
	}
}

func TestFirewallRuleIsReadWithItsPlaceInTheList(t *testing.T) {
	c, _ := answering(t, `{"data":{"instanceFirewall":{"vmid":100,"enabled":true,"policyIn":"DROP","policyOut":"ACCEPT","rulesDigest":"abc","siteFirewallEnabled":null,
		"rules":[{"pos":0,"editable":true,"enabled":true,"direction":"IN","action":"ACCEPT","protocol":"TCP","source":null,"dport":"22"},
		{"pos":1,"editable":false,"enabled":true,"direction":null,"action":null,"description":"GROUP web"}]}}}`)
	firewall, err := c.GetInstanceFirewall(context.Background(), 100)
	if err != nil || len(firewall.Rules) != 2 || firewall.SiteFirewallEnabled != nil {
		t.Fatalf("%+v, %v", firewall, err)
	}
	if rule := firewall.Rules[0]; !rule.Editable || rule.Direction != FirewallIn || *rule.DestPorts != "22" || rule.Source != nil {
		t.Fatalf("%+v", rule)
	}
	if rule := firewall.Rules[1]; rule.Editable || rule.Position != 1 || rule.Action != "" {
		t.Fatalf("%+v", rule)
	}
}
