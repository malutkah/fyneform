// Package gen writes <form>_gen.go from a .form.json and makes sure every handler exists.
package gen

import (
	"bytes"
	"fmt"
	"go/format"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"fyneform/internal/form"
	"fyneform/internal/kinds"
	"fyneform/internal/rt"
	"fyneform/internal/stub"
)

type Result struct {
	Written  []string      `json:"written"`  // generated files whose content changed
	Handlers []stub.Method `json:"handlers"` // handlers created in this run
}

// Generate validates the form, writes the generated files next to it and appends missing handlers.
func Generate(formPath string) (*Result, error) {
	f, err := form.Load(formPath)
	if err != nil {
		return nil, err
	}
	if err := kinds.Validate(f); err != nil {
		return nil, err
	}
	dir := filepath.Dir(formPath)
	var missing []string
	eachAsset(f, func(c *form.Control, p string) {
		if _, err := os.Stat(filepath.Join(dir, filepath.FromSlash(p))); err != nil {
			missing = append(missing, c.Name+": "+p)
		}
	})
	if missing != nil {
		return nil, fmt.Errorf("file not found next to the form: %s", strings.Join(missing, ", "))
	}
	src, err := Source(f, filepath.Base(formPath))
	if err != nil {
		return nil, err
	}
	res := &Result{}
	write := func(path string, b []byte) error {
		if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, b) {
			return nil
		}
		res.Written = append(res.Written, path)
		return os.WriteFile(path, b, 0o644)
	}
	if err := write(f.GenFile(dir), src); err != nil {
		return nil, err
	}
	runtime, err := format.Source([]byte(rt.Source(f.Package))) // the ff prefix shifts column alignment
	if err != nil {
		return nil, err
	}
	if err := write(filepath.Join(dir, "fyneform_gen.go"), runtime); err != nil {
		return nil, err
	}
	for _, h := range Handlers(f) {
		m, created, err := stub.Ensure(f.UserFile(dir), f.Package, f.Name, h.Method, h.Event.Signature(), h.Event.Body)
		if err != nil {
			return nil, err
		}
		if created {
			res.Handlers = append(res.Handlers, m)
		}
	}
	return res, nil
}

// eachAsset calls fn for every font or image file the form embeds.
func eachAsset(f *form.Form, fn func(c *form.Control, path string)) {
	visit := func(c *form.Control, _ *form.Control) {
		k := kinds.Get(c.Type)
		for name, raw := range c.Props {
			if p := k.Prop(name); p != nil && (p.Type == kinds.Font || p.Type == kinds.Image) {
				if s, ok := raw.(string); ok {
					fn(c, s)
				}
			}
		}
	}
	for _, c := range f.Components {
		visit(c, nil)
	}
	f.Root.Walk(visit)
}

// Handler is one event wired to a method.
type Handler struct {
	Method string
	Event  kinds.Event
}

// Handlers lists every wired event of the form in a stable order.
func Handlers(f *form.Form) []Handler {
	var out []Handler
	add := func(k *kinds.Kind, evs map[string]string) {
		for _, e := range k.Events {
			if m, ok := evs[e.Name]; ok {
				out = append(out, Handler{m, e})
			}
		}
	}
	add(&kinds.FormKind, f.Events)
	for _, c := range f.Components {
		add(kinds.Get(c.Type), c.Events)
	}
	f.WalkMenus(func(m *form.MenuItem) {
		if m.Handler != "" {
			out = append(out, Handler{m.Handler, kinds.MenuItemKind.Events[0]})
		}
	})
	f.Root.Walk(func(c, _ *form.Control) { add(kinds.Get(c.Type), c.Events) })
	return out
}

type writer struct {
	f      *form.Form
	body   strings.Builder
	fields []string
	obj    map[*form.Control]string // how a parent refers to the control: its field, maybe wrapped
	assets []string                 // embedded files; the var for assets[i] is assetVar(i)
}

func (w *writer) assetVar(i int) string { return fmt.Sprintf("ff%sAsset%d", w.f.Name, i+1) }

func (w *writer) line(format string, a ...any) { fmt.Fprintf(&w.body, format+"\n", a...) }

// Source returns the formatted <form>_gen.go content.
func Source(f *form.Form, formFile string) ([]byte, error) {
	w := &writer{f: f, obj: map[*form.Control]string{}}
	for _, c := range f.Components {
		w.control(c, 0, 0, "")
	}
	menus := w.menus(f.MainMenu, true)
	w.menus(f.Menus, true)
	w.control(f.Root, f.Size.W, f.Size.H, "")
	if len(menus) > 0 {
		w.line("f.Window.SetMainMenu(fyne.NewMainMenu(%s))", strings.Join(menus, ", "))
		if hasShortcut(f.MainMenu) {
			w.line("ffAddMenuShortcuts(f.Window, %s)", strings.Join(menus, ", "))
		}
	}

	var b strings.Builder
	for i, p := range w.assets {
		if strings.Contains(p, " ") {
			p = strconv.Quote(p)
		}
		fmt.Fprintf(&b, "//go:embed %s\nvar %s []byte\n\n", p, w.assetVar(i))
	}
	fmt.Fprintf(&b, "// %s is the window designed in %s.\ntype %s struct {\n\tWindow fyne.Window\n\tffFormColors // SetColor and SetBgColor\n\n", f.Name, formFile, f.Name)
	for _, fl := range w.fields {
		b.WriteString("\t" + fl + "\n")
	}
	fmt.Fprintf(&b, "}\n\n// New%s creates the window with all its controls. Call Window.Show to display it.\n", f.Name)
	fmt.Fprintf(&b, "func New%s(a fyne.App) *%s {\n", f.Name, f.Name)
	switch f.Theme {
	case "light":
		b.WriteString("\tffFixVariant(a, theme.VariantLight)\n")
	case "dark":
		b.WriteString("\tffFixVariant(a, theme.VariantDark)\n")
	}
	fmt.Fprintf(&b, "\tw := a.NewWindow(%q)\n\tf := &%s{Window: w, ffFormColors: ffFormColors{w}}\n\tf.build()\n", f.Title, f.Name)
	fmt.Fprintf(&b, "\tf.Window.SetPadded(false)\n\tf.Window.SetContent(%s)\n\tf.Window.Resize(fyne.NewSize(%s, %s))\n\tffRestyle(f.Window.Content(), nil)\n", w.obj[f.Root], num(f.Size.W), num(f.Size.H))
	if f.FixedSize {
		b.WriteString("\tf.Window.SetFixedSize(true)\n")
	}
	if h, ok := f.Events["closing"]; ok {
		fmt.Fprintf(&b, "\tf.Window.SetCloseIntercept(func() {\n\t\tif f.%s() {\n\t\t\tf.Window.Close()\n\t\t}\n\t})\n", h)
	}
	if h, ok := f.Events["load"]; ok {
		fmt.Fprintf(&b, "\tf.%s()\n", h)
	}
	b.WriteString("\treturn f\n}\n\nfunc (f *" + f.Name + ") build() {\n")
	b.WriteString(w.body.String())
	b.WriteString("}\n")

	code := b.String()
	var head strings.Builder
	fmt.Fprintf(&head, "// Code generated by fyneform from %s. DO NOT EDIT.\n\npackage %s\n\nimport (\n", formFile, f.Package)
	if len(w.assets) > 0 {
		head.WriteString("\t_ \"embed\"\n")
	}
	for _, p := range stub.Imports("fyne.Window " + code) {
		fmt.Fprintf(&head, "\t%q\n", p)
	}
	head.WriteString(")\n\n")

	out, err := format.Source([]byte(head.String() + code))
	if err != nil {
		return nil, fmt.Errorf("internal error, generated code does not parse: %w\n%s", err, head.String()+code)
	}
	return out, nil
}

// control emits code creating c, children first. width, height is the reference size of an anchor container,
// backdrop the background of the nearest container that has one, or "".
func (w *writer) control(c *form.Control, width, height float32, backdrop string) {
	k := kinds.Get(c.Type)
	inner := backdrop
	if _, bg, ok := k.Backdrop(c); ok {
		inner = bg
	}
	w.fields = append(w.fields, c.Field()+" "+k.GoType)
	ref := "f." + c.Field()

	kids := make([]string, len(c.Children))
	for i, ch := range c.Children {
		var cw, chh float32
		if ch.Bounds != nil {
			cw, chh = ch.Bounds[2], ch.Bounds[3]
		}
		w.control(ch, cw, chh, inner)
		kids[i] = w.obj[ch]
	}

	switch {
	case k.Anchor:
		w.line("%s = ffNewAnchorPanel(%s, %s,", ref, num(width), num(height))
		for i, ch := range c.Children {
			b := ch.Bounds
			w.line("ffAnchorItem{%s, %s, %s, %s, %s, %s},", kids[i], num(b[0]), num(b[1]), num(b[2]), num(b[3]), kinds.AnchorExpr(ch.Anchor))
		}
		w.line(")")
	case k.Wrap != nil:
		w.line("%s = %s", ref, k.Wrap(c, kids))
	default:
		w.line("%s = %s", ref, w.ctor(k, c))
	}

	if k.Items != nil && !k.Wired(c) {
		field := c.Field() + k.Items.Field
		w.fields = append(w.fields, field+" "+k.Items.Type)
		if lines := k.Lines(c); len(lines) > 0 {
			w.line("f.%s = %s", field, k.Items.Expr(lines))
		}
		w.line("%s(%s, &f.%s)", k.Items.Fill, ref, field)
	}

	var style []string
	for _, p := range k.Props { // table order, not map order: stable output
		raw, ok := c.Props[p.Name]
		if !ok {
			continue
		}
		val, expr, _ := p.Resolve(raw) // validated before
		if p.Type == kinds.Font || p.Type == kinds.Image {
			expr = fmt.Sprintf("fyne.NewStaticResource(%q, %s)", path.Base(val.(string)), w.assetVar(w.asset(val.(string))))
		}
		switch {
		case p.Style:
			style = append(style, p.Field+": "+expr)
		case p.Type == kinds.Bool && p.Code != "":
			if val.(bool) {
				w.line("%s", strings.NewReplacer("{ref}", ref, "{v}", expr).Replace(p.Code))
			}
		case p.Code != "":
			w.line("%s", strings.NewReplacer("{ref}", ref, "{v}", expr).Replace(p.Code))
		case p.Custom:
		case p.Type == kinds.URL:
			w.line("_ = %s.SetURLFromString(%s)", ref, expr)
		default:
			w.line("%s.%s = %s", ref, p.Field, expr)
		}
	}
	if k.Component && (c.Props["width"] != nil || c.Props["height"] != nil) {
		size := k.DefaultSize
		for i, name := range []string{"width", "height"} {
			if v, ok := c.Props[name].(float64); ok {
				size[i] = float32(v)
			}
		}
		w.line("%s.Resize(fyne.NewSize(%s, %s))", ref, num(size[0]), num(size[1]))
	}
	for _, e := range k.Events {
		if m, ok := c.Events[e.Name]; ok && e.Field != "" {
			w.line("%s.%s = f.%s", ref, e.Field, m)
		}
	}

	obj := ref
	if style != nil {
		if k.Frame {
			style = append(style, "Frame: true")
		}
		if backdrop != "" {
			style = append(style, "Backdrop: "+backdrop)
		}
		obj = "ffNewStyleOverride(" + obj + ", &ffStyleOverride{" + strings.Join(style, ", ") + "})"
	}
	if c.ContextMenu != "" {
		obj = "ffNewContextMenu(" + obj + ", f." + c.ContextMenu + ")"
	}
	w.obj[c] = obj
}

// ctor fills the constructor template: {ev:Name} with the handler, {p:name} with the prop value.
func (w *writer) ctor(k *kinds.Kind, c *form.Control) string {
	s := k.Ctor
	for _, e := range k.Events {
		h := "nil"
		if m, ok := c.Events[e.Name]; ok {
			h = "f." + m
		}
		s = strings.ReplaceAll(s, "{ev:"+e.Name+"}", h)
	}
	for _, p := range k.Props {
		v := `""`
		if raw, ok := c.Props[p.Name]; ok {
			_, v, _ = p.Resolve(raw)
		}
		s = strings.ReplaceAll(s, "{p:"+p.Name+"}", v)
	}
	return s
}

// menus emits the entries of a menu list and returns the expressions for them.
// Top-level entries become *fyne.Menu fields, the others *fyne.MenuItem fields.
func (w *writer) menus(items []*form.MenuItem, top bool) []string {
	var out []string
	for _, m := range items {
		if m.Separator {
			out = append(out, "fyne.NewMenuItemSeparator()")
			continue
		}
		ref := "f." + m.Name
		sub := w.menus(m.Items, false)
		if top {
			w.fields = append(w.fields, m.Name+" *fyne.Menu")
			w.line("%s = fyne.NewMenu(%s)", ref, strings.Join(append([]string{strconv.Quote(m.Label)}, sub...), ", "))
			out = append(out, ref)
			continue
		}
		w.fields = append(w.fields, m.Name+" *fyne.MenuItem")
		w.line("%s = fyne.NewMenuItem(%q, nil)", ref, m.Label)
		if m.Handler != "" {
			w.line("%s.Action = f.%s", ref, m.Handler)
		}
		if m.Checked {
			w.line("%s.Checked = true", ref)
		}
		if m.Disabled {
			w.line("%s.Disabled = true", ref)
		}
		if sc, _ := kinds.ShortcutExpr(m.Shortcut); sc != "" {
			w.line("%s.Shortcut = %s", ref, sc)
		}
		if len(sub) > 0 {
			w.line("%s.ChildMenu = fyne.NewMenu(\"\", %s)", ref, strings.Join(sub, ", "))
		}
		out = append(out, ref)
	}
	return out
}

func hasShortcut(items []*form.MenuItem) bool {
	for _, m := range items {
		if m.Shortcut != "" || hasShortcut(m.Items) {
			return true
		}
	}
	return false
}

// asset returns the index of the embedded file p, adding it on first use.
func (w *writer) asset(p string) int {
	for i, q := range w.assets {
		if q == p {
			return i
		}
	}
	w.assets = append(w.assets, p)
	return len(w.assets) - 1
}

func num(v float32) string { return strconv.FormatFloat(float64(v), 'g', -1, 32) }
