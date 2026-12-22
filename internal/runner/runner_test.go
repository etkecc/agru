package runner

import (
	"path/filepath"
	"testing"
)

func TestShellRunnerRunArgs(t *testing.T) {
	r := New()

	t.Run("returns stdout output", func(t *testing.T) {
		out, err := r.RunArgs([]string{"echo", "hello"}, "")
		if err != nil {
			t.Fatalf("RunArgs() error = %v", err)
		}
		if out != "hello" {
			t.Errorf("RunArgs() = %q, want %q", out, "hello")
		}
	})

	t.Run("returns error for failing command", func(t *testing.T) {
		_, err := r.RunArgs([]string{"false"}, "")
		if err == nil {
			t.Error("RunArgs() expected error for 'false' command, got nil")
		}
	})

	t.Run("runs in specified directory", func(t *testing.T) {
		// GNU pwd prints the physical path, and macOS temp dirs sit behind a symlink.
		dir, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatalf("EvalSymlinks() error = %v", err)
		}
		out, err := r.RunArgs([]string{"pwd"}, dir)
		if err != nil {
			t.Fatalf("RunArgs() error = %v", err)
		}
		if out != dir {
			t.Errorf("RunArgs() pwd = %q, want %q", out, dir)
		}
	})

	t.Run("trims trailing newline from output", func(t *testing.T) {
		out, err := r.RunArgs([]string{"printf", "hello"}, "")
		if err != nil {
			t.Fatalf("RunArgs() error = %v", err)
		}
		if out != "hello" {
			t.Errorf("RunArgs() = %q, want %q", out, "hello")
		}
	})
}
