//go:build !windows

package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestToolDiscoveryCustomInstallDirectories(t *testing.T) {
	for _, manager := range []string{"uv", "pipx"} {
		t.Run(manager, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("PYENV_ROOT", "")
			t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
			t.Setenv("PATH", "/usr/bin:/bin")
			bins := filepath.Join(home, ".local", "bin")
			custom := filepath.Join(home, "custom tools with spaces")
			for _, dir := range []string{bins, custom} {
				if err := os.MkdirAll(dir, 0700); err != nil {
					t.Fatal(err)
				}
			}
			script := "#!/bin/sh\nprintf '%s\\n' " + ShellEscapePOSIX(custom) + "\n"
			if err := os.WriteFile(filepath.Join(bins, manager), []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			want := filepath.Join(custom, "colab")
			if err := os.WriteFile(want, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
				t.Fatal(err)
			}
			got, err := NewOSRunner().LookPathContext(t.Context(), "colab")
			if err != nil || got != want {
				t.Fatalf("got %q, %v; want %q", got, err, want)
			}
			res := NewOSRunner().Run(t.Context(), got, nil, RunOptions{})
			if res.ExitCode != 0 {
				t.Fatalf("located command could not execute: %+v", res)
			}
		})
	}
}

func TestToolDiscoveryMissingAndDeadline(t *testing.T) {
	r := NewOSRunner()
	_, err := r.LookPathContext(t.Context(), "colab-tools-does-not-exist")
	if !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	dir := t.TempDir()
	marker := filepath.Join(dir, "probe-started")
	// Discovery executes uv when colab is missing. Any probe process started
	// with this canceled context would be able to leave the marker behind.
	script := "#!/bin/sh\nprintf started > " + ShellEscapePOSIX(marker) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "uv"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("HOME", dir)
	t.Setenv("PYENV_ROOT", "")
	_, err = r.LookPathContext(ctx, "colab")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled: %v", err)
	}
	if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("canceled discovery started a probe: %v", err)
	}
}

func TestToolDiscoveryPyenvWithoutShellPATH(t *testing.T) {
	for _, custom := range []bool{false, true} {
		t.Run(fmt.Sprint(custom), func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("PATH", "/usr/bin:/bin")
			t.Setenv("PYENV_ROOT", "")
			root := filepath.Join(home, ".pyenv")
			if custom {
				root = filepath.Join(home, "custom pyenv")
				t.Setenv("PYENV_ROOT", root)
			}
			dir := filepath.Join(root, "shims")
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			want := filepath.Join(dir, "colab")
			if err := os.WriteFile(want, []byte("#!/bin/sh\nprintf 'Version: 0.8.1\\n'\n"), 0700); err != nil {
				t.Fatal(err)
			}
			r := NewOSRunner()
			got, err := r.LookPathContext(t.Context(), "colab")
			if err != nil || got != want {
				t.Fatalf("got %q, %v; want %q", got, err, want)
			}
			if res := r.Run(t.Context(), got, []string{"version"}, RunOptions{}); res.ExitCode != 0 || !strings.Contains(res.Stdout, "0.8.1") {
				t.Fatalf("pyenv CLI failed: %+v", res)
			}
		})
	}
}

func TestDiscoveryChecksCargoAndKeepsShellDataQuoted(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PYENV_ROOT", "")
	t.Setenv("PATH", "/usr/bin:/bin")
	dir := filepath.Join(home, ".cargo", "bin")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "uv")
	if err := os.WriteFile(want, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	got, err := NewOSRunner().LookPathContext(t.Context(), "uv")
	if err != nil || got != want {
		t.Fatalf("cargo: %q %v", got, err)
	}
	_, err = NewOSRunner().LookPathContext(t.Context(), "missing; echo injected")
	if !errors.Is(err, exec.ErrNotFound) || strings.Contains(got, "injected") {
		t.Fatalf("unsafe discovery: %v", err)
	}
}
