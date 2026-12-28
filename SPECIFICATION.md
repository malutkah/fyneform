# Specification: Fyne Form Designer

Version 0.1 · 2026-12-21 · Status: draft for review

## 1. Goal

A visual form designer for Go apps built with [Fyne](https://fyne.io), modelled on the Windows Forms designer. The designer runs **inside the IDE**: first **GoLand**, then **VS Code**.

Typical workflow:

1. Open `MainForm.form.json` → the designer appears instead of text.
2. Drag a button from the toolbox onto the form, rename it to `okButton`, set its text to "OK".
3. Double-click the button → `func (f *MainForm) onOkButtonClicked()` is created in `mainform.go`, and the cursor jumps there.
4. Write code in the normal Go editor (gopls/GoLand inspections, debugger).
5. Save → `mainform_gen.go` is regenerated. `go run .` starts the app.

The interface of the designer is in German; this document uses English names for its parts.

### Out of scope (v1)

- Custom or third-party widgets in the toolbox (fyne-x, own components) → later
- Data binding (`fyne.io/fyne/v2/data/binding`) in the designer
- Mobile-specific preview (Fyne apps still run on mobile)
- Reverse import: creating a form from existing Go code
- Custom fonts (colors, sizes and radii, however, are in scope, see 5.3)

## 2. Terms

| Term | Meaning |
|---|---|
| Form | A window (`fyne.Window`) with content. One `.form.json` = one form. |
| Control | An element on the form (widget or container). |
| Container | A control that contains other controls (Panel, VBox, Card, Tabs …). |
| Component | An element that is not visible (e.g. a file open dialog). It sits in the component tray below the form, as in WinForms. |
| Core (`fyneform`) | Go program: code generation, rendering, inserting stubs. Used by both plugins. |
| Designer UI | Web interface (JavaScript without a build step), runs in the browser embedded in the IDE. |

## 3. Architecture

```
┌──────────────────────── GoLand ─────────────────────────┐
│  Plugin (Kotlin)                                         │
│   ├─ FileEditorProvider for *.form.json                  │
│   ├─ JCEF browser ──► designer UI (HTML/TS, bundled)     │
│   ├─ Navigation to event handlers (OpenFileDescriptor)   │
│   └─ starts/manages ────┐                                │
└─────────────────────────┼────────────────────────────────┘
                          ▼  JSON lines over stdin/stdout
               ┌───────────────────────────────┐
               │ fyneform (Go, core)           │
               │  • render  → PNG + bounds     │
               │  • generate → *_gen.go        │
               │  • stub    → insert handlers  │
               └───────────────────────────────┘
```

For VS Code: a second thin shell (`vscode/`, JavaScript without a build step and without dependencies, `CustomTextEditorProvider` + webview) around **the same** designer UI and **the same** core. There, the form is a normal text document: VS Code itself handles undo, the unsaved state, auto save and restoring. The page reports every finished change, the shell turns it into a text edit, and after every save the core generates the code.

### 3.1 Why this way

- **Real Fyne rendering:** The core draws the form with Fyne itself (software renderer from `fyne.io/fyne/v2/test`, no window needed). The canvas shows an image of it. On top, the designer UI places selection frames, resize handles and guides. This makes both the appearance **and** the positions computed by Fyne layouts exact.
- **Positions come from the core:** With every render, the core returns the actual rectangles of all controls. The UI uses them for hit testing and selection. Fyne's layout rules do not have to be reimplemented.
- **Smooth dragging:** While dragging, the UI only draws a placeholder rectangle. The form is rendered again only on release (target: < 100 ms).
- **Code generation in Go:** `go/ast` and `go/format` are built into Go. This makes inserting stubs safe and identical for both IDEs.

### 3.2 Core protocol (excerpt)

One JSON message per line, request/response with an `id`.

| Method | Input | Output |
|---|---|---|
| `render` | form JSON, theme (`light`/`dark`), scale | PNG (base64), list of `{name, x, y, w, h, parent}` |
| `generate` | path of the `.form.json` | writes `*_gen.go`, returns errors/warnings |
| `ensureHandler` | form, method name, signature | writes a stub to the user file if needed, returns file + line |
| `listHandlers` | form | existing matching methods (for the event dropdown) |

The core can also be used as a CLI (`fyneform generate MainForm.form.json`), e.g. for `go:generate` or CI.

## 4. Files of a form

| File | Content | Written by |
|---|---|---|
| `mainform.form.json` | form description (source of truth) | designer |
| `mainform_gen.go` | struct, constructor, setup of all controls | core, **always overwritten** |
| `mainform.go` | event handlers and your own code | developer; the core **only appends**, never deletes |
| `assets/…` | images, embedded with `//go:embed` | copied there by the designer when you pick them |

### 4.1 Form format (example)

```json
{
  "formatVersion": 1,
  "name": "MainForm",
  "package": "main",
  "title": "Customer management",
  "size": { "w": 640, "h": 420 },
  "events": { "load": "onLoad" },
  "menu": [
    { "text": "File", "items": [
      { "name": "openItem", "text": "Open…", "shortcut": "Cmd+O", "events": { "clicked": "onOpenItemClicked" } }
    ]}
  ],
  "root": {
    "type": "Panel", "name": "root",
    "children": [
      { "type": "Label",  "name": "nameLabel", "bounds": [16, 16, 120, 36], "props": { "text": "Name:" } },
      { "type": "Entry",  "name": "nameEntry", "bounds": [140, 16, 300, 36],
        "anchor": ["top", "left", "right"], "props": { "placeHolder": "Jane Doe" } },
      { "type": "Button", "name": "okButton",  "bounds": [520, 360, 100, 36],
        "anchor": ["bottom", "right"], "props": { "text": "OK", "importance": "high" },
        "style": { "primary": "#1E7B4F", "inputRadius": 8 },
        "events": { "clicked": "onOkButtonClicked" } }
    ]
  },
  "components": [
    { "type": "FileOpenDialog", "name": "openDialog", "props": { "filter": [".csv"] } }
  ]
}
```

- Stable key order, indented → easy to read in Git diffs.
- `style` contains only overridden theme values; everything else comes from the theme.
- `bounds` only for children of a **Panel** (absolute). In layout containers, the layout determines the position.

### 4.2 Generated code (example, shortened)

```go
// Code generated by fyneform from mainform.form.json. DO NOT EDIT.
package main

type MainForm struct {
	Window    fyne.Window
	nameLabel *widget.Label
	nameEntry *widget.Entry
	okButton  *widget.Button
}

func NewMainForm(a fyne.App) *MainForm {
	f := &MainForm{Window: a.NewWindow("Customer management")}
	f.nameEntry = widget.NewEntry()
	f.nameEntry.SetPlaceHolder("Jane Doe")
	f.okButton = widget.NewButton("OK", func() { f.onOkButtonClicked() })
	f.okButton.Importance = widget.HighImportance
	// … panel with anchor layout, menu, size …
	f.onLoad()
	return f
}
```

`mainform.go` (created only the first time, afterwards only added to):

```go
package main

func (f *MainForm) onLoad() {}

func (f *MainForm) onOkButtonClicked() {
}
```

**Dependencies:** Generated code only needs Fyne. Small helper types (anchor layout, context menu wrapper) are generated once per package in `fyneform_gen.go`; there is no runtime package of ours.

## 5. Functional requirements

Priority: **M** = must (v1) · **S** = should (v1, may slip) · **C** = could (later)

### 5.1 Designer interface

| ID | Requirement | Prio |
|---|---|---|
| D1 | Four areas: toolbox (left), canvas (center), properties/events (right), component tray (below the canvas) | M |
| D2 | Document structure as a tree (all controls, nested), nodes can be expanded and collapsed, selection in sync with the canvas | M |
| D2a | Reorder in the tree by dragging and move into other containers; left/right arrow keys collapse and expand | S |
| D3 | Insert a control from the toolbox by drag and drop, or by clicking and then drawing it | M |
| D4 | Select, move, resize (8 handles), delete | M |
| D5 | Multiple selection (Shift/Cmd-click, drawing a frame) | M |
| D6 | Grid (adjustable, default 8 px) and alignment guides at neighboring edges | M |
| D7 | Move with the arrow keys (1 px, with Shift the grid size) | M |
| D8 | Undo/redo through the undo stack of the IDE | M |
| D9 | Cut/copy/paste (also between forms) | M |
| D10 | Move a control into another container by dragging | M |
| D11 | Alignment tools: left/right/top/bottom, same size, distribute evenly | S |
| D12 | Continuous zoom 25–400 %: buttons, percentage field, "Fit", ⌘/Ctrl + mouse wheel; light/dark preview can be switched | S |
| D12a | Elements of which nothing is visible in the window (label without text, empty list …) get a dashed frame with name and type in the designer. The app does not show it. | M |
| D12b | Toolbox and properties stay readable when narrow (from 180 px): the caption moves above the field | M |
| D13 | Change the order (to front/back; in layout containers = position in the list) | M |
| D14 | Set the tab order | C |

### 5.2 Properties and events

| ID | Requirement | Prio |
|---|---|---|
| E1 | List of properties per control type, in collapsible groups (General, Appearance, Layout, Behavior) | M |
| E2 | Change the name, with checks: valid Go identifier, unique in the form | M |
| E3 | Common properties: name, exported (field name in upper/lower case), position, size, anchor, visible, enabled | M |
| E4 | Anchors (top/bottom/left/right) for children of panels; behaves like WinForms when the window is enlarged | M |
| E5 | List of events per control; double-clicking a control = create its default event and jump there | M |
| E6 | Event field: type a name, choose an existing matching method (dropdown), or clear it | M |
| E7 | Form properties: title, size, fixed size, full screen, icon, main window (main app window yes/no) | M |
| E8 | Form events: `load` (at the end of the constructor), `closing` (closing can be intercepted) | M |
| E9 | Renaming a control also renames its handlers in the `.go` file on save | S |
| E10 | A click in the toolbox puts the control on the next free area; dragging puts it under the mouse | M |
| E11 | Items of List, Grid, Table, Tree and choice fields are edited in a dialog of their own | M |
| E12 | Installed fonts can be selected; they are copied to `assets/` and embedded | S |

**Naming scheme for handlers:** `on` + control name + event, e.g. `onOkButtonClicked`, `onNameEntryChanged`.

**Event "Clicked":** In the designer, the event is called `Clicked`, as in WinForms. In the generated code, it is mapped to Fyne's `OnTapped` or `Action`.

### 5.3 Appearance: colors, borders, radius

Fyne has no style properties per widget like WinForms (`BackColor`, `FlatStyle` …). The appearance always comes from the **theme**. The designer still offers the appearance per control and generates a **theme override** just for that control (`container.NewThemeOverride`, since Fyne 2.5).

| ID | Requirement | Prio |
|---|---|---|
| S1 | "Appearance" group in the properties panel. Every value is set to "Theme" (inherited) until it is overridden; overridden values are marked and can be reset one by one | M |
| S2 | Values per control: background or button color, primary color, text color, placeholder color, border color, border width, corner radius, text size, inner padding | M |
| S3 | Only values that the control type really uses are shown (e.g. no corner radius for Label) | M |
| S4 | Text style (bold, italic, monospace) for controls with a `TextStyle` (Label, Entry, Hyperlink …) | M |
| S5 | Panel and Card: background color, border color, border width, corner radius (done with a `canvas.Rectangle` behind the content) | M |
| S6 | Toolbox group "Shapes": rectangle, circle, line, text (`canvas.*`) with fill color, stroke color, stroke width, radius | S |
| S6a | Theme of the app: System, Light or Dark. It is stored in the form (`theme`) and applies to the preview and the app; Fyne has only one theme per app, so with several forms the last one created with a fixed choice counts | M |
| S7 | App theme editor: the same values globally for the whole app, separately for light and dark; generates `theme_gen.go` | S |
| S8 | Overrides are inherited by children: set on a container, they apply to everything in it | M |
| S9 | The code changes colours at run time: `f.SetColor(control, "#rrggbb")` for the text, `f.SetBgColor` for the background, also `#rrggbbaa`; `""` brings back the designed colour | S |

Generated code (example):

```go
f.saveButton = widget.NewButton("Save", func() { f.onSaveButtonClicked() })
saveButtonStyled := container.NewThemeOverride(f.saveButton, &styleTheme{
	colors: map[fyne.ThemeColorName]color.Color{theme.ColorNamePrimary: color.NRGBA{0x1E, 0x7B, 0x4F, 0xFF}},
	sizes:  map[fyne.ThemeSizeName]float32{theme.SizeNameInputRadius: 8},
})
```

`styleTheme` is a small helper type in `fyneform_gen.go` that passes values that are not set on to the active theme.

### 5.4 Toolbox (widgets v1)

| Group | Control | Fyne type | Important properties | Events |
|---|---|---|---|---|
| Basic | Label | `widget.Label` | text, alignment, bold/italic, wrapping | – |
| | Button | `widget.Button` | text, icon, importance | Clicked |
| | Entry | `widget.Entry` | text, placeholder, validation (regex) | Changed, Submitted |
| | Password | `widget.NewPasswordEntry` | like Entry | Changed, Submitted |
| | Multiline-Entry | `widget.NewMultiLineEntry` | text, line wrapping, rows | Changed |
| | Check | `widget.Check` | text, checked | Changed |
| | Select | `widget.Select` | options, selection, placeholder | Changed |
| | SelectEntry | `widget.SelectEntry` | options | Changed |
| | RadioGroup | `widget.RadioGroup` | options, horizontal orientation | Changed |
| | Slider | `widget.Slider` | min, max, step, value | Changed, ChangeEnded |
| | ProgressBar | `widget.ProgressBar` / `…Infinite` | value, infinite | – |
| | Hyperlink | `widget.Hyperlink` | text, URL | – |
| | Separator | `widget.Separator` | – | – |
| | Icon | `widget.Icon` | theme icon or image file | – |
| | Image | `canvas.Image` | file (PNG, JPG, SVG), fill mode | – |
| Data | List | `widget.List` | sample rows (preview only) | Length, CreateItem, UpdateItem, Selected |
| | Grid (tiles) | `widget.GridWrap` | tile size, items | like List |
| | Table | `widget.Table` | column headers, column widths, items | Length, CreateCell, UpdateCell, Selected |
| | Tree | `widget.Tree` | items | ChildUIDs, IsBranch, CreateNode, UpdateNode, Selected |
| Container | Panel | own anchor layout | background color (optional) | – |
| | VBox / HBox | `container.NewVBox/HBox` | – | – |
| | Grid layout | `container.NewGridWithColumns/Rows` | columns or rows | – |
| | Border | `container.NewBorder` | children at top/bottom/left/right/center | – |
| | Center | `container.NewCenter` | – | – |
| | Form layout | `container.New(layout.NewFormLayout())` | – | – |
| | Card | `widget.Card` | title, subtitle, image | – |
| | Scroll | `container.NewScroll/VScroll/HScroll` | direction | – |
| | Split | `container.NewHSplit/VSplit` | direction, split (0–1) | – |
| | Pages (tabs) | `container.AppTabs` | pages with title + icon, position of the tabs | Selected |
| Menu | Main menu | `fyne.MainMenu` | menu editor (see 5.6) | Clicked per item |
| | Context menu | `fyne.Menu` + wrapper for right-click | assigned to controls through a property | Clicked per item |
| | Toolbar | `widget.Toolbar` | actions with an icon, separators | Clicked per action — **S** |

**Data widgets:** The app also shows the items entered in the designer. The code can change them through a field (`f.list1Items`, `Rows` for Table, `Nodes` for Tree), followed by `Refresh()`. To supply the data yourself, assign the data events (Length, CreateItem …). Fyne needs them together, so they are always assigned or removed together. The items then only serve the preview.

### 5.5 Components (not visible)

| ID | Component | Generates | Prio |
|---|---|---|---|
| K1 | FileOpenDialog | field + `f.openDialog.Show()`, filter, start folder; event `Selected` | S |
| K2 | FileSaveDialog | like K1; event `Selected` | S |
| K3 | FolderDialog | event `Selected` | S |
| K4 | ConfirmDialog | title, text; event `Answered(ok bool)` | S |
| K5 | Info/error dialog | without a component; a code snippet in the handler is enough (`dialog.ShowInformation`) | – |

**Size:** K1–K4 have the properties width and height (px, empty = Fyne's normal size). In the app, the dialog can be enlarged by dragging its bottom right corner. It stays centered and becomes at most as large as the window, because Fyne draws dialogs inside the window.

### 5.6 Menu editor

| ID | Requirement | Prio |
|---|---|---|
| M1 | Edit the main menu directly on the form (click items, type, Enter = next item) | M |
| M2 | Submenus, separators, keyboard shortcuts, check marks (`Checked`), disabled | M |
| M3 | Context menus as named menus in the component tray; the control property "Context menu" selects one of them | M |
| M4 | Double-clicking a menu item = create its handler and jump there | M |

### 5.7 Images and resources

| ID | Requirement | Prio |
|---|---|---|
| R1 | Choose an image (PNG, JPG, SVG) → it is copied to `assets/` in the package folder | M |
| R2 | Embedded with `//go:embed` + `fyne.NewStaticResource` in the generated code | M |
| R3 | Theme icons (`theme.DocumentSaveIcon()` …) from a list with a preview | M |
| R4 | Drag images from `assets/` in the project tree onto the canvas | C |

### 5.8 Project and preview

| ID | Requirement | Prio |
|---|---|---|
| P1 | New form: right-click a folder → "New Fyne form" → creates `.form.json`, `_gen.go`, `.go` | M |
| P2 | If there is no `main.go`: offer to create one (`app.New()`, show the form, `ShowAndRun`) | M |
| P3 | Generate on save; in addition an action "Regenerate code" | M |
| P4 | "Run form": starts the package with `go run` through a GoLand run configuration | S |
| P5 | Errors (invalid names, missing images, missing `go.mod`) as an IDE message, never as a silent failure | M |
| P6 | Several forms per package; forms can open each other (`NewSettingsForm(a).Window.Show()`) | M |

## 6. Non-functional requirements

| ID | Requirement |
|---|---|
| N1 | **No data loss:** The user file (`mainform.go`) is only added to, never shortened. Unsaved designer changes follow the normal save model of the IDE. |
| N2 | **Performance:** Redraw after a change < 100 ms with 100 controls; dragging without noticeable delay. |
| N3 | **Platforms:** macOS, Windows, Linux (wherever GoLand and Fyne run). |
| N4 | **Versions:** GoLand ≥ 2025.3, Go ≥ 1.24, Fyne ≥ 2.6, VS Code ≥ 1.95. |
| N5 | **Generated code** is `gofmt`-clean, has no `go vet` warnings, and is easy to read. |
| N6 | **No lock-in:** The project can still be built without the plugin; generation also works through the CLI. |
| N7 | **Operation:** All designer actions can also be reached with the keyboard; shortcuts as usual in GoLand. |
| N8 | **Format version** in every `.form.json`; later versions migrate old files automatically. |

## 7. Milestones

| # | Result | Can be checked by |
|---|---|---|
| M1 | **Core:** format, `generate`, `render`, `ensureHandler` for basic widgets + Panel with anchors | tests + CLI: generate a sample form, `go run` shows the window |
| M2 | **Designer UI in the browser** (standalone, with a local core): toolbox, canvas, properties, selection, dragging | build and save a form in the browser |
| M3 | **GoLand plugin:** editor for `.form.json`, undo/redo, double-click → handler, new form, run | the whole workflow from section 1 in GoLand |
| M4 | **Complete toolbox:** layout containers, data widgets, images, menus, context menus, pages, components | sample app "Customer management" without manual work on the UI code |
| M5 | **VS Code plugin** with the same UI and the same core (`vscode/build.sh` builds one `.vsix` for all systems) | the workflow from section 1 in VS Code |

## 8. Acceptance criteria v1 (after M4)

1. An app with a main menu, tabs, a list, form fields, an image and a context menu can be put together completely in the designer.
2. The running app (`go run .`) looks like the designer canvas.
3. Enlarging the window behaves according to the anchors and layout containers.
4. Deleting a control only removes untouched, empty handlers from `mainform.go`. Handlers with code stay and are listed in the designer as "Handlers without a control" with "Show" and "Delete" (with confirmation).
5. Generated files pass `gofmt -l` and `go vet` without any message.

## 9. Risks and open points

| Topic | Risk | Approach |
|---|---|---|
| Does the core need CGO? | Fyne's software renderer might require CGO/OpenGL after all through dependencies | Check first in M1. Fyne developers have CGO set up anyway. |
| Delivering the core | Ready-made binaries per platform vs. building on first start with the user's Go | Solved since plugin 0.4.0: the plugin brings programs for macOS, Windows and Linux (amd64 and arm64 each). A fyneform installed by the user takes precedence |
| Theme values | In Fyne, some sizes (radius, border) apply to all input controls together; an override on a container therefore affects all of them in it | Intended (S8); the designer shows which children are affected |
| Fyne version | The core renders with its own Fyne version, the project may use a different one | The core pins a version; a difference is shown as a hint |
| Context menu on Entry | Entry has a context menu of its own (copy/paste) | Disable the property for Entry types or append items; decide in M4 |
| JCEF | Missing JCEF runtime in rare GoLand setups | Clear error message pointing to the standard JBR |
| Build environment | No JDK is installed on the development Mac | The Gradle toolchain downloads JDK 21 automatically, or use GoLand's JBR |

---

### Next step: mockups

Planned views:

1. Main view of the designer in GoLand (toolbox, canvas with a selection, properties)
2. Properties panel, "Events" tab
3. Menu editor on the form + assigning a context menu
4. Image/icon picker
5. "New Fyne form" dialog
