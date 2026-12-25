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
	// Backdrop is the background this control stands on, if a container around it has one.
	Backdrop color.Color
	card     bool // the control is a Card, which fills itself with the theme's background
}

// NewStyleOverride wraps obj so it is drawn with s.
func NewStyleOverride(obj fyne.CanvasObject, s *StyleOverride) fyne.CanvasObject {
	if b, ok := obj.(*widget.Button); ok && b.Importance == widget.LowImportance {
		s.Background = nil // Fyne does not draw it, so it must not decide the text colour
	}
	_, s.card = obj.(*widget.Card)
	out := fyne.CanvasObject(container.NewThemeOverride(obj, s))
	if s.Frame && (s.Background != nil || s.Border != nil || s.BorderWidth > 0 || s.Radius > 0) {
		r := canvas.NewRectangle(color.Transparent)
		if s.Background != nil {
			r.FillColor = s.Background
		}
		r.StrokeColor, r.StrokeWidth, r.CornerRadius = s.Border, s.BorderWidth, s.Radius
		if r.StrokeColor != nil && r.StrokeWidth == 0 {
			r.StrokeWidth = 1
		}
		out = container.NewStack(r, out)
	}
	return out
}

// Restyle applies the styles in o again once everything has its size: Fyne creates tab titles only then,
// and it never styles tab pages that are not shown. th is the style around o, or nil.
func Restyle(o fyne.CanvasObject, th fyne.Theme) {
	switch t := o.(type) {
	case *container.ThemeOverride:
		t.Refresh()
		Restyle(t.Content, t.Theme)
	case *container.AppTabs:
		for i, it := range t.Items {
			if th != nil && i != t.SelectedIndex() {
				container.NewThemeOverride(it.Content, th) // styles the page; the wrapper itself is not needed
			}
			Restyle(it.Content, th)
		}
	case *fyne.Container:
		for _, c := range t.Objects {
			Restyle(c, th)
		}
	case *widget.Card:
		Restyle(t.Content, th)
	case *container.Scroll:
		Restyle(t.Content, th)
	case *container.Split:
		Restyle(t.Leading, th)
		Restyle(t.Trailing, th)
	case *ContextMenu:
		Restyle(t.Content, th)
	}
}

func (s *StyleOverride) base() fyne.Theme { return fyne.CurrentApp().Settings().Theme() }

// variant picks the light or dark theme colours by the background they are drawn on, so text on a
// light background stays readable when the system is dark, and the other way round.
func (s *StyleOverride) variant(v fyne.ThemeVariant) fyne.ThemeVariant {
	if s.Background == nil && s.Backdrop == nil {
		return v
	}
	r, g, b, _ := s.base().Color(theme.ColorNameBackground, v).RGBA()
	for _, c := range []color.Color{s.Backdrop, s.Background} { // see-through colours let the one behind shine through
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
		if s.Background == nil && s.Backdrop == nil {
			v = fixed
		}
	}
	switch {
	case s.TextColor != nil && (n == theme.ColorNameForeground || n == theme.ColorNameHyperlink ||
		n == theme.ColorNameForegroundOnPrimary || n == theme.ColorNameForegroundOnError ||
		n == theme.ColorNameForegroundOnSuccess || n == theme.ColorNameForegroundOnWarning):
		return s.TextColor
	case s.Primary != nil && (n == theme.ColorNamePrimary || n == theme.ColorNameFocus):
		return s.Primary
	case !s.Frame && s.Background != nil && (n == theme.ColorNameButton || n == theme.ColorNameInputBackground):
		return s.Background
	case s.card && s.Background != nil && n == theme.ColorNameBackground:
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
	c := &ContextMenu{Content: content, Menu: menu}
	c.ExtendBaseWidget(c)
	return c
}

func (c *ContextMenu) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(c.Content)
}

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
