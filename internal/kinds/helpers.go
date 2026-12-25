package kinds

import (
	"fmt"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"fyneform/internal/form"
	"fyneform/internal/rt"
)

func join(s []string) string                 { return strings.Join(s, ", ") }
func itoa(i int) string                      { return strconv.Itoa(i) }
func quote(s string) string                  { return strconv.Quote(s) }
func sprintf(format string, a ...any) string { return fmt.Sprintf(format, a...) }
func spacer() fyne.CanvasObject              { return layout.NewSpacer() }
func formLayout() fyne.Layout                { return layout.NewFormLayout() }

func first(kids []fyne.CanvasObject, none fyne.CanvasObject) fyne.CanvasObject {
	if len(kids) > 0 {
		return kids[0]
	}
	return none
}

func firstExpr(kids []string, none string) string {
	if len(kids) > 0 {
		return kids[0]
	}
	return none
}

func columns(c *form.Control) int {
	if n, ok := c.Props["columns"].(float64); ok && n >= 1 {
		return int(n)
	}
	return 2
}

// slotObjects maps Border regions to the child objects placed there.
func slotObjects(c *form.Control, kids []fyne.CanvasObject) map[string]fyne.CanvasObject {
	m := map[string]fyne.CanvasObject{}
	for i, ch := range c.Children {
		m[ch.Slot] = kids[i]
	}
	return m
}

func slotExprs(c *form.Control, kids []string) map[string]string {
	m := map[string]string{"top": "nil", "bottom": "nil", "left": "nil", "right": "nil", "center": "nil"}
	for i, ch := range c.Children {
		m[ch.Slot] = kids[i]
	}
	return m
}

func pageTitle(c *form.Control) string {
	if t, ok := c.Props["title"].(string); ok && t != "" {
		return t
	}
	return c.Name
}

func pageIcon(c *form.Control) fyne.Resource {
	if n, ok := c.Props["icon"].(string); ok {
		return iconResource(n)
	}
	return nil
}

func iconResource(name string) fyne.Resource {
	for _, ic := range themeIcons {
		if ic.Name == name {
			return ic.Fn()
		}
	}
	return nil
}

func iconExpr(name string) string { return "theme." + strings.ToUpper(name[:1]) + name[1:] + "Icon()" }

func goStrings(ss []string) string {
	q := make([]string, len(ss))
	for i, s := range ss {
		q[i] = quote(s)
	}
	return "[]string{" + join(q) + "}"
}

// The preview fills the widgets with the same runtime functions as the generated code.
var (
	listItems = Items{Field: "Items", Type: "[]string", Fill: "ffFillList", Default: []string{"Eintrag 1", "Eintrag 2", "Eintrag 3"},
		Preview: func(o fyne.CanvasObject, lines []string) { rt.FillList(o.(*widget.List), &lines) }}
	gridItems = Items{Field: "Items", Type: "[]string", Fill: "ffFillGrid", Default: []string{"Kachel 1", "Kachel 2", "Kachel 3", "Kachel 4"},
		Preview: func(o fyne.CanvasObject, lines []string) { rt.FillGrid(o.(*widget.GridWrap), &lines) }}
	tableItems = Items{Field: "Rows", Type: "[][]string", Fill: "ffFillTable", Default: []string{"Anna; Berlin", "Ben; Hamburg"},
		Preview: func(o fyne.CanvasObject, lines []string) {
			rows := tableRows(lines)
			rt.FillTable(o.(*widget.Table), &rows)
		}}
	treeItems = Items{Field: "Nodes", Type: "[]string", Fill: "ffFillTree", Default: []string{"Ordner", "  Datei 1", "  Datei 2", "Zweiter Ordner"},
		Preview: func(o fyne.CanvasObject, lines []string) { rt.FillTree(o.(*widget.Tree), &lines) }}
)

// tableRows reads one row per line, cells separated by ";". A ";" inside a cell is written "\;".
func tableRows(lines []string) [][]string {
	rows := make([][]string, len(lines))
	for i, line := range lines {
		for _, cell := range strings.Split(strings.ReplaceAll(line, `\;`, "\x00"), ";") {
			rows[i] = append(rows[i], strings.ReplaceAll(strings.TrimSpace(cell), "\x00", ";"))
		}
	}
	return rows
}
