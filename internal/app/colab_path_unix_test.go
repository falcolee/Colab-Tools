//go:build !windows

package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/LJMStark/Colab-Tools/internal/core"
	"github.com/LJMStark/Colab-Tools/internal/runner"
)

func TestSetColabPath(t *testing.T) {
	svc := NewService(true)
	defer svc.Shutdown()
	home := t.TempDir()
	t.Setenv("HOME", home)
	bin := filepath.Join(home, "custom tools", "colab")
	if err := os.MkdirAll(filepath.Dir(bin), 0700); err != nil {
		t.Fatal(err)
	}
	script := "#!/bin/sh\ncase \"$*\" in *version*) echo 'Version: 0.8.1';; *) echo custom-colab;; esac\n"
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	svc.persistChanges = true
	svc.configPath = filepath.Join(home, "settings.json")
	// Prime the cache so the test catches a stale executable after saving.
	old := filepath.Join(home, "old-colab")
	if err := os.WriteFile(old, []byte("#!/bin/sh\necho old\n"), 0700); err != nil {
		t.Fatal(err)
	}
	svc.OSRunner.SetColabPath(old)
	profile := core.AccountProfile{AuthMode: core.AuthSystemDefaultOAuth2}
	svc.Engine.RunColab(context.Background(), profile, []string{"version"}, "", time.Second)
	if err := svc.SetColabPath("~/custom tools/colab"); err != nil {
		t.Fatal(err)
	}
	if vs := svc.ViewState(); vs.ColabPath != bin || !vs.CLIInstalled || vs.EnvReport.ColabPath != bin {
		t.Fatalf("unexpected state: %+v", vs)
	}
	if got := core.LoadAppSettings(svc.configPath).ColabPath; got != bin {
		t.Fatalf("persisted %q, want %q", got, bin)
	}
	if res := svc.Engine.RunColab(context.Background(), profile, []string{"status"}, "", time.Second); res.ExitCode != 0 || res.Stdout != "custom-colab\n" {
		t.Fatalf("engine ignored override: %+v", res)
	}
	if got, err := resolveColabBinary(svc.OSRunner); err != nil || got != bin {
		t.Fatalf("SSH path = %q, %v", got, err)
	}
	for _, bad := range []string{"relative/colab", "/missing/colab", bin + "\ninvalid"} {
		if err := svc.SetColabPath(bad); err == nil {
			t.Fatalf("accepted invalid path %q", bad)
		}
		if svc.ViewState().ColabPath != bin {
			t.Fatal("invalid path replaced saved setting")
		}
	}
	broken := filepath.Join(home, "broken-colab")
	if err := os.WriteFile(broken, []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetColabPath(broken); err == nil {
		t.Fatal("accepted broken CLI")
	}
	svc.configPath = filepath.Join(home, "not-a-dir", "settings.json")
	if err := os.WriteFile(filepath.Dir(svc.configPath), []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetColabPath(""); err == nil {
		t.Fatal("ignored persistence failure")
	}
	if svc.ViewState().ColabPath != bin {
		t.Fatal("failed save changed setting")
	}
	svc.persistChanges = false
	if err := svc.SetColabPath(""); err != nil {
		t.Fatal(err)
	}
	if svc.ViewState().ColabPath != "" {
		t.Fatal("override not cleared")
	}
	svc.OSRunner.SetColabPath("/missing/colab")
	if _, err := runner.LookPathContext(t.Context(), svc.OSRunner, "colab"); err == nil {
		t.Fatal("missing override silently fell back")
	}
}
