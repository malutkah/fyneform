package internal_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"fyneform/internal/form"
	"fyneform/internal/gen"
	"fyneform/internal/kinds"
	"fyneform/internal/render"
	"fyneform/internal/rt"
	"fyneform/internal/stub"
)

const example = "../examples/customers/mainform.form.json"

func TestAnchorAxis(t *testing.T) {
	for _, c := range []struct {
		near, far       bool
		wantPos, wantSz float32
	}{
		{true, false, 10, 50},  // stick to near edge
		{false, true, 30, 50},  // move with far edge
		{true, true, 10, 70},   // stretch
		{false, false, 20, 50}, // keep centred
	} {
		p, s := rt.AnchorAxis(10, 50, 20, c.near, c.far)
		if p != c.wantPos || s != c.wantSz {
			t.Errorf("near=%v far=%v: got %v,%v want %v,%v", c.near, c.far, p, s, c.wantPos, c.wantSz)
		}
	}
}

// The checked-in example must match what the generator produces now (golden file).
func TestGenerateMatchesExample(t *testing.T) {
	f, err := form.Load(example)
	if err != nil {
		t.Fatal(err)
	}
	got, err := gen.Source(f, "mainform.form.json")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := os.ReadFile("../examples/customers/mainform_gen.go")
	if !bytes.Equal(got, want) {
		t.Error("examples/customers/mainform_gen.go is stale: run fyneform generate")
	}
}

func TestValidateRejectsBadForms(t *testing.T) {
	f, _ := form.Load(example)
	f.Root.Children[0].Name = "nameEntry" // duplicate
	f.Root.Children[1].Props["bogus"] = 1.0
	f.Root.Children[2].Bounds = nil
	err := kinds.Validate(f)
	if err == nil {
		t.Fatal("expected errors")
	}
	for _, want := range []string{"used twice", "unknown property", "need bounds"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("missing %q in %v", want, err)
		}
	}
}

func TestEnsureAppendsOnceAndKeepsUserCode(t *testing.T) {
	dir := t.TempDir()
	user := filepath.Join(dir, "mainform.go")
	orig := "package main\n\n// my code\nfunc helper() {}\n"
	os.WriteFile(user, []byte(orig), 0o644)

	m, created, err := stub.Ensure(user, "main", "MainForm", "onOkClicked", "()", "")
	if err != nil || !created {
		t.Fatalf("first ensure: created=%v err=%v", created, err)
	}
	_, created, err = stub.Ensure(user, "main", "MainForm", "onOkClicked", "()", "")
	if err != nil || created {
		t.Fatalf("second ensure must find the method: created=%v err=%v", created, err)
	}
	b, _ := os.ReadFile(user)
	if !strings.HasPrefix(string(b), orig) {
		t.Error("user code was changed")
	}
	if lines := strings.Split(string(b), "\n"); !strings.Contains(lines[m.Line-1], "func (f *MainForm) onOkClicked()") {
		t.Errorf("line %d is %q", m.Line, lines[m.Line-1])
	}
	if _, _, err := stub.Ensure(user, "main", "MainForm", "onOkClicked", "(s string)", ""); err == nil {
		t.Error("expected signature mismatch error")
	}
}

func TestRenderBoxesFollowAnchors(t *testing.T) {
	f, _ := form.Load(example)
	box := func(r *render.Result, name string) render.Box {
		for _, b := range r.Boxes {
			if b.Name == name {
				return b
			}
		}
		t.Fatalf("no box %s", name)
		return render.Box{}
	}
	// Expectations come from the form itself, so editing the example in the designer keeps this test valid.
	design := func(name string) (b [4]float32) {
		f.Root.Walk(func(c, _ *form.Control) {
			if c.Name == name {
				b = *c.Bounds
			}
		})
		return b
	}
	save, name, search := design("saveButton"), design("nameEntry"), design("searchEntry")

	r, err := render.Render(f, render.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	if b := box(r, "saveButton"); b.X != save[0] || b.Y != save[1] || b.W != save[2] {
		t.Errorf("saveButton at design size: %+v, want %v", b, save)
	}
	if len(r.PNG) == 0 {
		t.Error("empty png")
	}

	// Grow the window by 100x50 while the panel keeps its design size: anchors must apply.
	grown, err := render.RenderAt(f, f.Size.W+100, f.Size.H+50)
	if err != nil {
		t.Fatal(err)
	}
	if b := box(grown, "saveButton"); b.X != save[0]+100 || b.Y != save[1]+50 {
		t.Errorf("bottom-right anchored button: %+v, want %v moved by 100,50", b, save)
	}
	if b := box(grown, "nameEntry"); b.X != name[0] || b.W != name[2]+100 {
		t.Errorf("left-right anchored entry: %+v, want %v stretched by 100", b, name)
	}
	if b := box(grown, "searchEntry"); b.X != search[0] || b.Y != search[1] {
		t.Errorf("top-left anchored entry moved: %+v, want %v", b, search)
	}
}

func TestDescribeIsJSON(t *testing.T) {
	b, err := json.Marshal(kinds.All())
	if err != nil || !bytes.Contains(b, []byte(`"Clicked"`)) {
		t.Fatalf("describe: %v %s", err, b[:min(len(b), 80)])
	}
}

// Text size, colour and font: checked values, a styled preview, and an embedded font in the code.
func TestFontProps(t *testing.T) {
	f, _ := form.Load(example)
	label := f.Root.Children[1]
	for _, bad := range []map[string]any{{"textColor": "#12"}, {"font": "../x.ttf"}, {"font": "x.woff"}} {
		label.Props = bad
		if kinds.Validate(f) == nil {
			t.Errorf("%v should be rejected", bad)
		}
	}

	f.Dir = t.TempDir()
	os.MkdirAll(filepath.Join(f.Dir, "fonts"), 0o755)
	ttf, err := os.ReadFile(filepath.Join(fyneDir(t), "theme", "font", "DejaVuSansMono-Powerline.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(f.Dir, "fonts", "Mono.ttf"), ttf, 0o644)
	label.Props = map[string]any{"text": "Hi", "textSize": 22.0, "textColor": "#D81B60", "font": "fonts/Mono.ttf"}
	if _, err := render.Render(f, render.Options{Scale: 1}); err != nil {
		t.Fatal(err)
	}
	src, err := gen.Source(f, "mainform.form.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"//go:embed fonts/Mono.ttf", `_ "embed"`, "ffNewStyleOverride(f.titleLabel, &ffStyleOverride{TextSize: 22, TextColor: color.NRGBA{R: 216, G: 27, B: 96, A: 255}"} {
		if !strings.Contains(string(src), want) {
			t.Errorf("generated code lacks %q", want)
		}
	}
}

func fyneDir(t *testing.T) string {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "fyne.io/fyne/v2").Output()
	if err != nil {
		t.Skip("go list failed:", err)
	}
	return strings.TrimSpace(string(out))
}

const showcase = "../examples/showcase/showform.form.json"

// The showcase uses every container, data widget, menu and dialog; its generated code is checked in.
func TestShowcaseMatchesGenerator(t *testing.T) {
	f, err := form.Load(showcase)
	if err != nil {
		t.Fatal(err)
	}
	got, err := gen.Source(f, "showform.form.json")
	if err != nil {
		t.Fatal(err)
	}
	want, _ := os.ReadFile("../examples/showcase/showform_gen.go")
	if !bytes.Equal(got, want) {
		t.Error("examples/showcase/showform_gen.go is stale: run fyneform generate")
	}
}

func TestShowcaseRendersOnlyTheShownPage(t *testing.T) {
	f, _ := form.Load(showcase)
	r, err := render.Render(f, render.Options{Scale: 1, Pages: []string{"dataPage"}})
	if err != nil {
		t.Fatal(err)
	}
	hidden := map[string]bool{}
	for _, b := range r.Boxes {
		hidden[b.Name] = b.Hidden
	}
	if hidden["orderTable"] || !hidden["customerList"] || !hidden["logoImage"] {
		t.Errorf("dataPage shown: orderTable hidden=%v, customerList hidden=%v", hidden["orderTable"], hidden["customerList"])
	}
}

func TestValidateContainersAndMenus(t *testing.T) {
	for _, c := range []struct {
		name, want string
		edit       func(f *form.Form)
	}{
		{"page outside tabs", "can only be inside a Tabs", func(f *form.Form) {
			f.Root.Children = append(f.Root.Children, &form.Control{Type: "Page", Name: "p", Bounds: &[4]float32{0, 0, 9, 9}})
		}},
		{"label in tabs", "only a Page can be inside", func(f *form.Form) {
			tabs := f.Root.Children[0]
			tabs.Children = append(tabs.Children, &form.Control{Type: "Label", Name: "l"})
		}},
		{"two in card", "at most 1", func(f *form.Form) {
			card := find(f, "detailCard")
			card.Children = append(card.Children, &form.Control{Type: "Label", Name: "l"})
		}},
		{"border region taken", "is taken by", func(f *form.Form) { find(f, "logoImage").Slot = "top" }},
		{"border without region", "choose a region", func(f *form.Form) { find(f, "logoImage").Slot = "" }},
		{"list with only some callbacks", "needs a handler", func(f *form.Form) { find(f, "customerList").Events["CreateItem"] = "onCreate" }},
		{"context menu on entry", "cannot have a context menu", func(f *form.Form) { find(f, "nameEntry").ContextMenu = "listMenu" }},
		{"unknown context menu", "no context menu", func(f *form.Form) { find(f, "customerList").ContextMenu = "nope" }},
		{"bad shortcut", "write it like", func(f *form.Form) { f.MainMenu[0].Items[0].Shortcut = "Mod+Ö" }},
		{"menu name clash", "used twice", func(f *form.Form) { f.MainMenu[0].Items[0].Name = "nameEntry" }},
		{"exported clash", "used twice", func(f *form.Form) { find(f, "nameLabel").Name = "SaveButton" }},
	} {
		f, _ := form.Load(showcase)
		if err := kinds.Validate(f); err != nil {
			t.Fatalf("showcase invalid: %v", err)
		}
		c.edit(f)
		if err := kinds.Validate(f); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.name, err, c.want)
		}
	}
}

func find(f *form.Form, name string) (hit *form.Control) {
	f.Root.Walk(func(c, _ *form.Control) {
		if c.Name == name {
			hit = c
		}
	})
	return hit
}

func TestEnsureAddsImports(t *testing.T) {
	user := filepath.Join(t.TempDir(), "mainform.go")
	os.WriteFile(user, []byte("package main\n\nimport \"fmt\"\n\nvar _ = fmt.Sprint\n"), 0o644)
	m, _, err := stub.Ensure(user, "main", "MainForm", "onListUpdateItem", "(id widget.ListItemID, item fyne.CanvasObject)", "")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(user)
	src := string(b)
	for _, want := range []string{`"fyne.io/fyne/v2"`, `"fyne.io/fyne/v2/widget"`, `"fmt"`} {
		if !strings.Contains(src, want) {
			t.Errorf("missing import %s in\n%s", want, src)
		}
	}
	if !strings.Contains(strings.Split(src, "\n")[m.Line-1], "onListUpdateItem") {
		t.Errorf("line %d does not point at the stub", m.Line)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), user, nil, 0); err != nil {
		t.Errorf("result does not parse: %v", err)
	}
}

func TestShortcutExpr(t *testing.T) {
	for in, want := range map[string]string{
		"Mod+S":        `&desktop.CustomShortcut{KeyName: fyne.KeyName("S"), Modifier: fyne.KeyModifierShortcutDefault}`,
		"ctrl+shift+n": `&desktop.CustomShortcut{KeyName: fyne.KeyName("N"), Modifier: fyne.KeyModifierControl | fyne.KeyModifierShift}`,
		"F5":           `&desktop.CustomShortcut{KeyName: fyne.KeyName("F5"), Modifier: 0}`,
	} {
		if got, err := kinds.ShortcutExpr(in); err != nil || got != want {
			t.Errorf("%s: got %s, %v", in, got, err)
		}
	}
	for _, bad := range []string{"S", "Mod+", "Hyper+S", "F13"} {
		if _, err := kinds.ShortcutExpr(bad); err == nil {
			t.Errorf("%q should be rejected", bad)
		}
	}
}

// Fyne leaves an odd last control of a form layout unplaced; the software painter then crashes.
func TestFormLayoutWithOddCount(t *testing.T) {
	f, _ := form.Load(showcase)
	df := find(f, "detailForm")
	df.Children = append(df.Children, &form.Control{Type: "Entry", Name: "entry1"})
	r, err := render.Render(f, render.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range r.Boxes {
		if b.Name == "entry1" && (b.W < 10 || b.H < 10) {
			t.Errorf("entry1 is not placed: %+v", b)
		}
	}
}

// listForm is a window with one list and the given props, 200×200 at 100,50.
func listForm(props map[string]any, events map[string]string) *form.Form {
	f := form.New("MainForm", "main")
	f.Root.Children = []*form.Control{{Type: "List", Name: "list1", Bounds: &[4]float32{100, 50, 200, 200}, Props: props, Events: events}}
	return f
}

func TestItemsAreShownByTheApp(t *testing.T) {
	src := func(f *form.Form) string {
		t.Helper()
		if err := kinds.Validate(f); err != nil {
			t.Fatal(err)
		}
		b, err := gen.Source(f, "x.form.json")
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	items := map[string]any{"items": []any{"a", "b \"c\""}}
	got := src(listForm(items, nil))
	for _, want := range []string{`f.list1Items = []string{"a", "b \"c\""}`, "ffFillList(f.list1, &f.list1Items)", "list1Items []string"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in\n%s", want, got)
		}
	}
	wired := map[string]string{"Length": "l", "CreateItem": "c", "UpdateItem": "u"}
	if got := src(listForm(items, wired)); strings.Contains(got, "list1Items") || !strings.Contains(got, "f.list1.Length = f.l") {
		t.Errorf("wired handlers must deliver the entries:\n%s", got)
	}
	table := listForm(map[string]any{"items": []any{"a; b", "c"}}, nil)
	table.Root.Children[0].Type = "Table"
	if got := src(table); !strings.Contains(got, `f.list1Rows = [][]string{{"a", "b"}, {"c"}}`) {
		t.Errorf("table rows:\n%s", got)
	}
	taken := listForm(nil, nil)
	taken.Root.Children = append(taken.Root.Children, &form.Control{Type: "Label", Name: "list1Items", Bounds: &[4]float32{0, 0, 9, 9}})
	if err := kinds.Validate(taken); err == nil {
		t.Error("a control must not take the name of the entries field")
	}
}

func TestOldSampleBecomesItems(t *testing.T) {
	b, _ := listForm(map[string]any{"sample": []any{"a"}}, nil).Marshal()
	f, err := form.Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	if p := f.Root.Children[0].Props; p["items"] == nil || p["sample"] != nil {
		t.Errorf("not migrated: %v", p)
	}
}

func TestFillTree(t *testing.T) {
	tr := widget.NewTree(nil, nil, nil, nil)
	nodes := []string{"a", "  a1", "    deep", "  a2", "b", "    odd", "  b2"}
	rt.FillTree(tr, &nodes)
	for id, want := range map[string]string{"": "0 4", "0": "1 3", "1": "2", "4": "5 6", "6": "", "99": "", "x": ""} {
		if got := strings.Join(tr.ChildUIDs(id), " "); got != want {
			t.Errorf("children of %q: %q, want %q", id, got, want)
		}
		if id != "" && tr.IsBranch(id) != (want != "") {
			t.Errorf("IsBranch(%q) = %v", id, tr.IsBranch(id))
		}
	}
}

// Text must stand out from the control's own background, whatever theme the system has.
func TestTextIsReadableOnBackground(t *testing.T) {
	spread := func(f *form.Form, dark bool) int {
		t.Helper()
		res, err := render.Render(f, render.Options{Dark: dark, Scale: 1})
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(res.PNG))
		if err != nil {
			t.Fatal(err)
		}
		lo, hi := 255, 0
		for y := 55; y < 80; y++ { // the first row, above its separator
			for x := 105; x < 200; x++ {
				g := int(color.GrayModel.Convert(img.At(x, y)).(color.Gray).Y)
				lo, hi = min(lo, g), max(hi, g)
			}
		}
		return hi - lo
	}
	for _, bg := range []string{"", "#F3F2F2", "#202020", "#1E88E5"} {
		for _, dark := range []bool{false, true} {
			props := map[string]any{"items": []any{"Eintrag"}}
			if bg != "" {
				props["backgroundColor"] = bg
			}
			if s := spread(listForm(props, nil), dark); s < 90 {
				t.Errorf("list on %q, dark=%v: contrast only %d", bg, dark, s)
			}
			// The background may also come from the container, with a style of its own on the text.
			f := listForm(nil, nil)
			label := &form.Control{Type: "Label", Name: "label1", Bounds: &[4]float32{0, 0, 190, 40}, Props: map[string]any{"text": "Eintrag", "textSize": 15.0}}
			panel := &form.Control{Type: "Panel", Name: "panel1", Bounds: &[4]float32{100, 50, 200, 200}, Children: []*form.Control{label}}
			if bg != "" {
				panel.Props = map[string]any{"backgroundColor": bg}
			}
			f.Root.Children = []*form.Control{panel}
			if s := spread(f, dark); s < 90 {
				t.Errorf("styled label in panel on %q, dark=%v: contrast only %d", bg, dark, s)
			}
		}
	}
}

// A Select needs its box and arrow in the preview, not just the text.
func TestSelectIsDrawnCompletely(t *testing.T) {
	f := listForm(nil, nil)
	f.Root.Children = []*form.Control{{Type: "Select", Name: "select1", Bounds: &[4]float32{100, 50, 200, 36}}}
	res, err := render.Render(f, render.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	img, _ := png.Decode(bytes.NewReader(res.PNG))
	at := func(x, y int) color.Color { return color.NRGBAModel.Convert(img.At(x, y)) }
	if at(200, 80) == at(50, 80) {
		t.Error("no box")
	}
	arrow := false
	for x := 270; x < 298; x++ {
		arrow = arrow || at(x, 68) != at(200, 80)
	}
	if !arrow {
		t.Error("no arrow")
	}
}

func TestTextInStringsIsNoImport(t *testing.T) {
	got := stub.Imports(`a := widget.NewLabel("see theme.Icon \"canvas.New\" x"); b = color.White`)
	if strings.Join(got, " ") != "fyne.io/fyne/v2/widget image/color" {
		t.Errorf("got %v", got)
	}
}

func TestGridRecountsColumns(t *testing.T) {
	test.NewTempApp(t)
	var items []string
	g := widget.NewGridWrap(nil, nil, nil)
	rt.FillGrid(g, &items)
	w := test.NewTempWindow(t, g)
	w.Resize(fyne.NewSize(300, 300))
	items = []string{"Kachel 1", "Kachel 2", "Kachel 3 ist lang", "Kachel 4", "Kachel 5", "Kachel 6"}
	g.Refresh()
	if n := g.ColumnCount(); n < 1 || n > 2 {
		t.Errorf("%d columns of long tiles in 300 px", n)
	}
}

func TestLongestEntryMeasuresWidth(t *testing.T) {
	test.NewTempApp(t)
	if got := rt.LongestEntry([]string{"Äpfel für 3 €", "Wassermelonen", "Villa Lilli"}); got != "Wassermelonen" {
		t.Errorf("got %q", got)
	}
}

func TestFormThemeBeatsSystem(t *testing.T) {
	draw := func(name string, dark bool) []byte {
		t.Helper()
		// Text on its own background, on the window, and in a control with another style.
		f := listForm(map[string]any{"items": []any{"Eintrag"}, "backgroundColor": "#F3F2F2"}, nil)
		f.Root.Children = append(f.Root.Children,
			&form.Control{Type: "Label", Name: "label1", Bounds: &[4]float32{0, 0, 90, 40}, Props: map[string]any{"text": "A"}},
			&form.Control{Type: "Label", Name: "label2", Bounds: &[4]float32{0, 60, 90, 40}, Props: map[string]any{"text": "B", "textSize": 20.0}})
		f.Theme = name
		res, err := render.Render(f, render.Options{Dark: dark, Scale: 1})
		if err != nil {
			t.Fatal(err)
		}
		return res.PNG
	}
	if !bytes.Equal(draw("light", true), draw("", false)) {
		t.Error("a light form on a dark system must look like on a light system")
	}
	if !bytes.Equal(draw("dark", false), draw("", true)) {
		t.Error("a dark form on a light system must look like on a dark system")
	}

	f := listForm(nil, nil)
	for name, want := range map[string]string{"light": "ffFixVariant(a, theme.VariantLight)", "dark": "ffFixVariant(a, theme.VariantDark)"} {
		f.Theme = name
		if src, err := gen.Source(f, "x.form.json"); err != nil || !strings.Contains(string(src), want) {
			t.Errorf("%s: missing %s (%v)", name, want, err)
		}
	}
	f.Theme = "blue"
	if kinds.Validate(f) == nil {
		t.Error("unknown theme accepted")
	}

	a := test.NewTempApp(t)
	own := a.Settings().Theme()
	rt.FixVariant(a, theme.VariantLight)
	rt.FixVariant(a, theme.VariantDark) // a second window
	if got, ok := a.Settings().Theme().(*rt.FixedTheme); !ok || got.Theme != own || got.Variant != theme.VariantDark {
		t.Errorf("got %#v", a.Settings().Theme())
	}
	a.Settings().SetTheme(theme.DarkTheme()) // ignores the variant
	rt.FixVariant(a, theme.VariantLight)
	if got := theme.Color(theme.ColorNameBackground); got != theme.DefaultTheme().Color(theme.ColorNameBackground, theme.VariantLight) {
		t.Errorf("DarkTheme beats the form: background %v", got)
	}
	a.Settings().SetTheme(otherPackage{theme.DefaultTheme(), theme.VariantDark})
	rt.FixVariant(a, theme.VariantLight)
	if _, nested := a.Settings().Theme().(*rt.FixedTheme).Theme.(otherPackage); nested {
		t.Error("the theme of a form in another package was wrapped instead of replaced")
	}
}

// otherPackage stands for the copy of rt.FixedTheme in another package with forms.
type otherPackage struct {
	fyne.Theme
	v fyne.ThemeVariant
}

func (t otherPackage) FormTheme() (fyne.Theme, fyne.ThemeVariant) { return t.Theme, t.v }

func TestDialogSize(t *testing.T) {
	for _, tc := range []struct {
		kind  string
		props map[string]any
		want  string
	}{
		{"FolderDialog", nil, ""},
		{"FolderDialog", map[string]any{"width": 800.0, "height": 600.0}, "f.d.Resize(fyne.NewSize(800, 600))"},
		{"FolderDialog", map[string]any{"width": 800.0}, "f.d.Resize(fyne.NewSize(800, 380))"},
		{"ConfirmDialog", map[string]any{"height": 300.0}, "f.d.Resize(fyne.NewSize(400, 300))"},
	} {
		f := form.New("MainForm", "main")
		f.Components = []*form.Control{{Type: tc.kind, Name: "d", Props: tc.props, Events: map[string]string{kinds.Get(tc.kind).DefaultEvent: "h"}}}
		if err := kinds.Validate(f); err != nil {
			t.Fatal(err)
		}
		src, err := gen.Source(f, "x.form.json")
		if err != nil {
			t.Fatal(err)
		}
		if got := string(src); !strings.Contains(got, tc.want) || (tc.want == "" && strings.Contains(got, "f.d.Resize")) {
			t.Errorf("%s %v: want %q in\n%s", tc.kind, tc.props, tc.want, got)
		}
	}
}

func last(objs []fyne.CanvasObject) fyne.CanvasObject { return objs[len(objs)-1] }

func popup(w fyne.Window) *widget.PopUp {
	return last(test.WidgetRenderer(w.Canvas().Overlays().Top().(fyne.Widget)).Objects()).(*widget.PopUp)
}

// A dialog over a DialogWindow can be dragged larger, stays centred and inside the window, and keeps its size.
func TestDialogGrip(t *testing.T) {
	w := test.NewApp().NewWindow("")
	defer w.Close()
	w.SetPadded(false)
	w.SetContent(widget.NewLabel(""))
	w.Resize(fyne.NewSize(1000, 800))
	folder := dialog.NewFolderOpen(func(fyne.ListableURI, error) {}, rt.DialogWindow{Window: w})
	folder.Resize(fyne.NewSize(700, 500))
	for name, d := range map[string]dialog.Dialog{
		"folder":  folder,
		"confirm": dialog.NewConfirm("Sicher?", "Wirklich fortfahren?", func(bool) {}, rt.DialogWindow{Window: w}),
	} {
		d.Show()
		p := popup(w)
		check := func(when string, width, height float32) {
			t.Helper()
			size := p.Content.Size()
			near := func(a, b float32) bool { return a-b < 0.1 && b-a < 0.1 }
			mid := p.Position().AddXY(size.Width/2, size.Height/2)
			if !near(size.Width, width) || !near(size.Height, height) || !near(mid.X, w.Canvas().Size().Width/2) || !near(mid.Y, w.Canvas().Size().Height/2) {
				t.Errorf("%s %s: %v around %v, want %v×%v in the middle of %v", name, when, size, mid, width, height, w.Canvas().Size())
			}
		}
		if name == "folder" {
			check("designed", 700, 500)
		}
		before := p.Content.Size()
		test.Drag(w.Canvas(), p.Position().Add(before).SubtractXY(5, 5), 10, 10) // is the grip on top in the corner?
		check("grabbed", before.Width+20, before.Height+20)
		size := p.Content.Size()
		drag := func(dx, dy float32) { // in ten steps, as a mouse does
			corner := p.Position().Add(p.Content.Size()).SubtractXY(5, 5)
			grip := last(p.Content.(*fyne.Container).Objects).(fyne.Draggable)
			for i := float32(1); i <= 10; i++ {
				grip.Dragged(&fyne.DragEvent{PointEvent: fyne.PointEvent{AbsolutePosition: corner.AddXY(dx*i/10, dy*i/10)}, Dragged: fyne.NewDelta(dx/10, dy/10)})
			}
			grip.DragEnd()
		}
		drag(50, 40)
		check("dragged", size.Width+100, size.Height+80)
		drag(2000, 2000)
		check("dragged too far", 1000, 800)
		drag(-2000, -2000)
		check("dragged too small", p.MinSize().Width, p.MinSize().Height)
		drag(100, 100)
		size = p.Content.Size()
		w.Resize(fyne.NewSize(1400, 1000))
		check("window larger", size.Width, size.Height)
		w.Resize(fyne.NewSize(700, 600))
		check("window smaller", size.Width, size.Height)
		w.Resize(fyne.NewSize(1000, 800))
		d.Hide()
		if d.Show(); name == "folder" {
			check("shown again", size.Width, size.Height)
		}
		d.Hide()
	}
}

// What nobody could make out in the preview is reported, so the designer can mark it.
func TestBlankControls(t *testing.T) {
	c := func(kind, name string, props map[string]any, kids ...*form.Control) *form.Control {
		return &form.Control{Type: kind, Name: name, Props: props, Children: kids}
	}
	at := func(c *form.Control, x, y, w, h float32) *form.Control {
		c.Bounds = &[4]float32{x, y, w, h}
		return c
	}
	p := func(name string, v any) map[string]any { return map[string]any{name: v} }
	rows := c("VBox", "rows", nil)
	for i := range 8 {
		rows.Children = append(rows.Children, c("Label", fmt.Sprint("row", i), p("text", "Zeile")))
	}
	rows.Children = append(rows.Children, c("Label", "scrolledAway", nil), c("HBox", "scrolledAwayBox", nil))
	wired := c("List", "wired", nil)
	wired.Events = map[string]string{"Length": "onLength", "CreateItem": "onCreate", "UpdateItem": "onUpdate"}
	empty := []*form.Control{
		c("Label", "noText", nil), c("Label", "spaces", p("text", "  ")), c("Label", "widthOnly", p("borderWidth", 2.0)), c("Hyperlink", "link", nil),
		c("RadioGroup", "radio", nil), c("Icon", "icon", nil), c("Image", "image", nil), c("List", "list", nil), c("Grid", "grid", nil),
		c("Table", "table", nil), c("Tree", "tree", nil), c("Panel", "panel", nil), c("VBox", "vbox", nil), c("Scroll", "scroll", nil),
	}
	seen := []*form.Control{
		c("Label", "text", p("text", "Hallo")), c("Label", "colored", p("backgroundColor", "#888888")), c("Panel", "framed", p("borderColor", "#FF0000")),
		c("Button", "button", nil), c("Entry", "entry", nil), c("Check", "check", nil), c("Select", "choice", nil), c("Slider", "slider", nil),
		c("ProgressBar", "progress", nil), c("Separator", "line", nil), c("Card", "card", nil), c("Tabs", "tabs", nil),
		c("RadioGroup", "options", p("options", []any{"A"})), c("Icon", "theIcon", p("icon", "home")), c("List", "items", p("items", []any{"Zeile"})),
		wired, c("Scroll", "scroller", nil, rows),
	}
	f, want := form.New("MainForm", "main"), map[string]bool{}
	f.Size.W, f.Size.H = 900, 900
	for i, c := range append(append([]*form.Control{}, empty...), seen...) {
		f.Root.Children = append(f.Root.Children, at(c, float32(10+i%6*145), float32(10+i/6*145), 140, 140))
		want[c.Name] = i < len(empty)
	}
	split := at(c("Split", "split", nil, c("List", "left", nil), c("Label", "right", p("text", "R"))), 10, 780, 200, 100)
	f.Root.Children = append(f.Root.Children, split)
	want["left"] = true
	r, err := render.Render(f, render.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range r.Boxes {
		if b.Blank != want[b.Name] {
			t.Errorf("%s: blank = %v", b.Name, b.Blank)
		}
	}
}
