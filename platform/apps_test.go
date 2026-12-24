package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The platform keeps the variables, pull secrets, volumes and so on that an
// update does not name, so "none" and "as they are" have to look different.
func TestAppNoneIsNotUnsaid(t *testing.T) {
	sent := func(metadata *AppMetadata, template *AppTemplateMetadata, spec AppSpec) string {
		c, variables := answering(t, `{"data":{"updateApp":{"name":"web"}}}`)
		if _, err := c.UpdateApp(context.Background(), AppInput{Name: "web", Metadata: metadata, Template: AppTemplate{Metadata: template, Spec: spec}}); err != nil {
			t.Fatal(err)
		}
		input, _ := json.Marshal((*variables)["input"])
		return string(input)
	}
	lists := []string{"env", "ports", "volumeMounts", "imagePullSecrets", "volumes", "labels", "annotations"}
	unsaid := sent(&AppMetadata{}, &AppTemplateMetadata{}, AppSpec{Containers: []AppContainer{{Image: "i"}}})
	none := sent(&AppMetadata{Labels: []KeyValue{}, Annotations: []KeyValue{}}, &AppTemplateMetadata{Annotations: []KeyValue{}}, AppSpec{
		Containers:       []AppContainer{{Image: "i", Env: []EnvVar{}, Ports: []ContainerPort{}, VolumeMounts: []VolumeMount{}}},
		ImagePullSecrets: []PullSecret{}, Volumes: []AppVolume{}})
	for _, list := range lists {
		want := 1
		if list == "annotations" {
			want = 2 // the app's and those of its revisions
		}
		if strings.Contains(unsaid, `"`+list+`"`) || strings.Count(none, `"`+list+`":[]`) != want {
			t.Errorf("%s: sent %s for nil and %s for none", list, unsaid, none)
		}
	}
	secret := sent(nil, nil, AppSpec{Containers: []AppContainer{{Image: "i", Env: []EnvVar{{Name: "A", ValueFrom: &EnvSource{SecretKeyRef: &SecretKeyRef{Name: "s", Key: "k"}}}}}}})
	if want := `"env":[{"name":"A","valueFrom":{"secretKeyRef":{"key":"k","name":"s"}}}]`; !strings.Contains(secret, want) {
		t.Errorf("sent %s", secret)
	}
}

// Errors are printed and logged: the data of an answer does not belong there.
func TestErrorsDoNotQuoteData(t *testing.T) {
	const data = `{"data":{"app":{"name":"web","template":{"spec":{"containers":[{"env":[{"name":"A","value":"hunter2"}`
	for name, test := range map[string]struct {
		status     int
		body, want string
	}{
		"broken off":        {200, data, "200"},
		"failed with data":  {500, data + `]}]}}}}}`, "500"},
		"a page of a proxy": {502, "<h1>Bad gateway</h1>", "Bad gateway"},
		"a proxy in JSON":   {429, `{"message":"slow down"}`, "slow down"},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(test.status)
			_, _ = w.Write([]byte(test.body))
		}))
		c, err := New(WithEndpoint(server.URL), WithTenant("t"), WithAccessToken("x"), WithRetry(RetryPolicy{Attempts: 1}))
		if err != nil {
			t.Fatal(err)
		}
		_, err = c.GetApp(context.Background(), "web")
		server.Close()
		if err == nil || strings.Contains(err.Error(), "hunter2") || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
