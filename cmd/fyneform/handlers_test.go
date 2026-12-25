package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyneform/internal/form"
	"fyneform/internal/gen"
)

const userCode = `package main

import (
	"fmt"

	"fyne.io/fyne/v2/widget"
)

func (f *MainForm) onButton1Clicked() {
	fmt.Println("moinsen")
}

func (f *MainForm) onTree1Selected(id widget.TreeNodeID) {

}

// helper is not named like a handler.
func (f *MainForm) refresh() {}

func (f *MainForm) onDone() {}

func (f *MainForm) onOkClicked() {}

func (f *MainForm) other() { f.onOkClicked() }
`

func handlerForm(t *testing.T) (dir string, f *form.Form, save func()) {
	dir = t.TempDir()
	f = form.New("MainForm", "main")
	path := filepath.Join(dir, "mainform.form.json")
	save = func() {
		t.Helper()
		if err := f.Save(path); err != nil {
			t.Fatal(err)
		}
		if _, err := gen.Generate(path); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(dir, "mainform.go"), []byte(userCode), 0o644)
	return dir, f, save
}

func button(name, handler string) *form.Control {
	return &form.Control{Type: "Button", Name: name, Bounds: &[4]float32{0, 0, 100, 36}, Events: map[string]string{"Clicked": handler}}
}

func read(t *testing.T, dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, "mainform.go"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestLeftoverHandlers(t *testing.T) {
	dir, _, save := handlerForm(t)
	save()
	removed, rest, err := removeEmpty(dir, "MainForm")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(removed, " ") != "onTree1Selected" || len(rest) != 1 || rest[0].Name != "onButton1Clicked" || rest[0].Line != 7 {
		t.Fatalf("removed %v, rest %+v", removed, rest)
	}
	src := read(t, dir)
	if strings.Contains(src, "widget") || !strings.Contains(src, `"fmt"`) || !strings.Contains(src, "moinsen") {
		t.Fatalf("after removing the empty one:\n%s", src)
	}
	if _, err := removeHandler(dir, "MainForm", "onOkClicked"); err == nil {
		t.Error("a handler that is called must stay")
	}
	if rest, err = removeHandler(dir, "MainForm", "onButton1Clicked"); err != nil || len(rest) != 0 {
		t.Fatalf("%v %v", rest, err)
	}
	want := "package main\n\n// helper is not named like a handler.\nfunc (f *MainForm) refresh() {}\n"
	if src := read(t, dir); !strings.HasPrefix(src, want) {
		t.Errorf("got:\n%s", src)
	}
}

func TestWiredHandlerIsNoLeftover(t *testing.T) {
	dir, f, save := handlerForm(t)
	f.Root.Children = append(f.Root.Children, button("button1", "onButton1Clicked"))
	save()
	if all, err := leftovers(dir, "MainForm"); err != nil || len(all) != 1 || all[0].Name != "onTree1Selected" {
		t.Errorf("%+v %v", all, err)
	}
}

func TestHandlerCodeMovesWithTheName(t *testing.T) {
	dir, f, save := handlerForm(t)
	f.Root.Children = append(f.Root.Children, button("saveButton", "onSaveButtonClicked"))
	links := [][2]string{{"onButton1Clicked", "onXClicked"}, {"onXClicked", "onSaveButtonClicked"}}
	if err := moveHandlers(dir, f, links); err != nil {
		t.Fatal(err)
	}
	save()
	src := read(t, dir)
	if !strings.Contains(src, "onSaveButtonClicked() {\n\tfmt.Println") || strings.Contains(src, "onButton1Clicked") {
		t.Fatalf("got:\n%s", src)
	}
	// Undo: the same links lead back.
	f.Root.Children[0] = button("button1", "onButton1Clicked")
	if err := moveHandlers(dir, f, links); err != nil {
		t.Fatal(err)
	}
	if src := read(t, dir); !strings.Contains(src, "onButton1Clicked() {\n\tfmt.Println") {
		t.Errorf("after undo:\n%s", src)
	}
}
