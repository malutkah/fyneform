package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyneform/internal/form"
)

func TestGenerateDir(t *testing.T) {
	dir := t.TempDir()
	save := func(rel, name string) string {
		p := filepath.Join(dir, rel, strings.ToLower(name)+".form.json")
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := form.New(name, "main").Save(p); err != nil {
			t.Fatal(err)
		}
		return strings.TrimSuffix(p, ".form.json") + "_gen.go"
	}
	a, b, vendored := save(".", "AForm"), save("sub", "BForm"), save("vendor/x", "CForm")
	broken := filepath.Join(dir, "aaa.form.json") // walked first
	os.WriteFile(broken, []byte("{"), 0o644)

	if err := cmdGenerate([]string{dir}); err == nil || !strings.Contains(err.Error(), "aaa.form.json") {
		t.Fatalf("broken form not reported: %v", err)
	}
	for _, p := range []string{a, b} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("not generated: %v", err)
		}
	}
	if _, err := os.Stat(vendored); err == nil {
		t.Error("generated inside vendor")
	}

	// An unchanged file is not written again; an outdated one is.
	os.Remove(broken)
	os.WriteFile(b, []byte("package main // old\n"), 0o644)
	os.Chmod(a, 0o444)
	if err := cmdGenerate([]string{dir}); err != nil {
		t.Fatalf("second run: %v", err)
	}
	if got, _ := os.ReadFile(b); strings.Contains(string(got), "// old") {
		t.Error("outdated file kept")
	}
}
