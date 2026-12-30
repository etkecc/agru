package parser

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/etkecc/agru/internal/models"
)

// fakeRunner records calls and returns preset outputs
type fakeRunner struct {
	mu      sync.Mutex
	outputs map[string]string
	errors  map[string]error
	calls   []string
}

func newFakeRunner() *fakeRunner {
	return &fakeRunner{
		outputs: make(map[string]string),
		errors:  make(map[string]error),
	}
}

func (r *fakeRunner) run(command, _ string) (string, error) {
	r.mu.Lock()
	r.calls = append(r.calls, command)
	r.mu.Unlock()
	if err, ok := r.errors[command]; ok {
		return r.outputs[command], err
	}
	return r.outputs[command], nil
}

func (r *fakeRunner) RunArgs(args []string, dir string) (string, error) {
	return r.run(strings.Join(args, " "), dir)
}

func writeTemp(t *testing.T, content string) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "requirements-*.yml")
	if err != nil {
		t.Fatalf("creating temp file: %v", err)
	}
	if _, err := f.WriteString(content); err != nil {
		t.Fatalf("writing temp file: %v", err)
	}
	f.Close()
	return f.Name()
}

func TestParseFileDirectList(t *testing.T) {
	content := `- src: git+https://github.com/org/role-a.git
  version: v1.0.0
- src: git+https://github.com/org/role-b.git
  version: v2.0.0
  name: custom-name
`
	filePath := writeTemp(t, content)
	p := New(newFakeRunner())

	main, additional, colls, _, mapForm, err := p.ParseFile(filePath)
	if err != nil {
		t.Fatalf("ParseFile() error = %v", err)
	}
	if len(additional) != 0 {
		t.Errorf("ParseFile() additional len = %d, want 0", len(additional))
	}
	if len(main) != 2 {
		t.Fatalf("ParseFile() main len = %d, want 2", len(main))
	}
	if len(colls) != 0 {
		t.Errorf("ParseFile() colls len = %d, want 0", len(colls))
	}
	if mapForm {
		t.Errorf("ParseFile() mapForm = true, want false for list form")
	}
	// Sorted alphabetically: custom-name before role-a
	if main[0].GetName() != "custom-name" {
		t.Errorf("ParseFile() main[0].GetName() = %q, want custom-name", main[0].GetName())
	}
	if main[1].GetName() != "role-a" {
		t.Errorf("ParseFile() main[1].GetName() = %q, want role-a", main[1].GetName())
	}
}

func TestParseFileMapFormat(t *testing.T) {
	content := `roles:
  - src: git+https://github.com/org/role-a.git
    version: v1.0.0
  - src: git+https://github.com/org/role-b.git
    version: v2.0.0
`
	filePath := writeTemp(t, content)
	p := New(newFakeRunner())

	main, _, _, _, mapForm, err := p.ParseFile(filePath)
	if err != nil {
		t.Fatalf("ParseFile() error = %v", err)
	}
	if len(main) != 2 {
		t.Errorf("ParseFile() main len = %d, want 2", len(main))
	}
	if !mapForm {
		t.Errorf("ParseFile() mapForm = false, want true for map form")
	}
}

func TestParseFileDeduplicate(t *testing.T) {
	content := `- src: git+https://github.com/org/role-a.git
  version: v1.0.0
- src: git+https://github.com/org/role-a.git
  version: v2.0.0
`
	filePath := writeTemp(t, content)
	p := New(newFakeRunner())

	main, _, _, _, mapForm, err := p.ParseFile(filePath)
	_ = mapForm
	if err != nil {
		t.Fatalf("ParseFile() error = %v", err)
	}
	if len(main) != 1 {
		t.Errorf("ParseFile() main len = %d, want 1 (deduplicated)", len(main))
	}
}

func TestParseFileWithInclude(t *testing.T) {
	tmpDir := t.TempDir()

	additionalContent := `- src: git+https://github.com/org/included-role.git
  version: v3.0.0
`
	additionalPath := filepath.Join(tmpDir, "additional.yml")
	if err := os.WriteFile(additionalPath, []byte(additionalContent), 0o600); err != nil {
		t.Fatal(err)
	}

	mainContent := "- src: git+https://github.com/org/main-role.git\n  version: v1.0.0\n" +
		"- include: " + additionalPath + "\n"
	mainPath := filepath.Join(tmpDir, "requirements.yml")
	if err := os.WriteFile(mainPath, []byte(mainContent), 0o600); err != nil {
		t.Fatal(err)
	}

	p := New(newFakeRunner())
	main, additional, _, _, _, err := p.ParseFile(mainPath)
	if err != nil {
		t.Fatalf("ParseFile() error = %v", err)
	}

	if len(main) != 2 {
		t.Errorf("ParseFile() main len = %d, want 2 (role + include entry)", len(main))
	}
	if len(additional) != 1 {
		t.Errorf("ParseFile() additional len = %d, want 1", len(additional))
	}
	if additional[0].GetName() != "included-role" {
		t.Errorf("ParseFile() additional[0].GetName() = %q, want included-role", additional[0].GetName())
	}
}

func TestParseFileNotFound(t *testing.T) {
	p := New(newFakeRunner())
	main, additional, colls, extras, mapForm, err := p.ParseFile("/nonexistent/requirements.yml")
	if err == nil {
		t.Error("ParseFile() expected error for missing file, got nil")
	}
	if len(main) != 0 || len(additional) != 0 || len(colls) != 0 || extras != nil || mapForm {
		t.Errorf("ParseFile() returned non-zero results on error: %v %v %v %v %v", main, additional, colls, extras, mapForm)
	}
}

func TestMergeFiles(t *testing.T) {
	main := models.File{
		{Name: "role-a", Version: "v1.0.0"},
		{Name: "role-b", Version: "v2.0.0"},
	}
	additional := models.File{
		{Name: "role-b", Version: "v99.0.0"}, // should be overridden by main
		{Name: "role-c", Version: "v3.0.0"},
	}

	p := New(newFakeRunner())
	result := p.MergeFiles(main, additional)

	if len(result) != 3 {
		t.Fatalf("MergeFiles() len = %d, want 3", len(result))
	}

	byName := make(map[string]*models.Entry)
	for _, e := range result {
		byName[e.GetName()] = e
	}

	if byName["role-b"].Version != "v2.0.0" {
		t.Errorf("MergeFiles() role-b version = %q, want v2.0.0 (main wins)", byName["role-b"].Version)
	}
	if byName["role-c"].Version != "v3.0.0" {
		t.Errorf("MergeFiles() role-c version = %q, want v3.0.0", byName["role-c"].Version)
	}
}

func TestMergeFilesSorted(t *testing.T) {
	main := models.File{
		{Name: "zebra"},
		{Name: "alpha"},
	}
	additional := models.File{
		{Name: "mango"},
	}

	p := New(newFakeRunner())
	result := p.MergeFiles(main, additional)

	if result[0].GetName() != "alpha" || result[1].GetName() != "mango" || result[2].GetName() != "zebra" {
		t.Errorf("MergeFiles() not sorted: got %v", func() []string {
			names := make([]string, len(result))
			for i, e := range result {
				names[i] = e.GetName()
			}
			return names
		}())
	}
}

func TestParseFileIncludeDepth(t *testing.T) {
	write := func(t *testing.T, dir, name, content string) string {
		t.Helper()
		fp := filepath.Join(dir, name)
		if err := os.WriteFile(fp, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return fp
	}

	t.Run("self include", func(t *testing.T) {
		selfPath := filepath.Join(t.TempDir(), "requirements.yml")
		if err := os.WriteFile(selfPath, []byte("- include: "+selfPath+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		p := New(newFakeRunner())
		_, _, _, _, _, err := p.ParseFile(selfPath)
		if err == nil || !strings.Contains(err.Error(), "depth") {
			t.Fatalf("ParseFile() = %v, want depth error", err)
		}
	})

	t.Run("three level chain", func(t *testing.T) {
		dir := t.TempDir()
		d := write(t, dir, "d.yml", "- src: git+https://github.com/org/d.git\n  version: v1.0.0\n")
		c := write(t, dir, "c.yml", "- include: "+d+"\n")
		b := write(t, dir, "b.yml", "- include: "+c+"\n")
		a := write(t, dir, "a.yml", "- include: "+b+"\n")

		p := New(newFakeRunner())
		_, _, _, _, _, err := p.ParseFile(a)
		if err == nil || !strings.Contains(err.Error(), "depth") {
			t.Fatalf("ParseFile() = %v, want depth error", err)
		}
	})

	t.Run("two level chain ok", func(t *testing.T) {
		dir := t.TempDir()
		c := write(t, dir, "c.yml", "- src: git+https://github.com/org/c.git\n  version: v1.0.0\n")
		b := write(t, dir, "b.yml", "- include: "+c+"\n")
		a := write(t, dir, "a.yml", "- include: "+b+"\n")

		p := New(newFakeRunner())
		_, additional, _, _, _, err := p.ParseFile(a)
		if err != nil {
			t.Fatalf("ParseFile() = %v, want no error", err)
		}
		found := false
		for _, e := range additional {
			if e.GetName() == "c" && e.Src != "" {
				found = true
			}
		}
		if !found {
			t.Fatalf("ParseFile() additional does not contain role c: %v", additional)
		}
	})
}
