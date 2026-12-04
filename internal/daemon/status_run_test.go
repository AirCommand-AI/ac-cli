package daemon

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/AirCommand-AI/ac-cli/internal/storagepath"
)

func TestStatusNamesTheCloudRun(t *testing.T) {
	status := json.RawMessage(`{"aircomVersion":"v0.33.2","agents":[]}`)
	tests := []struct {
		name    string
		runFile string
		wantRun string
	}{
		{"own machine has no run", "", ""},
		{"cloud machine names its run", `{"runId":"run_0123456789abcdef01234567","workstreamCode":"799","hardLimitAt":"2026-12-04T10:00:00Z"}`, "run_0123456789abcdef01234567"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			home := t.TempDir()
			if tt.runFile != "" {
				root := storagepath.Root(home)
				if err := os.MkdirAll(root, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(root, "run.json"), []byte(tt.runFile), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			var got struct {
				AircomVersion string `json:"aircomVersion"`
				Run           *struct {
					RunID      string `json:"runId"`
					Workstream string `json:"workstream"`
				} `json:"run"`
			}
			if err := json.Unmarshal(withRun(status, home), &got); err != nil {
				t.Fatal(err)
			}
			if got.AircomVersion != "v0.33.2" {
				t.Fatalf("status fields lost: %+v", got)
			}
			if tt.wantRun == "" && got.Run != nil || tt.wantRun != "" && (got.Run == nil || got.Run.RunID != tt.wantRun || got.Run.Workstream != "799") {
				t.Fatalf("run = %+v, want %q", got.Run, tt.wantRun)
			}
		})
	}
}
