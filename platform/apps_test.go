package platform

import (
	"context"
	"reflect"
	"testing"
)

// The platform keeps the variables of an app when an update does not name
// them, so "none" and "as they are" have to look different.
func TestAppEnvNoneIsNotUnsaid(t *testing.T) {
	for name, test := range map[string]struct {
		env  []EnvVar
		want any
	}{
		"nil keeps":     {nil, nil},
		"empty removes": {[]EnvVar{}, []any{}},
		"from a secret": {[]EnvVar{{Name: "A", ValueFrom: &EnvSource{SecretKeyRef: &SecretKeyRef{Name: "s", Key: "k"}}}},
			[]any{map[string]any{"name": "A", "valueFrom": map[string]any{"secretKeyRef": map[string]any{"name": "s", "key": "k"}}}}},
	} {
		c, variables := answering(t, `{"data":{"updateApp":{"name":"web"}}}`)
		if _, err := c.UpdateApp(context.Background(), AppInput{Name: "web", Template: AppTemplate{Spec: AppSpec{Containers: []AppContainer{{Image: "i", Env: test.env}}}}}); err != nil {
			t.Fatal(err)
		}
		container := (*variables)["input"].(map[string]any)["template"].(map[string]any)["spec"].(map[string]any)["containers"].([]any)[0].(map[string]any)
		if got := container["env"]; !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: sent %v, want %v", name, got, test.want)
		}
	}
}
