// Package form is the .form.json model: the single source of truth for a designed window.
package form

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

const FormatVersion = 1

type Size struct {
	W float32 `json:"w"`
	H float32 `json:"h"`
}

type Form struct {
	FormatVersion int               `json:"formatVersion"`
	Name          string            `json:"name"`
	Package       string            `json:"package"`
	Title         string            `json:"title"`
	Size          Size              `json:"size"`
	FixedSize     bool              `json:"fixedSize,omitempty"`
	Theme         string            `json:"theme,omitempty"` // "light" or "dark" for the whole app; empty follows the system
	Events        map[string]string `json:"events,omitempty"`
	MainMenu      []*MenuItem       `json:"mainMenu,omitempty"`   // top level: the menus of the menu bar
	Menus         []*MenuItem       `json:"menus,omitempty"`      // context menus; top level: named menus
	Components    []*Control        `json:"components,omitempty"` // dialogs: fields without a place on the canvas
	Root          *Control          `json:"root"`

	Dir string `json:"-"` // folder of the form file; font paths are relative to it
}

type Control struct {
	Type string `json:"type"`
	Name string `json:"name"`
	// x, y, w, h. Children of Panel and Page are placed by it; Panels and Pages elsewhere
	// keep only their size here (the designer copies it from the preview) as the anchor reference.
	Bounds      *[4]float32       `json:"bounds,omitempty"`
	Anchor      []string          `json:"anchor,omitempty"`      // nil = top+left, like WinForms; ["none"] = centred, moves by half
	Slot        string            `json:"slot,omitempty"`        // region in a Border container
	Exported    bool              `json:"exported,omitempty"`    // field name starts upper case
	ContextMenu string            `json:"contextMenu,omitempty"` // name of a form context menu
	Props       map[string]any    `json:"props,omitempty"`
	Events      map[string]string `json:"events,omitempty"`
	Children    []*Control        `json:"children,omitempty"`
}

// Field is the struct field holding the control in the generated form type.
func (c *Control) Field() string {
	if c.Exported {
		return upperFirst(c.Name)
	}
	return c.Name
}

// MenuItem is an entry of the main menu or of a context menu. Top-level entries are menus.
type MenuItem struct {
	Name      string      `json:"name,omitempty"` // field name; empty only for separators
	Label     string      `json:"label,omitempty"`
	Shortcut  string      `json:"shortcut,omitempty"` // like "Mod+S" or "Ctrl+Shift+N"
	Checked   bool        `json:"checked,omitempty"`
	Disabled  bool        `json:"disabled,omitempty"`
	Separator bool        `json:"separator,omitempty"`
	Handler   string      `json:"handler,omitempty"` // method called on click
	Items     []*MenuItem `json:"items,omitempty"`
}

// WalkMenus visits every menu entry of the form, parents first.
func (f *Form) WalkMenus(fn func(m *MenuItem)) {
	var rec func(ms []*MenuItem)
	rec = func(ms []*MenuItem) {
		for _, m := range ms {
			fn(m)
			rec(m.Items)
		}
	}
	rec(f.MainMenu)
	rec(f.Menus)
}

// Walk visits c and all descendants, parents first.
func (c *Control) Walk(fn func(c, parent *Control)) {
	var rec func(c, p *Control)
	rec = func(c, p *Control) {
		fn(c, p)
		for _, k := range c.Children {
			rec(k, c)
		}
	}
	rec(c, nil)
}

func Load(path string) (*Form, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	f, err := Parse(b)
	if err != nil {
		return nil, err
	}
	f.Dir = filepath.Dir(path)
	return f, nil
}

func Parse(b []byte) (*Form, error) {
	var f Form
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("invalid form file: %w", err)
	}
	if f.FormatVersion != FormatVersion {
		return nil, fmt.Errorf("unsupported formatVersion %d (want %d)", f.FormatVersion, FormatVersion)
	}
	if f.Root != nil {
		f.Root.Walk(func(c, _ *Control) { // files from before the entries were shown by the app
			if v, ok := c.Props["sample"]; ok {
				if _, ok := c.Props["items"]; !ok {
					c.Props["items"] = v
				}
				delete(c.Props, "sample")
			}
		})
	}
	return &f, nil
}

// Marshal writes stable, indented JSON (struct order fixed, map keys sorted) for clean diffs.
func (f *Form) Marshal() ([]byte, error) {
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func (f *Form) Save(path string) error {
	b, err := f.Marshal()
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// BaseName is the lower-case file stem used for generated files: MainForm -> mainform.
func (f *Form) BaseName() string { return strings.ToLower(f.Name) }

func (f *Form) GenFile(dir string) string  { return filepath.Join(dir, f.BaseName()+"_gen.go") }
func (f *Form) UserFile(dir string) string { return filepath.Join(dir, f.BaseName()+".go") }

// HandlerName is the default handler for an event: okButton + Clicked -> onOkButtonClicked.
func HandlerName(control, event string) string {
	return "on" + upperFirst(control) + upperFirst(event)
}

func upperFirst(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

// IsIdent reports whether s can be used as a Go identifier.
func IsIdent(s string) bool { return token.IsIdentifier(s) }

func New(name, pkg string) *Form {
	return &Form{
		FormatVersion: FormatVersion,
		Name:          name,
		Package:       pkg,
		Title:         name,
		Size:          Size{W: 640, H: 420},
		Events:        map[string]string{"load": "onLoad"},
		Root:          &Control{Type: "Panel", Name: "root"},
	}
}
