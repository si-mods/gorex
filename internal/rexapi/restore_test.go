package rexapi

import (
	"io"
	"slices"
	"strings"
	"testing"

	"gorex/internal/rex"
)

func TestRestoreRunMethod(t *testing.T) {
	f := startFixture(t)
	c := f.dialControl()
	c.hello(apiRevision)
	if features, _ := c.welcome["features"].([]any); !slices.Contains(features, any(featureRestore)) {
		t.Fatalf("welcome features %v lack %s", features, featureRestore)
	}
	r := callChecked(t, c, "restore.run", map[string]any{"dry_run": true})
	if _, ok := r["panes"].([]any); !ok {
		t.Fatalf("restore.run result = %v, want panes array", r)
	}
	if e := failure(t, c.request("bad", "restore.run", map[string]any{"extra": 1})); e["code"] != "bad_request" {
		t.Errorf("bad args code = %v, want bad_request", e)
	}
	if schemaFor(t, "restore.run") == nil {
		t.Error("restore.run has no result schema")
	}
	res, err := httpGet(f.srv.URL + "/llms.txt")
	if err != nil {
		t.Fatalf("GET /llms.txt: %v", err)
	}
	defer res.Body.Close()
	if body, _ := io.ReadAll(res.Body); !strings.Contains(string(body), "### restore.run") {
		t.Error("/llms.txt does not describe restore.run")
	}
}

func TestRestoreRunOldServer(t *testing.T) {
	f := startFixture(t)
	f.g.hello.Capabilities = slices.DeleteFunc(slices.Clone(f.g.hello.Capabilities), func(s string) bool {
		return s == rex.CapabilityRestore
	})
	c := f.dialControl()
	c.hello(apiRevision)
	if features, _ := c.welcome["features"].([]any); slices.Contains(features, any(featureRestore)) {
		t.Errorf("welcome lists %s without capability: %v", featureRestore, features)
	}
	if e := failure(t, c.request("old", "restore.run", nil)); e["code"] != "not_supported" {
		t.Errorf("restore.run on old server = %v, want not_supported", e)
	}
}
