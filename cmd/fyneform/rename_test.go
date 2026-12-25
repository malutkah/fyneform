package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenameForm(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "mainform.go"), []byte("package main\n\n// MainForm stays in comments\nfunc (f *MainForm) onLoad() { _ = \"MainForm\"; _ = MainFormX }\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() { NewMainForm(nil) }\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "mainform_gen.go"), []byte("package main\n"), 0o644)
	if err := renameForm(dir, "MainForm", "CustomerForm"); err != nil {
		t.Fatal(err)
	}
	user, err := os.ReadFile(filepath.Join(dir, "customerform.go"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "// MainForm stays in comments\nfunc (f *CustomerForm) onLoad() { _ = \"MainForm\"; _ = MainFormX }"; !strings.Contains(string(user), want) {
		t.Errorf("handler file:\n%s", user)
	}
	if m, _ := os.ReadFile(filepath.Join(dir, "main.go")); !strings.Contains(string(m), "NewCustomerForm(nil)") {
		t.Errorf("main.go:\n%s", m)
	}
	if _, err := os.Stat(filepath.Join(dir, "mainform_gen.go")); !os.IsNotExist(err) {
		t.Error("old generated file is still there")
	}
	os.WriteFile(filepath.Join(dir, "otherform.go"), nil, 0o644)
	if err := renameForm(dir, "CustomerForm", "OtherForm"); err == nil {
		t.Error("renaming onto an existing file should fail")
	}
}
