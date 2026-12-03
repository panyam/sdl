package server

import (
	"encoding/json"
	"strings"
	"testing"

	protos "github.com/panyam/sdl/gen/go/sdl/v1/models"
)

// The workspace view's page spec mounts one "workspace" island in #app with
// the workspace's id, name and read-only flag (#86).
func TestWorkspacePageSpec(t *testing.T) {
	spec := workspacePageSpec(&protos.Workspace{Id: "uber", Name: `Uber </script> "Evolution"`}, true)
	if err := spec.Validate(); err != nil {
		t.Fatalf("spec doesn't validate: %v", err)
	}
	if len(spec.Islands) != 1 || spec.Islands[0].Name != "workspace" || spec.Islands[0].Slot != "app" {
		t.Fatalf("want one workspace island in slot app, got %+v", spec.Islands)
	}

	out := string(spec.JSON())
	if strings.Contains(out, "</script>") {
		t.Errorf("spec JSON closes the script tag: %s", out)
	}
	var got struct {
		Islands []struct {
			Config map[string]any `json:"config"`
		} `json:"islands"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("spec JSON doesn't parse: %v\n%s", err, out)
	}
	want := map[string]any{"workspaceId": "uber", "workspaceName": `Uber </script> "Evolution"`, "readonly": true}
	for k, v := range want {
		if got.Islands[0].Config[k] != v {
			t.Errorf("config[%q] = %v, want %v", k, got.Islands[0].Config[k], v)
		}
	}
}
