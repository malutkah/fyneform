package kinds

import (
	"fmt"
	"go/token"
	"image/color"
	"io/fs"
	"net/url"
	"path"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"

	"fyneform/internal/form"
	"fyneform/internal/rt"
)

// Resolve turns a JSON property value into the typed value for the renderer and the Go
// expression for the generator. URL values return the raw string as expr; the generator parses it.
func (p *Prop) Resolve(raw any) (val any, expr string, err error) {
	bad := func() (any, string, error) {
		return nil, "", fmt.Errorf("property %q: expected %s, got %T", p.Name, p.Type, raw)
	}
	switch p.Type {
	case String, Text:
		s, ok := raw.(string)
		if !ok {
			return bad()
		}
		return s, strconv.Quote(s), nil
	case Bool:
		b, ok := raw.(bool)
		if !ok {
			return bad()
		}
		return b, strconv.FormatBool(b), nil
	case Float:
		f, ok := raw.(float64)
		if !ok {
			return bad()
		}
		return f, strconv.FormatFloat(f, 'g', -1, 64), nil
	case Strings:
		list, ok := raw.([]any)
		if !ok {
			return bad()
		}
		vals := make([]string, len(list))
		quoted := make([]string, len(list))
		for i, v := range list {
			s, ok := v.(string)
			if !ok {
				return bad()
			}
			vals[i], quoted[i] = s, strconv.Quote(s)
		}
		return vals, "[]string{" + strings.Join(quoted, ", ") + "}", nil
	case Enum:
		s, ok := raw.(string)
		if !ok {
			return bad()
		}
		for _, e := range p.Enum {
			if e.Name == s {
				return e.Value, e.Expr, nil
			}
		}
		return nil, "", fmt.Errorf("property %q: unknown value %q", p.Name, s)
	case Color:
		s, _ := raw.(string)
		c, ok := parseHex(s)
		if !ok {
			return nil, "", fmt.Errorf("property %q: expected a colour like #1E88E5, got %v", p.Name, raw)
		}
		return c, fmt.Sprintf("color.NRGBA{R: %d, G: %d, B: %d, A: %d}", c.R, c.G, c.B, c.A), nil
	case Font, Image:
		s, _ := raw.(string)
		ext := strings.ToLower(path.Ext(s))
		exts, example := ".ttf .otf", "fonts/Inter.ttf"
		if p.Type == Image {
			exts, example = ".png .jpg .jpeg .svg", "assets/logo.png"
		}
		// go:embed only takes clean relative paths inside the package folder.
		if !fs.ValidPath(s) || ext == "" || !strings.Contains(exts+" ", ext+" ") {
			return nil, "", fmt.Errorf("property %q: %q must be a %s file inside the form's folder, like %s", p.Name, raw, exts, example)
		}
		return s, strconv.Quote(s), nil
	case Icon:
		s, _ := raw.(string)
		if r := iconResource(s); r != nil {
			return r, iconExpr(s), nil
		}
		return nil, "", fmt.Errorf("property %q: %v is not a Fyne theme icon", p.Name, raw)
	case URL:
		s, ok := raw.(string)
		if !ok {
			return bad()
		}
		u, err := url.Parse(s)
		if err != nil {
			return nil, "", fmt.Errorf("property %q: %w", p.Name, err)
		}
		return u, strconv.Quote(s), nil
	}
	return nil, "", fmt.Errorf("property %q: unknown type %s", p.Name, p.Type)
}

// parseHex reads #RRGGBB or #RRGGBBAA.
func parseHex(s string) (color.NRGBA, bool) {
	if (len(s) != 7 && len(s) != 9) || s[0] != '#' {
		return color.NRGBA{}, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return color.NRGBA{}, false
	}
	if len(s) == 7 {
		v = v<<8 | 0xff
	}
	return color.NRGBA{R: uint8(v >> 24), G: uint8(v >> 16), B: uint8(v >> 8), A: uint8(v)}, true
}

// Apply sets a resolved value on a widget via reflection, following dotted field paths,
// or calls the prop's setter.
func (p *Prop) Apply(obj any, val any) {
	if p.Set != nil {
		p.Set(obj.(fyne.CanvasObject), val)
		return
	}
	v := reflect.ValueOf(obj).Elem()
	for _, f := range strings.Split(p.Field, ".") {
		v = v.FieldByName(f)
	}
	nv := reflect.ValueOf(val)
	if nv.Type() != v.Type() {
		nv = nv.Convert(v.Type())
	}
	v.Set(nv)
}

// Validate checks names, types, properties and handlers before anything is generated or rendered.
func Validate(f *form.Form) error {
	var errs []string
	fail := func(format string, a ...any) { errs = append(errs, fmt.Sprintf(format, a...)) }

	if !form.IsIdent(f.Name) {
		fail("form name %q is not a valid Go identifier", f.Name)
	}
	if !form.IsIdent(f.Package) {
		fail("package %q is not a valid Go identifier", f.Package)
	}
	if f.Size.W <= 0 || f.Size.H <= 0 {
		fail("form size must be positive")
	}
	if f.Theme != "" && f.Theme != "light" && f.Theme != "dark" {
		fail("theme %q must be light, dark or left out", f.Theme)
	}
	checkEvents := func(owner string, k *Kind, evs map[string]string) {
		own := k.Items != nil && !k.Wired(&form.Control{Events: evs})
		for ev, h := range evs {
			if k.Event(ev) == nil {
				fail("%s: unknown event %q", owner, ev)
			}
			if !form.IsIdent(h) {
				fail("%s: handler %q is not a valid Go identifier", owner, h)
			}
		}
		for _, e := range k.Events {
			if e.Required && evs[e.Name] == "" && !own {
				fail("%s: event %s needs a handler, Fyne calls it", owner, e.Name)
			}
		}
	}
	checkEvents("form", &FormKind, f.Events)

	// Every control, dialog and menu entry becomes a field: names must be unique, also as fields.
	seen := map[string]bool{"Window": true}
	field := func(name, fieldName string) {
		switch {
		case !form.IsIdent(name) || token.IsKeyword(name):
			fail("name %q is not a valid Go identifier", name)
		case seen[name] || seen[fieldName]:
			fail("name %q is used twice", name)
		}
		seen[name], seen[fieldName] = true, true
	}

	contextMenus := map[string]bool{}
	for _, m := range f.Menus {
		contextMenus[m.Name] = true
	}
	var menu func(owner string, ms []*form.MenuItem, top bool)
	menu = func(owner string, ms []*form.MenuItem, top bool) {
		for _, m := range ms {
			if m.Separator {
				if top || m.Name != "" || len(m.Items) > 0 {
					fail("%s: a separator has no name and no entries", owner)
				}
				continue
			}
			field(m.Name, m.Name)
			if m.Handler != "" && !form.IsIdent(m.Handler) {
				fail("%s: handler %q is not a valid Go identifier", m.Name, m.Handler)
			}
			if _, err := ShortcutExpr(m.Shortcut); err != nil {
				fail("%s: %v", m.Name, err)
			}
			menu(m.Name, m.Items, false)
		}
	}
	menu("main menu", f.MainMenu, true)
	menu("context menu", f.Menus, true)

	for _, c := range f.Components {
		k := Get(c.Type)
		if !IsControl(k) || !k.Component {
			fail("%s: %q is not a dialog", c.Name, c.Type)
			continue
		}
		field(c.Name, c.Field())
		checkProps(c, k, fail)
		checkEvents(c.Name, k, c.Events)
	}

	if f.Root == nil {
		fail("form has no root control")
		return joinErrs(errs)
	}
	if f.Root.Type != "Panel" {
		fail("root must be a Panel")
	}
	f.Root.Walk(func(c, parent *form.Control) {
		k := Get(c.Type)
		if !IsControl(k) || k.Component {
			fail("%s: unknown type %q", c.Name, c.Type)
			return
		}
		field(c.Name, c.Field())
		if k.Items != nil && !k.Wired(c) {
			field(c.Name+k.Items.Field, c.Field()+k.Items.Field)
		}
		switch {
		case len(c.Children) > 0 && !k.Container:
			fail("%s: a %s cannot have children", c.Name, c.Type)
		case k.MaxChildren > 0 && len(c.Children) > k.MaxChildren:
			fail("%s: a %s holds at most %d controls", c.Name, c.Type, k.MaxChildren)
		}
		var pk *Kind
		if parent != nil {
			pk = Get(parent.Type)
		}
		if k.ParentKind != "" && (pk == nil || pk.Name != k.ParentKind) {
			fail("%s: a %s can only be inside a %s", c.Name, c.Type, k.ParentKind)
		}
		if pk != nil && pk.ChildKind != "" && k.Name != pk.ChildKind {
			fail("%s: only a %s can be inside a %s", c.Name, pk.ChildKind, pk.Name)
		}
		if pk != nil && pk.Slots != nil {
			if !slices.Contains(pk.Slots, c.Slot) {
				fail("%s: choose a region of %s (%s)", c.Name, parent.Name, strings.Join(pk.Slots, ", "))
			}
			for _, sib := range parent.Children {
				if sib != c && sib.Slot == c.Slot && sib.Slot != "" {
					fail("%s: region %q of %s is taken by %s", c.Name, c.Slot, parent.Name, sib.Name)
					break
				}
			}
		} else if c.Slot != "" {
			fail("%s: a region only applies inside a Border", c.Name)
		}
		if pk != nil && pk.Anchor {
			if c.Bounds == nil {
				fail("%s: children of a Panel need bounds", c.Name)
			} else if c.Bounds[2] < 0 || c.Bounds[3] < 0 {
				fail("%s: negative size", c.Name)
			}
		}
		for _, a := range c.Anchor {
			if _, ok := anchorBits[a]; !ok {
				fail("%s: unknown anchor %q", c.Name, a)
			}
		}
		if c.ContextMenu != "" {
			if !k.ContextMenu {
				fail("%s: a %s cannot have a context menu", c.Name, c.Type)
			} else if !contextMenus[c.ContextMenu] {
				fail("%s: there is no context menu %q", c.Name, c.ContextMenu)
			}
		}
		checkProps(c, k, fail)
		checkEvents(c.Name, k, c.Events)
	})
	return joinErrs(errs)
}

func checkProps(c *form.Control, k *Kind, fail func(string, ...any)) {
	for name, raw := range c.Props {
		p := k.Prop(name)
		if p == nil {
			fail("%s: unknown property %q", c.Name, name)
			continue
		}
		if _, _, err := p.Resolve(raw); err != nil {
			fail("%s: %v", c.Name, err)
		}
	}
}

func joinErrs(errs []string) error {
	if len(errs) == 0 {
		return nil
	}
	return fmt.Errorf("%s", strings.Join(errs, "\n"))
}

var anchorBits = map[string]uint8{"top": rt.AnchorTop, "bottom": rt.AnchorBottom, "left": rt.AnchorLeft, "right": rt.AnchorRight, "none": 0}

// AnchorMask converts anchor names to the rt bit mask; nil means top+left.
func AnchorMask(names []string) uint8 {
	if names == nil {
		return anchorBits["top"] | anchorBits["left"]
	}
	var m uint8
	for _, n := range names {
		m |= anchorBits[n]
	}
	return m
}

// AnchorExpr is AnchorMask as Go source using the generated ff constants.
func AnchorExpr(names []string) string {
	if names == nil {
		names = []string{"top", "left"}
	}
	var parts []string
	for _, n := range names {
		if n != "none" {
			parts = append(parts, "ffAnchor"+strings.ToUpper(n[:1])+n[1:])
		}
	}
	if len(parts) == 0 {
		return "0"
	}
	return strings.Join(parts, " | ")
}

var modifiers = map[string]string{
	"mod": "fyne.KeyModifierShortcutDefault", "cmd": "fyne.KeyModifierShortcutDefault",
	"ctrl": "fyne.KeyModifierControl", "shift": "fyne.KeyModifierShift",
	"alt": "fyne.KeyModifierAlt", "super": "fyne.KeyModifierSuper",
}

var namedKeys = map[string]string{
	"delete": "Delete", "escape": "Escape", "esc": "Escape", "return": "Return", "enter": "Return",
	"space": "Space", "tab": "Tab", "backspace": "BackSpace", "insert": "Insert", "home": "Home", "end": "End",
	"pageup": "Prior", "pagedown": "Next", "up": "Up", "down": "Down", "left": "Left", "right": "Right",
}

// ShortcutExpr turns "Mod+Shift+S" into a desktop.CustomShortcut expression. Empty gives "".
// Mod is Cmd on macOS and Ctrl elsewhere.
func ShortcutExpr(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	parts := strings.Split(s, "+")
	key := strings.TrimSpace(parts[len(parts)-1])
	var mods []string
	for _, m := range parts[:len(parts)-1] {
		e, ok := modifiers[strings.ToLower(strings.TrimSpace(m))]
		if !ok {
			return "", fmt.Errorf("shortcut %q: unknown modifier %q (use Mod, Ctrl, Shift, Alt, Super)", s, m)
		}
		mods = append(mods, e)
	}
	name, ok := namedKeys[strings.ToLower(key)]
	switch {
	case ok:
	case len(key) == 1 && (key[0] >= 'A' && key[0] <= 'Z' || key[0] >= 'a' && key[0] <= 'z' || key[0] >= '0' && key[0] <= '9'):
		name = strings.ToUpper(key)
	case len(key) >= 2 && len(key) <= 3 && (key[0] == 'F' || key[0] == 'f'):
		if n, err := strconv.Atoi(key[1:]); err == nil && n >= 1 && n <= 12 {
			name = "F" + key[1:]
		}
	}
	if name == "" || len(mods) == 0 && len(name) == 1 {
		return "", fmt.Errorf("shortcut %q: write it like Mod+S, Ctrl+Shift+N or F5", s)
	}
	mod := "0"
	if len(mods) > 0 {
		mod = strings.Join(mods, " | ")
	}
	return fmt.Sprintf("&desktop.CustomShortcut{KeyName: fyne.KeyName(%q), Modifier: %s}", name, mod), nil
}
