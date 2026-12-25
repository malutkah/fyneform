// Package render draws a form with Fyne's own software renderer, without opening a window,
// and reports where every control ended up so the designer can hit-test and select.
package render

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"os"
	"path"
	"path/filepath"
	"runtime/debug"
	"slices"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/software"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"fyneform/internal/form"
	"fyneform/internal/kinds"
	"fyneform/internal/rt"
)

// Box is a control's rectangle in form coordinates (unscaled).
type Box struct {
	Name   string  `json:"name"`
	Parent string  `json:"parent,omitempty"`
	X      float32 `json:"x"`
	Y      float32 `json:"y"`
	W      float32 `json:"w"`
	H      float32 `json:"h"`
	Hidden bool    `json:"hidden,omitempty"` // not drawn, e.g. on a tab page that is not shown
	Blank  bool    `json:"blank,omitempty"`  // in view, but there is nothing to see, e.g. a label without text
}

type Result struct {
	PNG   []byte `json:"png"` // base64 in JSON
	Boxes []Box  `json:"boxes"`
}

// Options control the preview. Pages names the tab pages to show; other tabs show their first page.
type Options struct {
	Dark  bool    // the system is dark; a form with its own theme ignores it
	Scale float32 // > 1 gives a sharper picture for HiDPI screens
	Pages []string
}

var app fyne.App

// Render validates and draws f at its design size.
// Not safe for concurrent use: Fyne's test app is global.
func Render(f *form.Form, opt Options) (*Result, error) {
	return renderAt(f, opt, fyne.NewSize(f.Size.W, f.Size.H))
}

// RenderAt draws f in a window of the given size, to preview how anchors react to resizing.
func RenderAt(f *form.Form, w, h float32) (*Result, error) {
	return renderAt(f, Options{Scale: 1}, fyne.NewSize(w, h))
}

func renderAt(f *form.Form, opt Options, size fyne.Size) (res *Result, err error) {
	// Fyne panics on some degenerate sizes (an Entry of 1×1); report that instead of crashing the designer.
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "render panic: %v\n%s", r, debug.Stack())
			res, err = nil, fmt.Errorf("Fyne kann das Formular so nicht zeichnen: %v", r)
		}
	}()
	if err := kinds.Validate(f); err != nil {
		return nil, err
	}
	if app == nil {
		app = test.NewApp()
	}
	v := theme.VariantLight
	if f.Theme == "dark" || f.Theme == "" && opt.Dark {
		v = theme.VariantDark
	}
	app.Settings().SetTheme(&rt.FixedTheme{Theme: theme.DefaultTheme(), Variant: v})

	b := &builder{dir: f.Dir, pages: opt.Pages, objs: map[*form.Control]fyne.CanvasObject{}}
	content, err := b.build(f.Root, f.Size.W, f.Size.H, nil)
	if err != nil {
		return nil, err
	}
	w := test.NewWindow(content)
	defer w.Close()
	w.SetPadded(false)
	if opt.Scale <= 0 {
		opt.Scale = 1
	}
	w.Canvas().(software.WindowlessCanvas).SetScale(opt.Scale)
	w.Resize(size)
	rt.Restyle(content, nil)
	refreshImages(content)

	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed} // localhost: encoding time matters, size does not
	if err := enc.Encode(&buf, w.Canvas().Capture()); err != nil {
		return nil, err
	}
	return &Result{PNG: buf.Bytes(), Boxes: boxes(f.Root, content, b.objs)}, nil
}

// refreshImages colours icons again, as the desktop driver does when they first appear in a window.
func refreshImages(o fyne.CanvasObject) {
	var children []fyne.CanvasObject
	switch t := o.(type) {
	case *canvas.Image:
		t.Refresh()
	case *fyne.Container:
		children = t.Objects
	case fyne.Widget:
		children = test.WidgetRenderer(t).Objects()
	}
	for _, ch := range children {
		refreshImages(ch)
	}
}

type builder struct {
	dir   string
	pages []string
	objs  map[*form.Control]fyne.CanvasObject // outermost object of each control, wrappers included
}

// build creates c and its children. width, height is the reference size of an anchor container,
// backdrop the background of the nearest container that has one.
func (b *builder) build(c *form.Control, width, height float32, backdrop color.Color) (fyne.CanvasObject, error) {
	k := kinds.Get(c.Type)
	inner := backdrop
	if bg, _, ok := k.Backdrop(c); ok {
		inner = bg
	}
	kids := make([]fyne.CanvasObject, len(c.Children))
	for i, ch := range c.Children {
		var cw, chh float32
		if ch.Bounds != nil {
			cw, chh = ch.Bounds[2], ch.Bounds[3]
		}
		o, err := b.build(ch, cw, chh, inner)
		if err != nil {
			return nil, err
		}
		kids[i] = o
	}

	var o fyne.CanvasObject
	switch {
	case k.Anchor:
		items := make([]rt.AnchorItem, len(c.Children))
		for i, ch := range c.Children {
			bb := ch.Bounds
			items[i] = rt.AnchorItem{Obj: kids[i], X: bb[0], Y: bb[1], W: bb[2], H: bb[3], A: kinds.AnchorMask(ch.Anchor)}
		}
		o = rt.NewAnchorPanel(width, height, items...)
	case k.Build != nil:
		o = k.Build(c, kids)
		if tabs, ok := o.(*container.AppTabs); ok {
			for i, ch := range c.Children {
				if slices.Contains(b.pages, ch.Name) {
					tabs.SelectIndex(i)
				}
			}
		}
	default:
		o = k.New()
	}
	if k.Items != nil {
		lines := k.Lines(c)
		if len(lines) == 0 && k.Wired(c) {
			lines = k.Items.Default // the handlers' data is not known here
		}
		k.Items.Preview(o, lines)
	}

	var st *rt.StyleOverride
	for _, p := range k.Props {
		raw, ok := c.Props[p.Name]
		if !ok {
			continue
		}
		val, _, _ := p.Resolve(raw) // validated
		if p.Type == kinds.Font || p.Type == kinds.Image {
			data, err := os.ReadFile(filepath.Join(b.dir, filepath.FromSlash(val.(string))))
			if err != nil {
				return nil, fmt.Errorf("%s: Datei nicht gefunden: %s", c.Name, val)
			}
			val = fyne.NewStaticResource(path.Base(val.(string)), data)
		}
		switch {
		case p.Style:
			if st == nil {
				st = &rt.StyleOverride{Frame: k.Frame, Backdrop: backdrop}
			}
			p.Apply(st, val)
		case p.Set != nil:
			if v, isBool := val.(bool); !isBool || v {
				p.Apply(o, val)
			}
		case p.Custom:
		default:
			p.Apply(o, val)
		}
	}
	if st != nil {
		o = rt.NewStyleOverride(o, st)
	}
	b.objs[c] = o
	return o, nil
}

// boxes reports where each control is drawn, found by walking the real object tree,
// so controls inside cards, scroll areas and tabs get their true place.
func boxes(root *form.Control, content fyne.CanvasObject, objs map[*form.Control]fyne.CanvasObject) []Box {
	pos := map[fyne.CanvasObject]fyne.Position{}
	clips := map[fyne.CanvasObject][4]float32{} // the part of the window each can show in: left, top, right, bottom
	var walk func(o fyne.CanvasObject, at fyne.Position, clip [4]float32)
	walk = func(o fyne.CanvasObject, at fyne.Position, clip [4]float32) {
		if o == nil || !o.Visible() {
			return
		}
		at = at.Add(o.Position())
		pos[o], clips[o] = at, clip
		if _, ok := o.(fyne.Scrollable); ok { // what Fyne clips, too
			sz := o.Size()
			clip = [4]float32{max(clip[0], at.X), max(clip[1], at.Y), min(clip[2], at.X+sz.Width), min(clip[3], at.Y+sz.Height)}
		}
		var children []fyne.CanvasObject
		switch t := o.(type) {
		case *fyne.Container:
			children = t.Objects
		case fyne.Widget:
			children = test.WidgetRenderer(t).Objects()
		}
		for _, ch := range children {
			walk(ch, at, clip)
		}
	}
	walk(content, fyne.Position{}, [4]float32{0, 0, content.Size().Width, content.Size().Height})

	var out []Box
	root.Walk(func(c, parent *form.Control) {
		o := objs[c]
		p, shown := pos[o]
		b := Box{Name: c.Name, X: p.X, Y: p.Y, W: o.Size().Width, H: o.Size().Height, Hidden: !shown}
		x, y, clip := b.X+b.W/2, b.Y+b.H/2, clips[o] // its middle, because it may be scrolled away
		b.Blank = shown && x >= clip[0] && x <= clip[2] && y >= clip[1] && y <= clip[3] && kinds.Get(c.Type).Empty(c)
		if parent != nil {
			b.Parent = parent.Name
		}
		out = append(out, b)
	})
	return out
}
