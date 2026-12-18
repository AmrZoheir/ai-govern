package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRuntimeRequired(t *testing.T) {
	original := os.Args
	defer func() { os.Args = original }()
	dir := t.TempDir()
	for _, body := range []string{"", "{}", `{"calls":[]}`, `{"calls":[{"tool":"get_application"}]}`} {
		os.Args = []string{"aigovern", "check", "-m", "../../examples/loan-decision-agent/agent-manifest.yaml", "-o", dir}
		if body != "" {
			path := filepath.Join(dir, "log.json")
			if err := os.WriteFile(path, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			os.Args = append(os.Args, "--sandbox-log", path)
		}
		if code := run(); code != 1 {
			t.Errorf("log %q: exit %d", body, code)
		}
	}
}
