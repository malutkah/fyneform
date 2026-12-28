package rt_test

import (
	"go/parser"
	"go/token"
	"image"
	"image/color"
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"fyneform/internal/form"
	"fyneform/internal/kinds"
	"fyneform/internal/rt"
)

// lightApp comes before the controls: they and their icons keep the look of the theme they were created with.
func lightApp(t *testing.T) {
	test.NewTempApp(t).Settings().SetTheme(&rt.FixedTheme{Theme: theme.DefaultTheme(), Variant: theme.VariantLight})
}

func colorWindow(content fyne.CanvasObject) (fyne.Window, rt.FormColors) {
	w := fyne.CurrentApp().NewWindow("")
	w.SetPadded(false)
	w.SetContent(content)
	w.Resize(fyne.NewSize(400, 300))
	rt.Restyle(w.Content(), nil)
	return w, rt.NewFormColors(w)
}

// near counts the pixels that look like c.
func near(img image.Image, c color.NRGBA) (n int) {
	d := func(a uint32, b uint8) int { return max(int(a>>8)-int(b), int(b)-int(a>>8)) }
	for y := img.Bounds().Min.Y; y < img.Bounds().Max.Y; y++ {
		for x := img.Bounds().Min.X; x < img.Bounds().Max.X; x++ {
			if r, g, b, _ := img.At(x, y).RGBA(); d(r, c.R) < 12 && d(g, c.G) < 12 && d(b, c.B) < 12 {
				n++
			}
		}
	}
	return n
}

var (
	pink = color.NRGBA{R: 255, G: 0, B: 170, A: 255}
	teal = color.NRGBA{R: 0, G: 200, B: 180, A: 255}
)

// fill gives a control something to show, text where it can.
func fill(o fyne.CanvasObject) {
	switch t := o.(type) {
	case *widget.Label:
		t.SetText("MMMM")
	case *widget.Button:
		t.SetText("MMMM")
	case *widget.Entry:
		t.SetText("MMMM")
	case *widget.SelectEntry:
		t.SetText("MMMM")
	case *widget.Check:
		t.SetText("MMMM")
	case *widget.Select:
		t.Options = []string{"MMMM"}
		t.SetSelected("MMMM")
	case *widget.RadioGroup:
		t.Options = []string{"MMMM"}
		t.Refresh()
	case *widget.Hyperlink:
		t.SetText("MMMM")
	case *widget.ProgressBar:
		t.SetValue(0.5)
	}
}

// Every control takes both colours at run time, wherever it stands, and gives them back.
func TestColorsOnEveryControl(t *testing.T) {
	noText := map[string]bool{"Slider": true, "Icon": true, "Image": true}
	for _, k := range kinds.All() {
		k := &k
		if k.Component || k.Name == "Separator" || k.Name == "Page" {
			continue
		}
		t.Run(k.Name, func(t *testing.T) {
			lightApp(t)
			var o fyne.CanvasObject
			switch {
			case k.Anchor:
				o = rt.NewAnchorPanel(300, 200, rt.AnchorItem{Obj: widget.NewLabel("MMMM"), W: 100, H: 40})
			case k.Name == "Tabs":
				o = container.NewAppTabs(container.NewTabItem("MMMM", widget.NewLabel("MMMM")))
			case k.Build != nil:
				kid := []fyne.CanvasObject{widget.NewLabel("MMMM")}
				o = k.Build(&form.Control{Type: k.Name, Children: []*form.Control{{Type: "Label", Slot: "center"}}}, kid)
			default:
				o = k.New()
			}
			if k.Items != nil {
				k.Items.Preview(o, []string{"MMMM"})
			}
			fill(o)
			w, f := colorWindow(rt.NewAnchorPanel(400, 300, rt.AnchorItem{Obj: o, X: 20, Y: 10, W: 300, H: 200}))
			before := w.Canvas().Capture()
			f.SetBgColor(o, "#FF00AA")
			want := pink
			if k.Name == "ProgressBar" { // its bar is a see-through blue
				want = color.NRGBA{R: 150, G: 53, B: 207, A: 255}
			}
			if n := near(w.Canvas().Capture(), want); n < 2000 {
				t.Errorf("background: only %d pixels", n)
			}
			f.SetColor(o, "#00C8B4FF")
			if n := near(w.Canvas().Capture(), teal); n < 30 && !noText[k.Name] {
				t.Errorf("text: only %d pixels", n)
			}
			f.SetColor(o, "")
			f.SetBgColor(o, "")
			if o.Size() != fyne.NewSize(300, 200) {
				t.Errorf("size changed to %v", o.Size())
			}
			if !sameImage(before, w.Canvas().Capture()) {
				t.Error("does not look as before after taking the colours back")
			}
		})
	}
}

func sameImage(a, b image.Image) bool {
	for y := 0; y < a.Bounds().Dy(); y++ {
		for x := 0; x < a.Bounds().Dx(); x++ {
			if a.At(x, y) != b.At(x, y) {
				return false
			}
		}
	}
	return a.Bounds() == b.Bounds()
}

// at is where o is in the window.
func at(o fyne.CanvasObject) fyne.Position {
	return fyne.CurrentApp().Driver().AbsolutePositionForObject(o)
}

// A coloured control stays where it was, in every container, also after the window was resized.
func TestColorsKeepThePlace(t *testing.T) {
	for name, in := range map[string]func(o fyne.CanvasObject) fyne.CanvasObject{
		"panel": func(o fyne.CanvasObject) fyne.CanvasObject {
			return rt.NewAnchorPanel(300, 200, rt.AnchorItem{Obj: o, X: 30, Y: 20, W: 90, H: 40, A: rt.AnchorRight | rt.AnchorBottom})
		},
		"vbox": func(o fyne.CanvasObject) fyne.CanvasObject {
			return container.NewVBox(widget.NewLabel("a"), o, widget.NewLabel("b"))
		},
		"top": func(o fyne.CanvasObject) fyne.CanvasObject {
			return container.NewBorder(o, nil, nil, nil, widget.NewLabel("c"))
		},
		"right": func(o fyne.CanvasObject) fyne.CanvasObject {
			return container.NewBorder(nil, nil, nil, o, widget.NewLabel("c"))
		},
		"center": func(o fyne.CanvasObject) fyne.CanvasObject { return container.NewCenter(o) },
		"grid": func(o fyne.CanvasObject) fyne.CanvasObject {
			return container.NewGridWithColumns(2, widget.NewLabel("a"), o)
		},
		"card":   func(o fyne.CanvasObject) fyne.CanvasObject { return widget.NewCard("Titel", "", o) },
		"scroll": func(o fyne.CanvasObject) fyne.CanvasObject { return container.NewScroll(o) },
		"split":  func(o fyne.CanvasObject) fyne.CanvasObject { return container.NewHSplit(widget.NewLabel("a"), o) },
		"tab":    func(o fyne.CanvasObject) fyne.CanvasObject { return container.NewAppTabs(container.NewTabItem("t", o)) },
		"menu": func(o fyne.CanvasObject) fyne.CanvasObject {
			return container.NewVBox(rt.NewContextMenu(o, fyne.NewMenu("")))
		},
		"free": func(o fyne.CanvasObject) fyne.CanvasObject {
			o.Move(fyne.NewPos(33, 44))
			o.Resize(fyne.NewSize(80, 40))
			return container.NewWithoutLayout(o)
		},
		"window": func(o fyne.CanvasObject) fyne.CanvasObject { return o },
	} {
		t.Run(name, func(t *testing.T) {
			place := func(colored bool) (out []any) {
				lightApp(t)
				o := widget.NewLabel("Text")
				w, f := colorWindow(in(o))
				if colored {
					f.SetBgColor(o, "#FF00AA")
				}
				out = append(out, at(o), o.Size())
				w.Resize(fyne.NewSize(520, 410))
				out = append(out, at(o), o.Size())
				if colored && near(w.Canvas().Capture(), pink) < 200 {
					t.Error("no background")
				}
				o.Hide()
				if colored && near(w.Canvas().Capture(), pink) > 0 {
					t.Error("the background stays when the control is hidden")
				}
				o.Show()
				w.Canvas().Refresh(w.Content())
				out = append(out, at(o), o.Size())
				if colored && near(w.Canvas().Capture(), pink) < 200 {
					t.Error("no background after Hide and Show")
				}
				return out
			}
			plain, colored := place(false), place(true)
			for i := range plain {
				if plain[i] != colored[i] {
					t.Errorf("%d: %v, without colour %v", i, colored[i], plain[i])
				}
			}
		})
	}
}

// Pages that are not shown can be coloured, too.
func TestColorsOnTabPages(t *testing.T) {
	lightApp(t)
	label := widget.NewLabel("MMMM")
	first, second := container.NewStack(widget.NewLabel("1")), container.NewStack(label)
	tabs := container.NewAppTabs(container.NewTabItem("a", first), container.NewTabItem("b", second))
	w, f := colorWindow(tabs)
	f.SetBgColor(second, "#FF00AA")
	f.SetColor(label, "#00C8B4")
	if n := near(w.Canvas().Capture(), pink); n > 0 {
		t.Errorf("hidden page is drawn: %d", n)
	}
	tabs.SelectIndex(1)
	if img := w.Canvas().Capture(); near(img, pink) < 2000 || near(img, teal) < 30 {
		t.Errorf("page after switching: %d background, %d text", near(img, pink), near(img, teal))
	}
	tabs.SelectIndex(0)
	if n := near(w.Canvas().Capture(), pink); n > 0 {
		t.Errorf("page stays after switching back: %d", n)
	}
}

// A control coloured by the app still follows the style around it, and colours from the designer come back.
func TestColorsAndDesignedStyles(t *testing.T) {
	lightApp(t)
	inner := widget.NewLabel("MMMM")
	panel := container.NewVBox(inner)
	designed := widget.NewLabel("MMMM")
	w, f := colorWindow(container.NewVBox(
		rt.NewStyleOverride(panel, &rt.StyleOverride{TextSize: 30, Frame: true}),
		rt.NewStyleOverride(designed, &rt.StyleOverride{TextColor: teal, Frame: true}),
	))
	big := inner.MinSize()
	f.SetBgColor(inner, "#FFFFFF")
	if inner.MinSize() != big {
		t.Errorf("text size of the container is lost: %v, was %v", inner.MinSize(), big)
	}
	f.SetColor(panel, "#FF00AA")
	if n := near(w.Canvas().Capture(), pink); n < 30 {
		t.Errorf("text colour of the container does not reach the coloured control: %d", n)
	}
	f.SetColor(designed, "#112233")
	if n := near(w.Canvas().Capture(), teal); n > 0 {
		t.Errorf("designed colour stays: %d", n)
	}
	f.SetColor(designed, "nonsense") // is logged and changes nothing
	f.SetColor(designed, "")
	if n := near(w.Canvas().Capture(), teal); n < 30 {
		t.Errorf("designed colour does not come back: %d", n)
	}
	f.SetColor(widget.NewLabel("elsewhere"), "#112233") // is logged, too

	// Text without a colour of its own stays readable when the container changes.
	f.SetColor(panel, "")
	f.SetBgColor(inner, "")
	for _, bg := range []string{"#000000", "#FFFFFF"} {
		f.SetBgColor(panel, bg)
		c, _ := rt.ParseHex(bg)
		got := color.GrayModel.Convert(inner.Theme().Color(theme.ColorNameForeground, theme.VariantLight)).(color.Gray).Y
		if (got > 128) == (c.R > 128) {
			t.Errorf("text %d on %s", got, bg)
		}
	}
}

// A text colour given to a container reaches controls the designer gave another style, but not their own text colour.
func TestColorsReachDesignedChildren(t *testing.T) {
	lightApp(t)
	plain, own := widget.NewLabel("MMMM"), widget.NewLabel("MMMM")
	inner := container.NewVBox(
		rt.NewStyleOverride(plain, &rt.StyleOverride{Background: color.White, Frame: true}),
		rt.NewStyleOverride(own, &rt.StyleOverride{TextColor: teal, Frame: true}),
	)
	outer := container.NewStack(inner)
	_, f := colorWindow(outer)
	f.SetBgColor(inner, "#EEEEEE")
	text := func(l *widget.Label) color.Color {
		return l.Theme().Color(theme.ColorNameForeground, theme.VariantLight)
	}
	before := text(plain)
	f.SetColor(outer, "#FF00AA")
	if text(plain) != pink || text(own) != teal {
		t.Errorf("got %v and %v", text(plain), text(own))
	}
	f.SetColor(outer, "")
	if text(plain) != before {
		t.Errorf("colour stays: %v", text(plain))
	}
}

// Every override that is thrown away leaves fonts in Fyne's cache, so tab pages keep theirs.
func TestTabPagesKeepTheirFrame(t *testing.T) {
	lightApp(t)
	tabs := container.NewAppTabs(container.NewTabItem("a", container.NewStack()), container.NewTabItem("b", container.NewStack(widget.NewLabel("MMMM"))))
	w, f := colorWindow(tabs)
	f.SetColor(tabs, "#FF00AA")
	page := tabs.Items[1].Content
	f.SetColor(tabs, "#00C8B4")
	if tabs.Items[1].Content != page {
		t.Error("page is wrapped again")
	}
	tabs.SelectIndex(1)
	if n := near(w.Canvas().Capture(), teal); n < 30 {
		t.Errorf("page text: only %d pixels", n)
	}
}

func TestFramesTakeNoSpace(t *testing.T) {
	lightApp(t)
	if s := rt.NewStyleOverride(container.NewHBox(), &rt.StyleOverride{Primary: pink, Frame: true}).MinSize(); !s.IsZero() {
		t.Errorf("empty box: %v", s)
	}
	b := widget.NewButton("MMMM", nil)
	size := b.MinSize()
	b.Hide()
	if s := rt.NewContextMenu(b, fyne.NewMenu("")).MinSize(); s != size {
		t.Errorf("hidden control with a context menu: %v, want %v", s, size)
	}
}

// A button is filled in the colour its importance picks; an own background replaces it.
func TestButtonBackground(t *testing.T) {
	lightApp(t)
	for _, imp := range []widget.Importance{widget.MediumImportance, widget.HighImportance, widget.LowImportance, widget.DangerImportance, widget.WarningImportance, widget.SuccessImportance} {
		b := widget.NewButton("M", nil)
		b.Importance = imp
		w, f := colorWindow(rt.NewAnchorPanel(400, 300, rt.AnchorItem{Obj: b, W: 200, H: 100}))
		f.SetBgColor(b, "#FF00AA")
		if n := near(w.Canvas().Capture(), pink); n < 15000 {
			t.Errorf("importance %v: only %d pixels", imp, n)
		}
	}
}

// Colouring the window's content does not take the cursor out of a field.
func TestColorsKeepFocus(t *testing.T) {
	lightApp(t)
	e := widget.NewEntry()
	root := container.NewVBox(e)
	w, f := colorWindow(root)
	w.Canvas().Focus(e)
	f.SetBgColor(root, "#FF00AA")
	f.SetBgColor(e, "#00C8B480")
	if w.Canvas().Focused() != fyne.Focusable(e) {
		t.Error("focus lost")
	}
}

func TestParseHex(t *testing.T) {
	for in, want := range map[string]color.NRGBA{"#123123": {0x12, 0x31, 0x23, 255}, "#12312380": {0x12, 0x31, 0x23, 0x80}, "#abCDef00": {0xab, 0xcd, 0xef, 0}} {
		if got, ok := rt.ParseHex(in); !ok || got != want {
			t.Errorf("%s: %v %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "123123", "#123", "#12312", "#1231231", "#12 123", "#+12312", "#gggggg", "red"} {
		if _, ok := rt.ParseHex(in); ok {
			t.Errorf("%q accepted", in)
		}
	}
}

// The runtime lands in the user's package: its names must not clash with theirs.
func TestRuntimeNamesArePrefixed(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "rt.go", rt.Source("main"), 0)
	if err != nil {
		t.Fatal(err)
	}
	for name := range f.Scope.Objects { //nolint:staticcheck // package-level names are all this needs
		if !strings.HasPrefix(name, "ff") {
			t.Errorf("%s has no prefix", name)
		}
	}
}
