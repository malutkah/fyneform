// Package kinds is the toolbox: every control type with its properties and events.
// One table drives the renderer (via reflection on the real widget) and the code generator,
// so what the designer shows and what the app runs come from the same description.
package kinds

import (
	"image/color"
	"slices"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"fyneform/internal/form"
	"fyneform/internal/rt"
)

type PropType string

const (
	String  PropType = "string"
	Text    PropType = "text" // multi-line string
	Bool    PropType = "bool"
	Float   PropType = "float"
	Strings PropType = "strings"
	Enum    PropType = "enum"
	URL     PropType = "url"
	Color   PropType = "color" // "#RRGGBB" or "#RRGGBBAA"
	Font    PropType = "font"  // .ttf/.otf path relative to the form file; embedded into the app
	Image   PropType = "image" // .png/.jpg/.svg path relative to the form file; embedded into the app
	Icon    PropType = "icon"  // name of a Fyne theme icon
)

type EnumVal struct {
	Name  string `json:"name"`
	Expr  string `json:"-"` // Go expression for the generator
	Value any    `json:"-"` // typed value for the renderer
}

type Prop struct {
	Name    string    `json:"name"`
	Field   string    `json:"-"` // widget struct field, dotted for nested (TextStyle.Bold)
	Style   bool      `json:"-"` // Field is on rt.StyleOverride instead of the widget
	Type    PropType  `json:"type"`
	Group   string    `json:"group"`
	Default any       `json:"default,omitempty"`
	Enum    []EnumVal `json:"enum,omitempty"`
	Unit    string    `json:"unit,omitempty"` // shown behind a number
	Min     float64   `json:"min,omitempty"`  // smallest number the designer takes; 0 = no limit
	// Custom props are not assigned to a field: the constructor, the parent container or the
	// preview reads them. Code (with {ref} and {v}) and Set replace the assignment where a setter is needed.
	Custom bool                             `json:"-"`
	Code   string                           `json:"-"`
	Set    func(o fyne.CanvasObject, v any) `json:"-"`
}

type Event struct {
	Name     string `json:"name"`
	Field    string `json:"-"` // callback field on the widget, e.g. OnTapped
	Params   string `json:"params"`
	Results  string `json:"results,omitempty"`
	Body     string `json:"-"`                  // stub body, needed when Results is set
	Required bool   `json:"required,omitempty"` // needed for the control to work; for a kind with Items: all of them or none
}

// Signature is the Go method signature after the name: "(s string) bool".
func (e Event) Signature() string {
	if e.Results == "" {
		return e.Params
	}
	return e.Params + " " + e.Results
}

type Kind struct {
	Name   string `json:"name"`
	Group  string `json:"group"`
	GoType string `json:"goType"`
	// Ctor creates the widget. {ev:Name} is replaced by the handler of that event, {p:name} by a prop value.
	Ctor         string                   `json:"-"`
	New          func() fyne.CanvasObject `json:"-"`
	Props        []Prop                   `json:"props"`
	Events       []Event                  `json:"events"`
	DefaultEvent string                   `json:"defaultEvent,omitempty"`
	DefaultSize  [2]float32               `json:"defaultSize"`

	Container   bool     `json:"container,omitempty"`
	Anchor      bool     `json:"anchor,omitempty"`      // children are placed by bounds and anchors (Panel, Page)
	MaxChildren int      `json:"maxChildren,omitempty"` // 0 = any number
	ChildKind   string   `json:"childKind,omitempty"`   // only this kind may go inside
	ParentKind  string   `json:"parentKind,omitempty"`  // may only go inside this kind
	Slots       []string `json:"slots,omitempty"`       // children pick a region (Border)
	Component   bool     `json:"component,omitempty"`   // no place on the canvas (dialogs)
	ContextMenu bool     `json:"contextMenu,omitempty"` // a context menu can be attached
	Frame       bool     `json:"-"`                     // appearance is a rectangle behind it

	Build func(c *form.Control, kids []fyne.CanvasObject) fyne.CanvasObject `json:"-"` // preview of a container
	Wrap  func(c *form.Control, kids []string) string                       `json:"-"` // Go expression of a container

	Items *Items `json:"items,omitempty"` // for kinds that show entries (List, Table)
}

// Items describes the entries of a data widget: the prop "items", one entry per line. The app shows them
// unless the required events are wired; then the handlers deliver the data and the prop is preview only.
type Items struct {
	Field   string                                    `json:"field"` // the entries are in the field <control><Field>
	Type    string                                    `json:"-"`
	Fill    string                                    `json:"-"`       // runtime function that shows them
	Default []string                                  `json:"default"` // entries of a new control
	Preview func(o fyne.CanvasObject, lines []string) `json:"-"`
}

const itemsProp = "items"

// Backdrop is what the children of c stand on: its background colour as value and Go expression,
// or ok = false if it has none or a mostly see-through one.
func (k *Kind) Backdrop(c *form.Control) (val color.Color, expr string, ok bool) {
	p := k.Prop("backgroundColor")
	if p == nil || c.Props[p.Name] == nil {
		return nil, "", false
	}
	v, expr, err := p.Resolve(c.Props[p.Name])
	if err != nil || v.(color.NRGBA).A < 128 {
		return nil, "", false
	}
	return v.(color.NRGBA), expr, true
}

// Wired reports whether handlers deliver the entries of c.
func (k *Kind) Wired(c *form.Control) bool {
	return slices.ContainsFunc(k.Events, func(e Event) bool { return e.Required && c.Events[e.Name] != "" })
}

// What some kinds show, and nothing without it.
var content = map[string]string{"Label": "text", "Hyperlink": "text", "RadioGroup": "options", "Icon": "icon", "Image": "file"}

// Empty reports whether nothing of c can be seen in the window, e.g. a label without text.
func (k *Kind) Empty(c *form.Control) bool {
	if c.Props["backgroundColor"] != nil || c.Props["borderColor"] != nil {
		return false
	}
	switch c.Type {
	case "Card", "Split", "Tabs": // drawn without children, too
		return false
	}
	if k.Items != nil {
		return len(k.Lines(c)) == 0 && !k.Wired(c)
	}
	if k.Container {
		return len(c.Children) == 0
	}
	prop, ok := content[c.Type]
	if !ok {
		return false
	}
	switch v := c.Props[prop].(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(v) == ""
	case []any:
		return len(v) == 0
	}
	return false
}

// Lines returns the entries of c as written in the designer.
func (k *Kind) Lines(c *form.Control) []string {
	raw, _ := c.Props[itemsProp].([]any)
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		s, _ := v.(string)
		out = append(out, s)
	}
	return out
}

// Expr is the Go expression for lines.
func (it *Items) Expr(lines []string) string {
	if it.Type == "[]string" {
		return goStrings(lines)
	}
	rows := make([]string, len(lines))
	for i, r := range tableRows(lines) {
		rows[i] = strings.TrimPrefix(goStrings(r), "[]string")
	}
	return it.Type + "{" + join(rows) + "}"
}

func (k *Kind) Prop(name string) *Prop {
	for i := range k.Props {
		if k.Props[i].Name == name {
			return &k.Props[i]
		}
	}
	return nil
}

func (k *Kind) Event(name string) *Event {
	for i := range k.Events {
		if k.Events[i].Name == name {
			return &k.Events[i]
		}
	}
	return nil
}

var alignEnum = []EnumVal{
	{"leading", "fyne.TextAlignLeading", fyne.TextAlignLeading},
	{"center", "fyne.TextAlignCenter", fyne.TextAlignCenter},
	{"trailing", "fyne.TextAlignTrailing", fyne.TextAlignTrailing},
}

var wrapEnum = []EnumVal{
	{"off", "fyne.TextWrapOff", fyne.TextWrapOff},
	{"word", "fyne.TextWrapWord", fyne.TextWrapWord},
	{"break", "fyne.TextWrapBreak", fyne.TextWrapBreak},
	{"truncate", "fyne.TextTruncate", fyne.TextTruncate},
}

var importanceEnum = []EnumVal{
	{"medium", "widget.MediumImportance", widget.MediumImportance},
	{"high", "widget.HighImportance", widget.HighImportance},
	{"low", "widget.LowImportance", widget.LowImportance},
	{"danger", "widget.DangerImportance", widget.DangerImportance},
	{"warning", "widget.WarningImportance", widget.WarningImportance},
	{"success", "widget.SuccessImportance", widget.SuccessImportance},
}

var fillEnum = []EnumVal{
	{"contain", "canvas.ImageFillContain", canvas.ImageFillContain},
	{"stretch", "canvas.ImageFillStretch", canvas.ImageFillStretch},
	{"original", "canvas.ImageFillOriginal", canvas.ImageFillOriginal},
}

var scrollEnum = []EnumVal{
	{"both", "container.ScrollBoth", container.ScrollBoth},
	{"vertical", "container.ScrollVerticalOnly", container.ScrollVerticalOnly},
	{"horizontal", "container.ScrollHorizontalOnly", container.ScrollHorizontalOnly},
	{"none", "container.ScrollNone", container.ScrollNone},
}

var tabLocationEnum = []EnumVal{
	{"top", "container.TabLocationTop", container.TabLocationTop},
	{"bottom", "container.TabLocationBottom", container.TabLocationBottom},
	{"leading", "container.TabLocationLeading", container.TabLocationLeading},
	{"trailing", "container.TabLocationTrailing", container.TabLocationTrailing},
}

var (
	evString  = func(name, field string) Event { return Event{Name: name, Field: field, Params: "(s string)"} }
	textProp  = Prop{Name: "text", Field: "Text", Type: String, Group: "Allgemein"}
	iconProp  = Prop{Name: "icon", Field: "Icon", Type: Icon, Group: "Allgemein"}
	titleProp = Prop{Name: "title", Field: "Title", Type: String, Group: "Allgemein"}
)

// fontProps go on every control that shows text.
var fontProps = []Prop{
	{Name: "textSize", Field: "TextSize", Style: true, Type: Float, Group: "Schrift", Default: float64(theme.DefaultTheme().Size(theme.SizeNameText)), Unit: "px", Min: 8},
	{Name: "textColor", Field: "TextColor", Style: true, Type: Color, Group: "Schrift"},
	{Name: "font", Field: "TextFont", Style: true, Type: Font, Group: "Schrift"},
}

// look is the appearance group; primary only where the control uses the primary colour.
func look(primary bool) []Prop {
	ps := []Prop{
		{Name: "backgroundColor", Field: "Background", Style: true, Type: Color, Group: "Darstellung"},
		{Name: "borderColor", Field: "Border", Style: true, Type: Color, Group: "Darstellung"},
		{Name: "borderWidth", Field: "BorderWidth", Style: true, Type: Float, Group: "Darstellung", Unit: "px"},
		{Name: "cornerRadius", Field: "Radius", Style: true, Type: Float, Group: "Darstellung", Unit: "px"},
	}
	if primary {
		ps = append(ps, Prop{Name: "primaryColor", Field: "Primary", Style: true, Type: Color, Group: "Darstellung"})
	}
	return ps
}

var (
	hiddenProp = Prop{Name: "hidden", Type: Bool, Group: "Verhalten", Custom: true, Code: "{ref}.Hide()"}
	// The preview shows disabled controls greyed out; hidden ones stay visible, like in WinForms.
	disabledProp = Prop{Name: "disabled", Type: Bool, Group: "Verhalten", Custom: true, Code: "{ref}.Disable()",
		Set: func(o fyne.CanvasObject, _ any) { o.(fyne.Disableable).Disable() }}
)

// std adds the shared groups: font for text controls, appearance, behaviour.
func std(k Kind, text, primary, disable bool) Kind {
	if text {
		k.Props = append(k.Props, fontProps...)
	}
	k.Props = append(k.Props, look(primary)...)
	k.Props = append(k.Props, hiddenProp)
	if disable {
		k.Props = append(k.Props, disabledProp)
	}
	k.ContextMenu = true
	return k
}

func entryKind(name, ctor string, newFn func() *widget.Entry) Kind {
	k := std(Kind{
		Name: name, Group: "Basis", GoType: "*widget.Entry", Ctor: ctor,
		New: func() fyne.CanvasObject { return newFn() },
		Props: []Prop{
			{Name: "text", Field: "Text", Type: Text, Group: "Allgemein"},
			{Name: "placeHolder", Field: "PlaceHolder", Type: String, Group: "Allgemein"},
			{Name: "wrapping", Field: "Wrapping", Type: Enum, Group: "Darstellung", Enum: wrapEnum},
		},
		Events:       []Event{evString("Changed", "OnChanged"), evString("Submitted", "OnSubmitted")},
		DefaultEvent: "Changed",
		DefaultSize:  [2]float32{200, 36},
	}, true, true, true)
	k.ContextMenu = false // an Entry has its own menu (copy, paste) that would hide ours
	return k
}

var all = []Kind{
	std(Kind{
		Name: "Label", Group: "Basis", GoType: "*widget.Label", Ctor: `widget.NewLabel("")`, Frame: true,
		New: func() fyne.CanvasObject { return widget.NewLabel("") },
		Props: []Prop{
			textProp,
			{Name: "alignment", Field: "Alignment", Type: Enum, Group: "Darstellung", Enum: alignEnum},
			{Name: "wrapping", Field: "Wrapping", Type: Enum, Group: "Darstellung", Enum: wrapEnum},
			{Name: "bold", Field: "TextStyle.Bold", Type: Bool, Group: "Schrift"},
			{Name: "italic", Field: "TextStyle.Italic", Type: Bool, Group: "Schrift"},
			{Name: "monospace", Field: "TextStyle.Monospace", Type: Bool, Group: "Schrift"},
		},
		DefaultSize: [2]float32{120, 36},
	}, true, false, false),
	std(Kind{
		Name: "Button", Group: "Basis", GoType: "*widget.Button", Ctor: `widget.NewButton("", nil)`,
		New: func() fyne.CanvasObject { return widget.NewButton("", nil) },
		Props: []Prop{
			textProp, iconProp,
			{Name: "importance", Field: "Importance", Type: Enum, Group: "Darstellung", Enum: importanceEnum},
		},
		Events:       []Event{{Name: "Clicked", Field: "OnTapped", Params: "()"}},
		DefaultEvent: "Clicked",
		DefaultSize:  [2]float32{100, 36},
	}, true, true, true),
	entryKind("Entry", "widget.NewEntry()", widget.NewEntry),
	entryKind("Password", "widget.NewPasswordEntry()", widget.NewPasswordEntry),
	func() Kind {
		k := entryKind("MultiLineEntry", "widget.NewMultiLineEntry()", widget.NewMultiLineEntry)
		k.DefaultSize = [2]float32{240, 96}
		return k
	}(),
	std(Kind{
		Name: "Check", Group: "Basis", GoType: "*widget.Check", Ctor: `widget.NewCheck("", nil)`, Frame: true,
		New: func() fyne.CanvasObject { return widget.NewCheck("", nil) },
		Props: []Prop{
			textProp,
			{Name: "checked", Field: "Checked", Type: Bool, Group: "Allgemein"},
		},
		Events:       []Event{{Name: "Changed", Field: "OnChanged", Params: "(checked bool)"}},
		DefaultEvent: "Changed",
		DefaultSize:  [2]float32{140, 36},
	}, true, true, true),
	std(Kind{
		Name: "Select", Group: "Basis", GoType: "*widget.Select", Ctor: `ffNewSelect()`,
		New: func() fyne.CanvasObject { return rt.NewSelect() },
		Props: []Prop{
			{Name: "options", Field: "Options", Type: Strings, Group: "Allgemein"},
			{Name: "selected", Field: "Selected", Type: String, Group: "Allgemein"},
			{Name: "placeHolder", Field: "PlaceHolder", Type: String, Group: "Allgemein", Default: "(Auswählen)"},
		},
		Events:       []Event{evString("Changed", "OnChanged")},
		DefaultEvent: "Changed",
		DefaultSize:  [2]float32{200, 36},
	}, true, true, true),
	func() Kind {
		k := std(Kind{
			Name: "SelectEntry", Group: "Basis", GoType: "*widget.SelectEntry", Ctor: `widget.NewSelectEntry(nil)`,
			New: func() fyne.CanvasObject { return widget.NewSelectEntry(nil) },
			Props: []Prop{
				{Name: "options", Type: Strings, Group: "Allgemein", Custom: true, Code: "{ref}.SetOptions({v})",
					Set: func(o fyne.CanvasObject, v any) { o.(*widget.SelectEntry).SetOptions(v.([]string)) }},
				{Name: "text", Field: "Text", Type: String, Group: "Allgemein"},
				{Name: "placeHolder", Field: "PlaceHolder", Type: String, Group: "Allgemein"},
			},
			Events:       []Event{evString("Changed", "OnChanged"), evString("Submitted", "OnSubmitted")},
			DefaultEvent: "Changed",
			DefaultSize:  [2]float32{200, 36},
		}, true, true, true)
		k.ContextMenu = false
		return k
	}(),
	std(Kind{
		Name: "RadioGroup", Group: "Basis", GoType: "*widget.RadioGroup", Ctor: `widget.NewRadioGroup(nil, nil)`, Frame: true,
		New: func() fyne.CanvasObject { return widget.NewRadioGroup(nil, nil) },
		Props: []Prop{
			{Name: "options", Field: "Options", Type: Strings, Group: "Allgemein"},
			{Name: "selected", Field: "Selected", Type: String, Group: "Allgemein"},
			{Name: "horizontal", Field: "Horizontal", Type: Bool, Group: "Darstellung"},
		},
		Events:       []Event{evString("Changed", "OnChanged")},
		DefaultEvent: "Changed",
		DefaultSize:  [2]float32{200, 80},
	}, true, true, true),
	std(Kind{
		Name: "Slider", Group: "Basis", GoType: "*widget.Slider", Ctor: `widget.NewSlider(0, 100)`, Frame: true,
		New: func() fyne.CanvasObject { return widget.NewSlider(0, 100) },
		Props: []Prop{
			{Name: "min", Field: "Min", Type: Float, Group: "Allgemein", Default: 0.0},
			{Name: "max", Field: "Max", Type: Float, Group: "Allgemein", Default: 100.0},
			{Name: "step", Field: "Step", Type: Float, Group: "Allgemein", Default: 1.0},
			{Name: "value", Field: "Value", Type: Float, Group: "Allgemein"},
		},
		Events: []Event{
			{Name: "Changed", Field: "OnChanged", Params: "(value float64)"},
			{Name: "ChangeEnded", Field: "OnChangeEnded", Params: "(value float64)"},
		},
		DefaultEvent: "Changed",
		DefaultSize:  [2]float32{200, 36},
	}, false, true, true),
	std(Kind{
		Name: "ProgressBar", Group: "Basis", GoType: "*widget.ProgressBar", Ctor: `widget.NewProgressBar()`, Frame: true,
		New: func() fyne.CanvasObject { return widget.NewProgressBar() },
		Props: []Prop{
			{Name: "min", Field: "Min", Type: Float, Group: "Allgemein", Default: 0.0},
			{Name: "max", Field: "Max", Type: Float, Group: "Allgemein", Default: 1.0},
			{Name: "value", Field: "Value", Type: Float, Group: "Allgemein"},
		},
		DefaultSize: [2]float32{200, 36},
	}, true, true, false),
	std(Kind{
		Name: "Hyperlink", Group: "Basis", GoType: "*widget.Hyperlink", Ctor: `widget.NewHyperlink("", nil)`, Frame: true,
		New: func() fyne.CanvasObject { return widget.NewHyperlink("", nil) },
		Props: []Prop{
			textProp,
			{Name: "url", Field: "URL", Type: URL, Group: "Allgemein"},
		},
		DefaultSize: [2]float32{160, 36},
	}, true, false, false),
	{
		Name: "Separator", Group: "Basis", GoType: "*widget.Separator", Ctor: `widget.NewSeparator()`,
		New:         func() fyne.CanvasObject { return widget.NewSeparator() },
		Props:       []Prop{hiddenProp},
		DefaultSize: [2]float32{200, 4},
	},
	std(Kind{
		Name: "Icon", Group: "Bilder", GoType: "*widget.Icon", Ctor: `widget.NewIcon(nil)`, Frame: true,
		New: func() fyne.CanvasObject { return widget.NewIcon(nil) },
		Props: []Prop{{Name: "icon", Type: Icon, Group: "Allgemein", Code: "{ref}.SetResource({v})",
			Set: func(o fyne.CanvasObject, v any) { o.(*widget.Icon).SetResource(v.(fyne.Resource)) }}},
		DefaultSize: [2]float32{32, 32},
	}, false, false, false),
	std(Kind{
		Name: "Image", Group: "Bilder", GoType: "*canvas.Image", Ctor: `canvas.NewImageFromResource(nil)`, Frame: true,
		New: func() fyne.CanvasObject { return canvas.NewImageFromResource(nil) },
		Props: []Prop{
			{Name: "file", Field: "Resource", Type: Image, Group: "Allgemein"},
			{Name: "fillMode", Field: "FillMode", Type: Enum, Group: "Darstellung", Enum: fillEnum},
			// An image has no size of its own: in VBox, Border and co. it needs a minimum size to show up.
			{Name: "minWidth", Type: Float, Group: "Layout", Custom: true, Unit: "px",
				Code: "{ref}.SetMinSize(fyne.NewSize({v}, {ref}.MinSize().Height))",
				Set: func(o fyne.CanvasObject, v any) {
					o.(*canvas.Image).SetMinSize(fyne.NewSize(float32(v.(float64)), o.MinSize().Height))
				}},
			{Name: "minHeight", Type: Float, Group: "Layout", Custom: true, Unit: "px",
				Code: "{ref}.SetMinSize(fyne.NewSize({ref}.MinSize().Width, {v}))",
				Set: func(o fyne.CanvasObject, v any) {
					o.(*canvas.Image).SetMinSize(fyne.NewSize(o.MinSize().Width, float32(v.(float64))))
				}},
		},
		DefaultSize: [2]float32{160, 120},
	}, false, false, false),

	dataKind("List", "*widget.List", `widget.NewList(nil, nil, nil)`, "widget.ListItemID", listItems,
		func() fyne.CanvasObject { return widget.NewList(nil, nil, nil) }),
	dataKind("Grid", "*widget.GridWrap", `widget.NewGridWrap(nil, nil, nil)`, "widget.GridWrapItemID", gridItems,
		func() fyne.CanvasObject { return widget.NewGridWrap(nil, nil, nil) }),
	std(Kind{
		Name: "Table", Group: "Daten", GoType: "*widget.Table", Ctor: `widget.NewTable(nil, nil, nil)`, Frame: true,
		New: func() fyne.CanvasObject { return widget.NewTable(nil, nil, nil) },
		Props: []Prop{
			{Name: "showHeaderRow", Field: "ShowHeaderRow", Type: Bool, Group: "Allgemein"},
			itemsPropDef,
		},
		Events: []Event{
			{Name: "Length", Field: "Length", Params: "()", Results: "(rows int, cols int)", Body: "return 0, 0", Required: true},
			{Name: "CreateCell", Field: "CreateCell", Params: "()", Results: "fyne.CanvasObject", Body: `return widget.NewLabel("Zelleninhalt")`, Required: true},
			{Name: "UpdateCell", Field: "UpdateCell", Params: "(id widget.TableCellID, cell fyne.CanvasObject)", Body: `cell.(*widget.Label).SetText("")`, Required: true},
			{Name: "Selected", Field: "OnSelected", Params: "(id widget.TableCellID)"},
		},
		DefaultEvent: "Selected",
		Items:        &tableItems,
		DefaultSize:  [2]float32{320, 200},
	}, false, true, false),
	std(Kind{
		Name: "Tree", Group: "Daten", GoType: "*widget.Tree", Ctor: `widget.NewTree(nil, nil, nil, nil)`, Frame: true,
		New: func() fyne.CanvasObject { return widget.NewTree(nil, nil, nil, nil) },
		Props: []Prop{
			itemsPropDef,
		},
		Events: []Event{
			{Name: "ChildUIDs", Field: "ChildUIDs", Params: "(id widget.TreeNodeID)", Results: "[]widget.TreeNodeID", Body: "return nil", Required: true},
			{Name: "IsBranch", Field: "IsBranch", Params: "(id widget.TreeNodeID)", Results: "bool", Body: "return false", Required: true},
			{Name: "CreateNode", Field: "CreateNode", Params: "(branch bool)", Results: "fyne.CanvasObject", Body: `return widget.NewLabel("")`, Required: true},
			{Name: "UpdateNode", Field: "UpdateNode", Params: "(id widget.TreeNodeID, branch bool, node fyne.CanvasObject)", Body: "node.(*widget.Label).SetText(id)", Required: true},
			{Name: "Selected", Field: "OnSelected", Params: "(id widget.TreeNodeID)"},
		},
		DefaultEvent: "Selected",
		Items:        &treeItems,
		DefaultSize:  [2]float32{240, 200},
	}, false, true, false),

	std(Kind{
		Name: "Panel", Group: "Container", GoType: "*fyne.Container", Container: true, Anchor: true, Frame: true,
		DefaultSize: [2]float32{240, 160},
	}, false, true, false),
	listKind("VBox", "container.NewVBox(%s)", container.NewVBox, [2]float32{200, 160}),
	listKind("HBox", "container.NewHBox(%s)", container.NewHBox, [2]float32{280, 48}),
	std(Kind{
		Name: "GridLayout", Group: "Container", GoType: "*fyne.Container", Container: true, Frame: true,
		Props: []Prop{{Name: "columns", Type: Float, Group: "Allgemein", Default: 2.0, Custom: true, Min: 1}},
		Build: func(c *form.Control, kids []fyne.CanvasObject) fyne.CanvasObject {
			return container.NewGridWithColumns(columns(c), kids...)
		},
		Wrap: func(c *form.Control, kids []string) string {
			return "container.NewGridWithColumns(" + join(append([]string{itoa(columns(c))}, kids...)) + ")"
		},
		DefaultSize: [2]float32{240, 120},
	}, false, true, false),
	func() Kind {
		k := listKind("FormLayout", "", nil, [2]float32{280, 120})
		// Fyne never places an odd last control (it stays 0×0): pad the row, so it lands in the label column.
		k.Build = func(_ *form.Control, kids []fyne.CanvasObject) fyne.CanvasObject {
			if len(kids)%2 == 1 {
				kids = append(kids, spacer())
			}
			return container.New(formLayout(), kids...)
		}
		k.Wrap = func(_ *form.Control, kids []string) string {
			if len(kids)%2 == 1 {
				kids = append(kids, "layout.NewSpacer()")
			}
			return "container.New(layout.NewFormLayout(), " + join(kids) + ")"
		}
		return k
	}(),
	listKind("Center", "container.NewCenter(%s)", container.NewCenter, [2]float32{200, 120}),
	std(Kind{
		Name: "Border", Group: "Container", GoType: "*fyne.Container", Container: true, Frame: true,
		Slots: []string{"top", "bottom", "left", "right", "center"},
		Build: func(c *form.Control, kids []fyne.CanvasObject) fyne.CanvasObject {
			s := slotObjects(c, kids)
			var center []fyne.CanvasObject
			if s["center"] != nil {
				center = append(center, s["center"])
			}
			return container.NewBorder(s["top"], s["bottom"], s["left"], s["right"], center...)
		},
		Wrap: func(c *form.Control, kids []string) string {
			s := slotExprs(c, kids)
			args := []string{s["top"], s["bottom"], s["left"], s["right"]}
			if s["center"] != "nil" {
				args = append(args, s["center"])
			}
			return "container.NewBorder(" + join(args) + ")"
		},
		DefaultSize: [2]float32{320, 200},
	}, false, true, false),
	std(Kind{
		Name: "Card", Group: "Container", GoType: "*widget.Card", Container: true, MaxChildren: 1, Frame: true,
		Props: []Prop{titleProp, {Name: "subtitle", Field: "Subtitle", Type: String, Group: "Allgemein"}},
		Build: func(c *form.Control, kids []fyne.CanvasObject) fyne.CanvasObject {
			return widget.NewCard("", "", first(kids, nil))
		},
		Wrap: func(c *form.Control, kids []string) string {
			return `widget.NewCard("", "", ` + firstExpr(kids, "nil") + ")"
		},
		DefaultSize: [2]float32{240, 160},
	}, true, true, false),
	std(Kind{
		Name: "Scroll", Group: "Container", GoType: "*container.Scroll", Container: true, MaxChildren: 1, Frame: true,
		Props: []Prop{{Name: "direction", Field: "Direction", Type: Enum, Group: "Allgemein", Enum: scrollEnum}},
		Build: func(c *form.Control, kids []fyne.CanvasObject) fyne.CanvasObject {
			return container.NewScroll(first(kids, spacer()))
		},
		Wrap: func(c *form.Control, kids []string) string {
			return "container.NewScroll(" + firstExpr(kids, "layout.NewSpacer()") + ")"
		},
		DefaultSize: [2]float32{240, 160},
	}, false, true, false),
	std(Kind{
		Name: "Split", Group: "Container", GoType: "*container.Split", Container: true, MaxChildren: 2, Frame: true,
		Props: []Prop{
			{Name: "horizontal", Field: "Horizontal", Type: Bool, Group: "Allgemein", Default: true},
			{Name: "offset", Field: "Offset", Type: Float, Group: "Allgemein", Default: 0.5, Unit: "0–1"},
		},
		Build: func(c *form.Control, kids []fyne.CanvasObject) fyne.CanvasObject {
			kids = append(kids, spacer(), spacer())
			return container.NewHSplit(kids[0], kids[1])
		},
		Wrap: func(c *form.Control, kids []string) string {
			kids = append(kids, "layout.NewSpacer()", "layout.NewSpacer()")
			return "container.NewHSplit(" + kids[0] + ", " + kids[1] + ")"
		},
		DefaultSize: [2]float32{320, 200},
	}, false, true, false),
	std(Kind{
		Name: "Tabs", Group: "Container", GoType: "*container.AppTabs", Container: true, ChildKind: "Page", Frame: true,
		Props: []Prop{{Name: "location", Type: Enum, Group: "Allgemein", Enum: tabLocationEnum, Custom: true,
			Code: "{ref}.SetTabLocation({v})",
			Set:  func(o fyne.CanvasObject, v any) { o.(*container.AppTabs).SetTabLocation(v.(container.TabLocation)) }}},
		Events:       []Event{{Name: "Selected", Field: "OnSelected", Params: "(tab *container.TabItem)"}},
		DefaultEvent: "Selected",
		Build: func(c *form.Control, kids []fyne.CanvasObject) fyne.CanvasObject {
			items := make([]*container.TabItem, len(kids))
			for i, ch := range c.Children {
				items[i] = container.NewTabItemWithIcon(pageTitle(ch), pageIcon(ch), kids[i])
			}
			return container.NewAppTabs(items...)
		},
		Wrap: func(c *form.Control, kids []string) string {
			items := make([]string, len(kids))
			for i, ch := range c.Children {
				t := quote(pageTitle(ch))
				if icon, ok := ch.Props["icon"].(string); ok {
					items[i] = "container.NewTabItemWithIcon(" + t + ", " + iconExpr(icon) + ", " + kids[i] + ")"
				} else {
					items[i] = "container.NewTabItem(" + t + ", " + kids[i] + ")"
				}
			}
			return "container.NewAppTabs(" + join(items) + ")"
		},
		DefaultSize: [2]float32{360, 240},
	}, true, true, false),
	{
		Name: "Page", Group: "Container", GoType: "*fyne.Container", Container: true, Anchor: true, ParentKind: "Tabs", Frame: true,
		Props: append([]Prop{
			{Name: "title", Type: String, Group: "Allgemein", Custom: true},
			{Name: "icon", Type: Icon, Group: "Allgemein", Custom: true},
		}, look(true)...),
	},

	dialogKind("FileOpenDialog", "*dialog.FileDialog", "dialog.NewFileOpen({ev:Selected}, ffDialogWindow{f.Window})",
		"(file fyne.URIReadCloser, err error)", "if err != nil || file == nil {\n\t\treturn\n\t}\n\tdefer file.Close()",
		filterProp),
	dialogKind("FileSaveDialog", "*dialog.FileDialog", "dialog.NewFileSave({ev:Selected}, ffDialogWindow{f.Window})",
		"(file fyne.URIWriteCloser, err error)", "if err != nil || file == nil {\n\t\treturn\n\t}\n\tdefer file.Close()",
		filterProp, Prop{Name: "fileName", Type: String, Group: "Allgemein", Custom: true, Code: "{ref}.SetFileName({v})"}),
	dialogKind("FolderDialog", "*dialog.FileDialog", "dialog.NewFolderOpen({ev:Selected}, ffDialogWindow{f.Window})",
		"(dir fyne.ListableURI, err error)", "if err != nil || dir == nil {\n\t\treturn\n\t}"),
	func() Kind {
		k := dialogKind("ConfirmDialog", "*dialog.ConfirmDialog", "dialog.NewConfirm({p:title}, {p:message}, {ev:Answered}, ffDialogWindow{f.Window})",
			"", "",
			Prop{Name: "title", Type: String, Group: "Allgemein", Custom: true},
			Prop{Name: "message", Type: Text, Group: "Allgemein", Custom: true},
			Prop{Name: "confirmText", Type: String, Group: "Allgemein", Custom: true, Code: "{ref}.SetConfirmText({v})"},
			Prop{Name: "dismissText", Type: String, Group: "Allgemein", Custom: true, Code: "{ref}.SetDismissText({v})"})
		k.Events = []Event{{Name: "Answered", Params: "(ok bool)", Required: true}}
		k.DefaultEvent = "Answered"
		k.DefaultSize = [2]float32{400, 0} // Fyne never makes it lower than its text
		return k
	}(),
}

var filterProp = Prop{Name: "filter", Type: Strings, Group: "Allgemein", Custom: true,
	Code: "{ref}.SetFilter(storage.NewExtensionFileFilter({v}))"}

var itemsPropDef = Prop{Name: itemsProp, Type: Strings, Group: "Allgemein", Custom: true}

func dataKind(name, goType, ctor, idType string, items Items, newFn func() fyne.CanvasObject) Kind {
	return std(Kind{
		Name: name, Group: "Daten", GoType: goType, Ctor: ctor, Frame: true, New: newFn,
		Props: []Prop{itemsPropDef},
		Events: []Event{
			{Name: "Length", Field: "Length", Params: "()", Results: "int", Body: "return 0", Required: true},
			{Name: "CreateItem", Field: "CreateItem", Params: "()", Results: "fyne.CanvasObject", Body: `return widget.NewLabel("")`, Required: true},
			{Name: "UpdateItem", Field: "UpdateItem", Params: "(id " + idType + ", item fyne.CanvasObject)", Body: `item.(*widget.Label).SetText("")`, Required: true},
			{Name: "Selected", Field: "OnSelected", Params: "(id " + idType + ")"},
		},
		DefaultEvent: "Selected",
		Items:        &items,
		DefaultSize:  [2]float32{200, 200},
	}, false, true, false)
}

func listKind(name, wrap string, fn func(...fyne.CanvasObject) *fyne.Container, size [2]float32) Kind {
	return std(Kind{
		Name: name, Group: "Container", GoType: "*fyne.Container", Container: true, Frame: true,
		Build:       func(_ *form.Control, kids []fyne.CanvasObject) fyne.CanvasObject { return fn(kids...) },
		Wrap:        func(_ *form.Control, kids []string) string { return sprintf(wrap, join(kids)) },
		DefaultSize: size,
	}, false, true, false)
}

func dialogKind(name, goType, ctor, params, body string, props ...Prop) Kind {
	return Kind{
		Name: name, Group: "Dialoge", GoType: goType, Ctor: ctor, Component: true,
		Props: append(props,
			Prop{Name: "width", Type: Float, Group: "Layout", Custom: true, Unit: "px", Min: 50},
			Prop{Name: "height", Type: Float, Group: "Layout", Custom: true, Unit: "px", Min: 50}),
		DefaultSize:  [2]float32{510, 380}, // about what Fyne gives a file dialog; for the side left open
		Events:       []Event{{Name: "Selected", Params: params, Body: body, Required: true}},
		DefaultEvent: "Selected",
	}
}

// FormKind describes the window itself, for its events.
var FormKind = Kind{
	Name: "Form",
	Events: []Event{
		{Name: "load", Params: "()"},
		{Name: "closing", Params: "()", Results: "bool", Body: "return true"},
	},
}

// MenuItemKind describes menu entries, for their Clicked event.
var MenuItemKind = Kind{
	Name:         "MenuItem",
	Events:       []Event{{Name: "Clicked", Params: "()"}},
	DefaultEvent: "Clicked",
}

var byName = func() map[string]*Kind {
	m := map[string]*Kind{FormKind.Name: &FormKind, MenuItemKind.Name: &MenuItemKind}
	for i := range all {
		m[all[i].Name] = &all[i]
	}
	return m
}()

func Get(name string) *Kind { return byName[name] }

// IsControl reports whether k is a toolbox kind (not the form or a menu entry).
func IsControl(k *Kind) bool { return k != nil && k != &FormKind && k != &MenuItemKind }

// All lists the toolbox kinds in display order.
func All() []Kind { return all }
