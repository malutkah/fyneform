package rt

import (
	"image/color"
	"reflect"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// This file is copied into every generated package as fyneform_gen.go (identifiers get an ff prefix),
// and the designer renders with the very same code, so preview and app cannot drift apart.

const (
	AnchorTop uint8 = 1 << iota
	AnchorBottom
	AnchorLeft
	AnchorRight
)

// AnchorItem is one child of a Panel: its design-time bounds and the edges it sticks to.
type AnchorItem struct {
	Obj        fyne.CanvasObject
	X, Y, W, H float32
	A          uint8
}

type AnchorLayout struct {
	Design fyne.Size
	Items  []AnchorItem
}

// NewAnchorPanel lays children out like a WinForms panel: absolute bounds, stretched or moved by anchors.
func NewAnchorPanel(w, h float32, items ...AnchorItem) *fyne.Container {
	objs := make([]fyne.CanvasObject, len(items))
	for i, it := range items {
		objs[i] = it.Obj
	}
	return container.New(&AnchorLayout{Design: fyne.NewSize(w, h), Items: items}, objs...)
}

func (l *AnchorLayout) Layout(_ []fyne.CanvasObject, size fyne.Size) {
	dx, dy := size.Width-l.Design.Width, size.Height-l.Design.Height
	if l.Design.IsZero() { // no reference size known: place children as designed
		dx, dy = 0, 0
	}
	for _, it := range l.Items {
		x, w := AnchorAxis(it.X, it.W, dx, it.A&AnchorLeft != 0, it.A&AnchorRight != 0)
		y, h := AnchorAxis(it.Y, it.H, dy, it.A&AnchorTop != 0, it.A&AnchorBottom != 0)
		it.Obj.Move(fyne.NewPos(x, y))
		it.Obj.Resize(fyne.NewSize(w, h))
	}
}

func (l *AnchorLayout) MinSize([]fyne.CanvasObject) fyne.Size { return l.Design }

// AnchorAxis resolves one axis: both edges stretch, one edge sticks, none keeps the item centred.
func AnchorAxis(pos, size, delta float32, near, far bool) (float32, float32) {
	switch {
	case near && far:
		return pos, size + delta
	case far:
		return pos + delta, size
	case near:
		return pos, size
	default:
		return pos + delta/2, size
	}
}

// FixedTheme draws the app light or dark, whatever the system is set to.
type FixedTheme struct {
	fyne.Theme
	Variant fyne.ThemeVariant
}

func (t *FixedTheme) Color(n fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	return t.Theme.Color(n, t.Variant)
}

// FormTheme returns what t is made of. Every package with forms has its own copy of this type,
// so they recognise each other's by this method.
func (t *FixedTheme) FormTheme() (fyne.Theme, fyne.ThemeVariant) { return t.Theme, t.Variant }

// FixVariant makes the whole app light or dark and keeps the rest of its theme.
func FixVariant(a fyne.App, v fyne.ThemeVariant) {
	th := a.Settings().Theme()
	if f, ok := th.(interface {
		FormTheme() (fyne.Theme, fyne.ThemeVariant)
	}); ok { // set by another window
		inner, old := f.FormTheme()
		if old == v {
			return
		}
		th = inner
	}
	if reflect.TypeOf(th) == reflect.TypeOf(theme.DefaultTheme()) {
		th = theme.DefaultTheme() // theme.LightTheme and DarkTheme are this type too, but ignore the variant
	}
	a.Settings().SetTheme(&FixedTheme{Theme: th, Variant: v})
	for _, w := range a.Driver().AllWindows() { // before Run, Fyne does not redraw them itself
		if c := w.Content(); c != nil {
			c.Refresh()
		}
	}
}

// StyleOverride changes how one control (and everything inside it) is drawn. Fyne widgets take
// colours and sizes from the theme, so the control gets its own theme that changes just these values.
type StyleOverride struct {
	TextSize    float32       // 0 keeps the theme's size
	TextColor   color.Color   // nil keeps the theme's colour
	TextFont    fyne.Resource // nil keeps the theme's font
	Background  color.Color
	Border      color.Color
	BorderWidth float32
	Radius      float32
	Primary     color.Color
	// Frame draws Background, Border and Radius as a rectangle behind the control (labels, containers).
	// Without it they change the control's own button or input colours and corners.
	Frame bool
	// Backdrop is the background this control stands on, if a container around it has one. Restyle keeps it
	// up to date, but Fyne picks some colours only once, when it creates a widget.
	Backdrop color.Color
	card     bool        // the control is a Card, which fills itself with the theme's background
	button   bool        // the control is a Button, whose importance picks the colour it is filled with
	setText  color.Color // set by the app with SetColor; nil keeps TextColor
	setBg    color.Color // set by the app with SetBgColor; nil keeps Background
	around   color.Color // set by the app for a container around the control, which has no text colour itself
}

func (s *StyleOverride) text() color.Color {
	if s.setText != nil {
		return s.setText
	}
	if s.TextColor != nil {
		return s.TextColor
	}
	return s.around
}

func (s *StyleOverride) background() color.Color {
	if s.setBg != nil {
		return s.setBg
	}
	return s.Background
}

// Framed is a control with a style, and the rectangle behind it. It hides together with the control.
type Framed struct {
	widget.BaseWidget
	over  *container.ThemeOverride
	style *StyleOverride
	rect  *canvas.Rectangle
	late  bool // put around the control by the running app, so layouts and the style around it do not know it
}

// NewStyleOverride wraps obj so it is drawn with s.
func NewStyleOverride(obj fyne.CanvasObject, s *StyleOverride) *Framed {
	_, s.card = obj.(*widget.Card)
	_, s.button = obj.(*widget.Button)
	f := &Framed{over: container.NewThemeOverride(obj, s), style: s, rect: canvas.NewRectangle(color.Transparent)}
	f.ExtendBaseWidget(f)
	f.paint()
	return f
}

func (f *Framed) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(container.NewStack(f.rect, f.over))
}

func (f *Framed) Visible() bool { return !f.Hidden && f.over.Content.Visible() }

// Show is called by tabs, which hide the pages that are not selected.
func (f *Framed) Show() {
	f.over.Content.Show()
	f.BaseWidget.Show()
}

func (f *Framed) paint() {
	s, r := f.style, f.rect
	r.FillColor, r.StrokeColor, r.StrokeWidth, r.CornerRadius = color.Transparent, nil, 0, 0
	b, ok := f.over.Content.(*widget.Button)
	flat := ok && b.Importance == widget.LowImportance // Fyne does not fill these buttons
	if bg := s.background(); bg != nil && (s.Frame || flat) {
		r.FillColor, r.CornerRadius = bg, s.Size(theme.SizeNameInputRadius)
	}
	if s.Frame {
		r.StrokeColor, r.StrokeWidth, r.CornerRadius = s.Border, s.BorderWidth, s.Radius
		if r.StrokeColor != nil && r.StrokeWidth == 0 {
			r.StrokeWidth = 1
		}
	}
	r.Hidden = r.FillColor == color.Transparent && r.StrokeColor == nil && r.StrokeWidth == 0 && r.CornerRadius == 0 // even an empty one takes a pixel
	r.Refresh()
}

// restyle draws the control, and everything in it, with its current style.
func (f *Framed) restyle() {
	f.paint()
	f.over.Refresh()
	Restyle(f.over.Content, f.style)
}

// newLate wraps obj while the app runs.
func newLate(obj fyne.CanvasObject, s *StyleOverride) *Framed {
	switch obj.(type) {
	case *widget.Button, *widget.Entry, *widget.Select, *widget.SelectEntry: // these fill themselves
	default:
		s.Frame = true
	}
	f := NewStyleOverride(obj, s)
	f.late = true
	return f
}

// Restyle applies the styles in o again once everything has its size: Fyne creates tab titles only then,
// and it never styles tab pages that are not shown. outer is the style around o, or nil.
func Restyle(o fyne.CanvasObject, outer *StyleOverride) {
	switch t := o.(type) {
	case *Framed:
		if outer == nil {
			outer = &StyleOverride{}
		}
		s := t.style
		s.Backdrop = outer.Backdrop
		if bg := outer.background(); bg != nil {
			if _, _, _, a := bg.RGBA(); a >= 0x8000 { // a mostly see-through one shows what is behind it
				s.Backdrop = bg
			}
		}
		s.around = outer.setText
		if s.around == nil && outer.TextColor == nil {
			s.around = outer.around
		}
		if t.late {
			s.TextSize, s.TextColor, s.TextFont, s.Primary = outer.TextSize, outer.TextColor, outer.TextFont, outer.Primary
			if outer.setText != nil {
				s.TextColor = nil
			}
		}
		t.restyle()
		return
	case *container.AppTabs:
		added := false
		for _, it := range t.Items {
			if _, ok := it.Content.(*Framed); !ok && outer != nil {
				it.Content, added = newLate(it.Content, &StyleOverride{}), true // follows the style of the tabs
			}
		}
		if added {
			t.Refresh()
		}
	}
	for _, c := range Children(o) {
		Restyle(*c, outer)
	}
}

// Children returns where o keeps the controls in it.
func Children(o fyne.CanvasObject) (out []*fyne.CanvasObject) {
	switch t := o.(type) {
	case *Framed:
		return []*fyne.CanvasObject{&t.over.Content}
	case *container.AppTabs:
		for _, it := range t.Items {
			out = append(out, &it.Content)
		}
	case *fyne.Container:
		for i := range t.Objects {
			out = append(out, &t.Objects[i])
		}
	case *widget.Card:
		return []*fyne.CanvasObject{&t.Content}
	case *container.Scroll:
		return []*fyne.CanvasObject{&t.Content}
	case *container.Split:
		return []*fyne.CanvasObject{&t.Leading, &t.Trailing}
	case *container.ThemeOverride: // only the app's own ones: ours are in a Framed
		return []*fyne.CanvasObject{&t.Content}
	case *ContextMenu:
		return Children(t.Content)
	}
	return out
}

// FormColors gives a form the methods to change colours while the app runs.
type FormColors struct{ win fyne.Window }

// SetColor changes the text colour of a control and of what is in it: "#rrggbb", or "#rrggbbaa" for a
// see-through one. "" brings back the colour from the designer. The control then stands in a frame of its own:
// hide it with Hide, because Remove of its container and Move of the control no longer work.
func (f FormColors) SetColor(control fyne.CanvasObject, hex string) {
	Recolor(f.win, control, hex, func(s *StyleOverride, c color.Color) { s.setText = c })
}

// SetBgColor changes the background of a control, with the same colours as SetColor.
func (f FormColors) SetBgColor(control fyne.CanvasObject, hex string) {
	Recolor(f.win, control, hex, func(s *StyleOverride, c color.Color) { s.setBg = c })
}

// Recolor lets set change the style of o. A control without a style gets one, and with it a Framed around it.
func Recolor(w fyne.Window, o fyne.CanvasObject, hex string, set func(*StyleOverride, color.Color)) {
	var c color.Color
	if hex != "" {
		rgba, ok := ParseHex(hex)
		if !ok {
			fyne.LogError("not a colour like #1E88E5 or #1E88E580: "+strconv.Quote(hex), nil)
			return
		}
		c = rgba
	}
	content := w.Content()
	slot, parent, outer := FindControl(&content, nil, o, nil)
	if slot == nil {
		fyne.LogError("cannot change the colour of a control that is not in the window", nil)
		return
	}
	if f, ok := parent.(*Framed); ok {
		set(f.style, c)
		f.restyle()
		return
	}

	s := &StyleOverride{}
	set(s, c)
	pos, size := o.Position(), o.Size()
	f := newLate(o, s)
	f.Move(pos)
	f.Resize(size)
	*slot = f
	switch p := parent.(type) {
	case nil:
		focused := w.Canvas().Focused()
		w.SetContent(f)
		if focused != nil {
			w.Canvas().Focus(focused)
		}
	case *fyne.Container:
		if _, ok := p.Layout.(*LateLayout); !ok && p.Layout != nil {
			p.Layout = &LateLayout{p.Layout}
		}
		if p.Layout != nil {
			p.Layout.Layout(p.Objects, p.Size())
		}
		canvas.Refresh(p) // p.Refresh would draw every control in it again, which is slow
	default:
		p.Refresh()
	}
	Restyle(f, outer)
}

// FindControl returns where o is kept, looking in slot and below, what keeps it there and the style around it.
func FindControl(slot *fyne.CanvasObject, parent, o fyne.CanvasObject, outer *StyleOverride) (*fyne.CanvasObject, fyne.CanvasObject, *StyleOverride) {
	if *slot == o {
		return slot, parent, outer
	}
	if f, ok := (*slot).(*Framed); ok {
		outer = f.style
	}
	for _, c := range Children(*slot) {
		if s, p, st := FindControl(c, *slot, o, outer); s != nil {
			return s, p, st
		}
	}
	return nil, nil, nil
}

// LateLayout is the layout of a container in which the app gave a control a style. It shows Inner the control
// without the Framed around it, because layouts like Border know their controls one by one.
type LateLayout struct{ Inner fyne.Layout }

func (l *LateLayout) bare(objs []fyne.CanvasObject) []fyne.CanvasObject {
	out := make([]fyne.CanvasObject, len(objs))
	for i, o := range objs {
		out[i] = o
		if f, ok := o.(*Framed); ok && f.late {
			out[i] = f.over.Content
		}
	}
	return out
}

func (l *LateLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	for _, o := range objs {
		if f, ok := o.(*Framed); ok && f.late {
			f.MinSize() // Fyne forgets widgets hidden for a minute; this creates them again in the colours of f
		}
	}
	return l.Inner.MinSize(l.bare(objs))
}

func (l *LateLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	bare := l.bare(objs)
	for i, o := range objs { // Inner may leave hidden controls where they are
		if bare[i] != o {
			bare[i].Move(o.Position())
		}
	}
	l.Inner.Layout(bare, size)
	for i, o := range objs {
		if bare[i] != o {
			o.Move(bare[i].Position())
			o.Resize(bare[i].Size())
			bare[i].Move(fyne.Position{})
		}
	}
}

// ParseHex reads #RRGGBB or #RRGGBBAA.
func ParseHex(s string) (color.NRGBA, bool) {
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

func (s *StyleOverride) base() fyne.Theme { return fyne.CurrentApp().Settings().Theme() }

// variant picks the light or dark theme colours by the background they are drawn on, so text on a
// light background stays readable when the system is dark, and the other way round.
func (s *StyleOverride) variant(v fyne.ThemeVariant) fyne.ThemeVariant {
	if s.background() == nil && s.Backdrop == nil {
		return v
	}
	r, g, b, _ := s.base().Color(theme.ColorNameBackground, v).RGBA()
	for _, c := range []color.Color{s.Backdrop, s.background()} { // see-through colours let the one behind shine through
		if c != nil {
			cr, cg, cb, ca := c.RGBA()
			r, g, b = cr+r*(0xffff-ca)/0xffff, cg+g*(0xffff-ca)/0xffff, cb+b*(0xffff-ca)/0xffff
		}
	}
	if 299*r+587*g+114*b > 150*257*1000 {
		return theme.VariantLight
	}
	return theme.VariantDark
}

func (s *StyleOverride) Color(n fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	v = s.variant(v)
	base := s.base()
	if f, ok := base.(interface {
		FormTheme() (fyne.Theme, fyne.ThemeVariant)
	}); ok { // variant has asked it already; from here on the background decides
		inner, fixed := f.FormTheme()
		base = inner
		if s.background() == nil && s.Backdrop == nil {
			v = fixed
		}
	}
	switch text, bg := s.text(), s.background(); {
	case text != nil && (n == theme.ColorNameForeground || n == theme.ColorNameHyperlink ||
		n == theme.ColorNameForegroundOnPrimary || n == theme.ColorNameForegroundOnError ||
		n == theme.ColorNameForegroundOnSuccess || n == theme.ColorNameForegroundOnWarning):
		return text
	case s.button && bg != nil && (n == theme.ColorNamePrimary || n == theme.ColorNameError ||
		n == theme.ColorNameSuccess || n == theme.ColorNameWarning):
		return bg
	case s.button && bg != nil && (n == theme.ColorNameForegroundOnPrimary || n == theme.ColorNameForegroundOnError ||
		n == theme.ColorNameForegroundOnSuccess || n == theme.ColorNameForegroundOnWarning):
		return base.Color(theme.ColorNameForeground, v)
	case s.Primary != nil && (n == theme.ColorNamePrimary || n == theme.ColorNameFocus):
		return s.Primary
	case !s.Frame && bg != nil && (n == theme.ColorNameButton || n == theme.ColorNameInputBackground):
		return bg
	case s.card && bg != nil && n == theme.ColorNameBackground:
		return color.Transparent // a Card would cover the rectangle behind it
	case !s.Frame && s.Border != nil && n == theme.ColorNameInputBorder:
		return s.Border
	}
	return base.Color(n, v)
}

func (s *StyleOverride) Font(ts fyne.TextStyle) fyne.Resource {
	if s.TextFont != nil && !ts.Monospace && !ts.Symbol {
		return s.TextFont
	}
	return s.base().Font(ts)
}

func (s *StyleOverride) Icon(n fyne.ThemeIconName) fyne.Resource { return s.base().Icon(n) }

func (s *StyleOverride) Size(n fyne.ThemeSizeName) float32 {
	switch {
	case s.TextSize > 0 && n == theme.SizeNameText:
		return s.TextSize
	case !s.Frame && s.BorderWidth > 0 && n == theme.SizeNameInputBorder:
		return s.BorderWidth
	case !s.Frame && s.Radius > 0 && (n == theme.SizeNameInputRadius || n == theme.SizeNameSelectionRadius):
		return s.Radius
	}
	return s.base().Size(n)
}

// ContextMenu shows Menu when its content is right-clicked. Left clicks still reach the content.
type ContextMenu struct {
	widget.BaseWidget
	Content fyne.CanvasObject
	Menu    *fyne.Menu
}

func NewContextMenu(content fyne.CanvasObject, menu *fyne.Menu) *ContextMenu {
	c := &ContextMenu{Content: container.NewStack(content), Menu: menu} // the Stack lets Recolor replace the content
	c.ExtendBaseWidget(c)
	return c
}

func (c *ContextMenu) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(c.Content)
}

// MinSize keeps the space of a hidden control.
func (c *ContextMenu) MinSize() fyne.Size { return c.Content.(*fyne.Container).Objects[0].MinSize() }

func (c *ContextMenu) TappedSecondary(e *fyne.PointEvent) {
	widget.ShowPopUpMenuAtPosition(c.Menu, fyne.CurrentApp().Driver().CanvasForObject(c), e.AbsolutePosition)
}

// NewSelect is Fyne's Select with its own placeholder. The constructor in Fyne looks up
// "(Select one)", which no translation has, and logs an error.
func NewSelect() *widget.Select {
	s := &widget.Select{PlaceHolder: "(Auswählen)"}
	s.ExtendBaseWidget(s)
	return s
}

// FillList shows items in l. To change them later, change the slice and call l.Refresh.
func FillList(l *widget.List, items *[]string) {
	l.Length = func() int { return len(*items) }
	l.CreateItem = func() fyne.CanvasObject { return widget.NewLabel("") }
	l.UpdateItem = func(id widget.ListItemID, o fyne.CanvasObject) { o.(*widget.Label).SetText(EntryAt(*items, id)) }
}

// FillGrid shows items as tiles, all as wide as the longest one.
func FillGrid(g *widget.GridWrap, items *[]string) {
	tile, recount := "", false
	g.Length = func() int {
		if recount { // the tile width changed, but Fyne counts the columns only in Resize
			recount = false
			g.Resize(g.Size())
		}
		return len(*items)
	}
	g.CreateItem = func() fyne.CanvasObject {
		if l := LongestEntry(*items); l != tile {
			tile, recount = l, true
		}
		return widget.NewLabel(tile)
	}
	g.UpdateItem = func(id widget.GridWrapItemID, o fyne.CanvasObject) { o.(*widget.Label).SetText(EntryAt(*items, id)) }
}

// FillTable shows rows; rows may differ in length. Fyne stays blank if rows go away while it is scrolled
// down: then also call t.ScrollToOffset(fyne.Position{}).
func FillTable(t *widget.Table, rows *[][]string) {
	t.Length = func() (int, int) {
		cols := 0
		for _, r := range *rows {
			cols = max(cols, len(r))
		}
		return len(*rows), cols
	}
	t.CreateCell = func() fyne.CanvasObject {
		l := ""
		for _, r := range *rows {
			l = LongestEntry([]string{l, LongestEntry(r)})
		}
		return widget.NewLabel(l)
	}
	t.UpdateCell = func(id widget.TableCellID, o fyne.CanvasObject) {
		var row []string
		if id.Row >= 0 && id.Row < len(*rows) {
			row = (*rows)[id.Row]
		}
		o.(*widget.Label).SetText(EntryAt(row, id.Col))
	}
}

// FillTree shows one node per string; two leading spaces put a node below the one before it.
// A node's id is its index in nodes, and so is what is open: after changing nodes call t.OpenAllBranches,
// which also refreshes.
func FillTree(t *widget.Tree, nodes *[]string) {
	depth := func(i int) int { return len((*nodes)[i]) - len(strings.TrimLeft((*nodes)[i], " ")) }
	t.ChildUIDs = func(id widget.TreeNodeID) []widget.TreeNodeID {
		var out []widget.TreeNodeID
		from, parent, level := 0, -1, -1
		if id != "" {
			i, err := strconv.Atoi(id)
			if err != nil || i >= len(*nodes) {
				return nil
			}
			from, parent = i+1, depth(i)
		}
		for i := from; i < len(*nodes) && depth(i) > parent; i++ {
			if level < 0 || depth(i) <= level { // deeper ones belong to a child
				out, level = append(out, strconv.Itoa(i)), depth(i)
			}
		}
		return out
	}
	t.IsBranch = func(id widget.TreeNodeID) bool {
		if id == "" {
			return true
		}
		i, err := strconv.Atoi(id)
		return err == nil && i+1 < len(*nodes) && depth(i+1) > depth(i)
	}
	t.CreateNode = func(bool) fyne.CanvasObject { return widget.NewLabel("") }
	t.UpdateNode = func(id widget.TreeNodeID, _ bool, o fyne.CanvasObject) {
		i, err := strconv.Atoi(id)
		if err != nil {
			i = -1
		}
		o.(*widget.Label).SetText(strings.TrimSpace(EntryAt(*nodes, i)))
	}
	t.OpenAllBranches()
}

// EntryAt returns "" for an entry that is gone: Fyne may still ask for it until the next Refresh.
func EntryAt(items []string, i int) string {
	if i < 0 || i >= len(items) {
		return ""
	}
	return items[i]
}

// LongestEntry returns the entry that is widest when drawn.
func LongestEntry(items []string) string {
	l, width := "", float32(0)
	for _, s := range items {
		if w := fyne.MeasureText(s, theme.TextSize(), fyne.TextStyle{}).Width; w > width {
			l, width = s, w
		}
	}
	return l
}

// AddMenuShortcuts makes the keyboard shortcuts of menu entries work inside the window.
// The macOS menu bar handles them itself; elsewhere Fyne only shows them.
func AddMenuShortcuts(w fyne.Window, menus ...*fyne.Menu) {
	var add func(items []*fyne.MenuItem)
	add = func(items []*fyne.MenuItem) {
		for _, it := range items {
			if it.ChildMenu != nil {
				add(it.ChildMenu.Items)
			}
			if it.Shortcut == nil {
				continue
			}
			item := it
			w.Canvas().AddShortcut(it.Shortcut, func(fyne.Shortcut) {
				if !item.Disabled && item.Action != nil {
					item.Action()
				}
			})
		}
	}
	for _, m := range menus {
		add(m.Items)
	}
}

// DialogWindow is the window a dialog gets as its parent. Dialogs shown over it have a grip in the
// corner to drag them larger. Fyne has none and keeps the popup of a dialog to itself, but it
// adds the popup to the overlays of this window's canvas.
type DialogWindow struct{ fyne.Window }

func (w DialogWindow) Canvas() fyne.Canvas { return DialogCanvas{w.Window.Canvas()} }

// RunNative is what Fyne asks the parent window for in a Flatpak.
func (w DialogWindow) RunNative(f func(any)) {
	if n, ok := w.Window.(interface{ RunNative(func(any)) }); ok {
		n.RunNative(f)
	}
}

type DialogCanvas struct{ fyne.Canvas }

func (c DialogCanvas) Overlays() fyne.OverlayStack { return DialogOverlays{c.Canvas.Overlays()} }

type DialogOverlays struct{ fyne.OverlayStack }

func (s DialogOverlays) Add(overlay fyne.CanvasObject) {
	// Last, while the dialog is still at 0,0: CreateRenderer takes any other position as chosen by hand,
	// and then Fyne no longer centres the dialog when the window changes.
	defer s.OverlayStack.Add(overlay)
	w, ok := overlay.(fyne.Widget)
	if !ok {
		return
	}
	objs := w.CreateRenderer().Objects()
	if len(objs) != 2 { // only modal popups have a background, and only they are dialogs
		return
	}
	p, ok := objs[1].(*widget.PopUp)
	if !ok {
		return
	}
	c, ok := p.Content.(*fyne.Container)
	if !ok {
		return
	}
	l, ok := c.Layout.(*DialogGripLayout)
	if !ok { // shown for the first time
		l = &DialogGripLayout{inner: c.Layout, grip: &DialogGrip{popup: p}}
		l.grip.Resource = theme.NewColoredResource(fyne.NewStaticResource("grip.svg", []byte(
			`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><path d="M14 5 L14 6.5 L6.5 14 L5 14 Z M14 10 L14 11.5 L11.5 14 L10 14 Z"/></svg>`)), theme.ColorNamePlaceHolder)
		l.grip.ExtendBaseWidget(l.grip)
		c.Layout = l
		c.Add(l.grip)
	}
	l.grip.overlay = overlay
	c.Refresh()
}

// DialogGripLayout is the layout of a dialog, with the grip as last object in the corner.
// A narrow strip at the bottom is left to it, or it would lie on the button of a file dialog.
type DialogGripLayout struct {
	inner fyne.Layout // the dialog's own
	grip  *DialogGrip
}

func (l *DialogGripLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	return l.inner.MinSize(objs[:len(objs)-1]).AddWidthHeight(0, 12)
}

func (l *DialogGripLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	l.inner.Layout(objs[:len(objs)-1], size.SubtractWidthHeight(0, 12))
	l.grip.Resize(fyne.NewSquareSize(16))
	l.grip.Move(fyne.NewPos(size.Width-16, size.Height-16))
	// Fyne centres a dialog only when it appears and when the window changes, not when the dialog does.
	if area := l.grip.area(); !area.IsZero() && l.grip.popup.Visible() {
		l.grip.popup.Move(fyne.NewPos((area.Width-size.Width)/2, (area.Height-size.Height)/2))
	}
}

// DialogGrip is the corner that resizes a dialog.
type DialogGrip struct {
	widget.Icon
	popup    *widget.PopUp
	overlay  fyne.CanvasObject // fills the window behind the dialog; a new one each time it is shown
	dragging bool
	from     fyne.Position // where the drag started, and how large the dialog was
	size     fyne.Size
}

func (g *DialogGrip) area() fyne.Size {
	if g.overlay == nil {
		return fyne.Size{}
	}
	return g.overlay.Size()
}

// Cursor is not the diagonal one: Fyne has that only since 2.8.
func (g *DialogGrip) Cursor() desktop.Cursor { return desktop.HResizeCursor }

func (g *DialogGrip) Dragged(e *fyne.DragEvent) {
	if !g.dragging {
		g.dragging, g.from, g.size = true, e.AbsolutePosition.Subtract(e.Dragged), g.popup.Content.Size()
	}
	d := e.AbsolutePosition.Subtract(g.from)
	// The dialog stays centred, so it grows on both sides: twice the way keeps the corner at the mouse.
	g.popup.Resize(g.size.AddWidthHeight(2*d.X, 2*d.Y).Max(g.popup.MinSize()).Min(g.area()))
}

func (g *DialogGrip) DragEnd() { g.dragging = false }
