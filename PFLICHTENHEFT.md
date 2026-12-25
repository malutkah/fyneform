# Pflichtenheft: Fyne Form Designer

Version 0.1 · 21.12.2026 · Status: Entwurf zur Abstimmung

## 1. Ziel

Ein grafischer Formular-Designer für Go-Apps mit [Fyne](https://fyne.io) – nach dem Vorbild des Windows-Forms-Designers. Der Designer läuft **innerhalb der IDE**: zuerst **GoLand**, danach **VS Code**.

Typischer Ablauf:

1. `MainForm.form.json` öffnen → statt Text erscheint der Designer.
2. Button aus der Toolbox auf das Formular ziehen, in `okButton` umbenennen, Text auf „OK“ setzen.
3. Doppelklick auf den Button → in `mainform.go` wird `func (f *MainForm) onOkButtonClicked()` angelegt, der Cursor springt dorthin.
4. Code im normalen Go-Editor schreiben (gopls/GoLand-Inspektionen, Debugger).
5. Speichern → `mainform_gen.go` wird neu erzeugt. `go run .` startet die App.

### Nicht im Umfang (v1)

- Eigene/fremde Widgets in der Toolbox (fyne-x, eigene Komponenten) → später
- Data Binding (`fyne.io/fyne/v2/data/binding`) im Designer
- Mobile-spezifische Vorschau (Fyne-Apps laufen trotzdem mobil)
- Rückwärts-Import: aus bestehendem Go-Code ein Formular erzeugen
- Eigene Schriftarten (Farben, Größen und Radien gehören dagegen zum Umfang, siehe 5.3)

## 2. Begriffe

| Begriff | Bedeutung |
|---|---|
| Formular | Ein Fenster (`fyne.Window`) mit Inhalt. Eine `.form.json` = ein Formular. |
| Control | Ein Element auf dem Formular (Widget oder Container). |
| Container | Control, das andere Controls enthält (Panel, VBox, Card, Tabs …). |
| Komponente | Nicht sichtbares Element (z. B. Datei-öffnen-Dialog). Liegt in der Komponentenleiste unter dem Formular, wie in WinForms. |
| Kern (`fyneform`) | Go-Programm: Codegenerierung, Rendering, Stub-Einfügen. Von beiden Plugins genutzt. |
| Designer-UI | Web-Oberfläche (JavaScript ohne Build-Schritt), läuft im IDE-eingebetteten Browser. |

## 3. Architektur

```
┌──────────────────────── GoLand ─────────────────────────┐
│  Plugin (Kotlin)                                         │
│   ├─ FileEditorProvider für *.form.json                  │
│   ├─ JCEF-Browser ──► Designer-UI (HTML/TS, gebündelt)   │
│   ├─ Navigation zu Event-Handlern (OpenFileDescriptor)   │
│   └─ startet/verwaltet ─┐                                │
└─────────────────────────┼────────────────────────────────┘
                          ▼  JSON-Zeilen über stdin/stdout
               ┌───────────────────────────────┐
               │ fyneform (Go, Kern)           │
               │  • render  → PNG + Bounds     │
               │  • generate → *_gen.go        │
               │  • stub    → Handler einfügen │
               └───────────────────────────────┘
```

Für VS Code: eine zweite dünne Hülle (`vscode/`, JavaScript ohne Build-Schritt und ohne Abhängigkeiten, `CustomTextEditorProvider` + Webview) um **dieselbe** Designer-UI und **denselben** Kern. Das Formular ist dort ein normales Textdokument: Rückgängig, „ungespeichert“, automatisches Speichern und Wiederherstellen macht VS Code selbst. Die Seite meldet jede fertige Änderung, die Hülle macht daraus eine Textänderung, und nach jedem Speichern erzeugt der Kern den Code.

### 3.1 Warum so

- **Echtes Fyne-Rendering:** Der Kern zeichnet das Formular mit Fyne selbst (Software-Renderer aus `fyne.io/fyne/v2/test`, kein Fenster nötig). Die Leinwand zeigt ein Bild davon. Darüber legt die Designer-UI Auswahlrahmen, Ziehgriffe und Hilfslinien. Damit stimmen Aussehen **und** die von Fyne-Layouts berechneten Positionen exakt.
- **Positionen kommen vom Kern:** Zu jedem Render liefert der Kern die tatsächlichen Rechtecke aller Controls. Die UI nutzt sie für Klick-Treffer und Auswahl. Fyne-Layoutregeln müssen nicht nachprogrammiert werden.
- **Flüssiges Ziehen:** Während des Ziehens zeichnet die UI nur ein Platzhalter-Rechteck. Erst beim Loslassen wird neu gerendert (Ziel: < 100 ms).
- **Codegenerierung in Go:** `go/ast` und `go/format` sind in Go eingebaut. Stub-Einfügen ist damit sicher und für beide IDEs gleich.

### 3.2 Kern-Protokoll (Auszug)

Eine JSON-Nachricht pro Zeile, Anfrage/Antwort mit `id`.

| Methode | Eingabe | Ausgabe |
|---|---|---|
| `render` | Formular-JSON, Theme (`light`/`dark`), Skalierung | PNG (base64), Liste `{name, x, y, w, h, parent}` |
| `generate` | Pfad der `.form.json` | schreibt `*_gen.go`, liefert Fehler/Warnungen |
| `ensureHandler` | Formular, Methodenname, Signatur | schreibt Stub in Benutzerdatei falls nötig, liefert Datei + Zeile |
| `listHandlers` | Formular | vorhandene passende Methoden (für Event-Dropdown) |

Der Kern wird auch als CLI nutzbar sein (`fyneform generate MainForm.form.json`), z. B. für `go:generate` oder CI.

## 4. Dateien eines Formulars

| Datei | Inhalt | Wer schreibt |
|---|---|---|
| `mainform.form.json` | Formularbeschreibung (Quelle der Wahrheit) | Designer |
| `mainform_gen.go` | Struct, Konstruktor, Aufbau aller Controls | Kern, wird **immer überschrieben** |
| `mainform.go` | Event-Handler und eigener Code | Entwickler; Kern **fügt nur an**, löscht nie |
| `assets/…` | Bilder, per `//go:embed` eingebunden | Designer kopiert beim Auswählen hinein |

### 4.1 Formularformat (Beispiel)

```json
{
  "formatVersion": 1,
  "name": "MainForm",
  "package": "main",
  "title": "Kundenverwaltung",
  "size": { "w": 640, "h": 420 },
  "events": { "load": "onLoad" },
  "menu": [
    { "text": "Datei", "items": [
      { "name": "openItem", "text": "Öffnen…", "shortcut": "Cmd+O", "events": { "clicked": "onOpenItemClicked" } }
    ]}
  ],
  "root": {
    "type": "Panel", "name": "root",
    "children": [
      { "type": "Label",  "name": "nameLabel", "bounds": [16, 16, 120, 36], "props": { "text": "Name:" } },
      { "type": "Entry",  "name": "nameEntry", "bounds": [140, 16, 300, 36],
        "anchor": ["top", "left", "right"], "props": { "placeHolder": "Max Mustermann" } },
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

- Stabile Schlüsselreihenfolge, eingerückt → gut lesbar in Git-Diffs.
- `style` enthält nur überschriebene Theme-Werte; alles andere kommt aus dem Theme.
- `bounds` nur bei Kindern eines **Panel** (absolut). In Layout-Containern bestimmt das Layout die Position.

### 4.2 Erzeugter Code (Beispiel, gekürzt)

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
	f := &MainForm{Window: a.NewWindow("Kundenverwaltung")}
	f.nameEntry = widget.NewEntry()
	f.nameEntry.SetPlaceHolder("Max Mustermann")
	f.okButton = widget.NewButton("OK", func() { f.onOkButtonClicked() })
	f.okButton.Importance = widget.HighImportance
	// … Panel mit Anker-Layout, Menü, Größe …
	f.onLoad()
	return f
}
```

`mainform.go` (nur beim ersten Mal angelegt, danach nur ergänzt):

```go
package main

func (f *MainForm) onLoad() {}

func (f *MainForm) onOkButtonClicked() {
}
```

**Abhängigkeiten:** Erzeugter Code braucht nur Fyne. Kleine Hilfstypen (Anker-Layout, Kontextmenü-Hülle) werden einmal pro Paket in `fyneform_gen.go` erzeugt – kein Laufzeit-Paket von uns.

## 5. Funktionale Anforderungen

Priorität: **M** = Muss (v1) · **S** = Soll (v1, darf rutschen) · **K** = Kann (später)

### 5.1 Designer-Oberfläche

| ID | Anforderung | Prio |
|---|---|---|
| D1 | Vier Bereiche: Toolbox (links), Leinwand (Mitte), Eigenschaften/Events (rechts), Komponentenleiste (unter der Leinwand) | M |
| D2 | Dokumentstruktur als Baum (alle Controls, verschachtelt), Knoten ein- und ausklappbar, Auswahl synchron mit Leinwand | M |
| D2a | Im Baum per Drag umsortieren und in andere Container verschieben; Pfeiltasten links/rechts klappen ein und aus | S |
| D3 | Control aus Toolbox per Drag & Drop oder Klick-dann-Aufziehen einfügen | M |
| D4 | Auswählen, Verschieben, Größe ändern (8 Griffe), Löschen | M |
| D5 | Mehrfachauswahl (Shift/Cmd-Klick, Rahmen aufziehen) | M |
| D6 | Raster (einstellbar, Standard 8 px) und Ausrichtungs-Hilfslinien an Nachbarkanten | M |
| D7 | Verschieben mit Pfeiltasten (1 px, mit Shift Rastergröße) | M |
| D8 | Rückgängig/Wiederholen über den IDE-Undo-Stack | M |
| D9 | Ausschneiden/Kopieren/Einfügen (auch zwischen Formularen) | M |
| D10 | Control per Drag in einen anderen Container verschieben | M |
| D11 | Ausrichten-Werkzeuge: links/rechts/oben/unten, gleiche Größe, gleich verteilen | S |
| D12 | Zoom stufenlos 25–400 %: Knöpfe, Prozentfeld, „Einpassen“, ⌘/Strg + Mausrad; Hell-/Dunkel-Vorschau umschaltbar | S |
| D12a | Elemente, von denen im Fenster nichts zu sehen ist (Label ohne Text, leere Liste …), bekommen im Designer einen gestrichelten Rahmen mit Name und Typ. Die App zeigt ihn nicht. | M |
| D12b | Toolbox und Eigenschaften bleiben auch schmal (ab 180 px) lesbar: Beschriftung rückt über das Feld | M |
| D13 | Reihenfolge ändern (nach vorne/hinten; in Layout-Containern = Position in der Liste) | M |
| D14 | Tab-Reihenfolge festlegen | K |

### 5.2 Eigenschaften und Events

| ID | Anforderung | Prio |
|---|---|---|
| E1 | Eigenschaftenliste je Control-Typ, in ein- und ausklappbaren Gruppen (Allgemein, Darstellung, Layout, Verhalten) | M |
| E2 | Name ändern mit Prüfung: gültiger Go-Bezeichner, eindeutig im Formular | M |
| E3 | Gemeinsame Eigenschaften: Name, Exportiert (Feld groß/klein geschrieben), Position, Größe, Anker, Sichtbar, Aktiviert | M |
| E4 | Anker (oben/unten/links/rechts) für Kinder von Panels – Verhalten wie WinForms beim Vergrößern des Fensters | M |
| E5 | Event-Liste je Control; Doppelklick auf Control = Standard-Event anlegen und hinspringen | M |
| E6 | Event-Feld: Name eingeben, vorhandene passende Methode wählen (Dropdown) oder leeren | M |
| E7 | Formular-Eigenschaften: Titel, Größe, feste Größe, Vollbild, Icon, Hauptfenster (Haupt-App-Fenster ja/nein) | M |
| E8 | Formular-Events: `load` (am Ende des Konstruktors), `closing` (Schließen abfangbar) | M |
| E9 | Umbenennen eines Controls benennt beim Speichern seine Handler in der `.go`-Datei mit um | S |
| E10 | Klick in der Toolbox setzt das Control auf die nächste freie Fläche; Ziehen setzt es unter die Maus | M |
| E11 | Einträge von List, Grid, Table, Tree und Auswahlfeldern werden in einem eigenen Dialog bearbeitet | M |
| E12 | Installierte Schriften sind auswählbar und werden nach `assets/` kopiert und eingebettet | S |

**Namensschema für Handler:** `on` + Control-Name + Event, z. B. `onOkButtonClicked`, `onNameEntryChanged`.

**Event „Clicked“:** Im Designer heißt das Event wie in WinForms `Clicked`. Im erzeugten Code wird es auf Fynes `OnTapped` bzw. `Action` abgebildet.

### 5.3 Darstellung: Farben, Rahmen, Radius

Fyne kennt keine Stil-Eigenschaften pro Widget wie WinForms (`BackColor`, `FlatStyle` …). Das Aussehen kommt immer aus dem **Theme**. Der Designer bietet die Darstellung trotzdem pro Control an und erzeugt dafür einen **Theme-Override** nur für dieses Control (`container.NewThemeOverride`, seit Fyne 2.5).

| ID | Anforderung | Prio |
|---|---|---|
| S1 | Gruppe „Darstellung“ im Eigenschaften-Panel. Jeder Wert steht auf „Theme“ (geerbt), bis er überschrieben wird; überschriebene Werte sind markiert und einzeln zurücksetzbar | M |
| S2 | Werte pro Control: Hintergrund- bzw. Button-Farbe, Primärfarbe, Textfarbe, Platzhalterfarbe, Rahmenfarbe, Rahmenbreite, Eckenradius, Textgröße, Innenabstand | M |
| S3 | Es werden nur Werte angezeigt, die der Control-Typ wirklich nutzt (z. B. kein Eckenradius bei Label) | M |
| S4 | Textstil (fett, kursiv, Monospace) bei Controls mit `TextStyle` (Label, Entry, Hyperlink …) | M |
| S5 | Panel und Card: Hintergrundfarbe, Rahmenfarbe, Rahmenbreite, Eckenradius (umgesetzt mit `canvas.Rectangle` hinter dem Inhalt) | M |
| S6 | Toolbox-Gruppe „Formen“: Rechteck, Kreis, Linie, Text (`canvas.*`) mit Füllfarbe, Strichfarbe, Strichbreite, Radius | S |
| S6a | Theme der App: System, Hell oder Dunkel. Steht im Formular (`theme`), gilt in Vorschau und App; Fyne kennt nur ein Theme pro App, bei mehreren Formularen zählt das zuletzt erzeugte mit fester Wahl | M |
| S7 | App-Theme-Editor: dieselben Werte global für die ganze App, getrennt für hell und dunkel; erzeugt `theme_gen.go` | S |
| S8 | Overrides vererben sich an Kinder: an einem Container gesetzt, gelten sie für alles darin | M |

Erzeugter Code (Beispiel):

```go
f.saveButton = widget.NewButton("Speichern", func() { f.onSaveButtonClicked() })
saveButtonStyled := container.NewThemeOverride(f.saveButton, &styleTheme{
	colors: map[fyne.ThemeColorName]color.Color{theme.ColorNamePrimary: color.NRGBA{0x1E, 0x7B, 0x4F, 0xFF}},
	sizes:  map[fyne.ThemeSizeName]float32{theme.SizeNameInputRadius: 8},
})
```

`styleTheme` ist ein kleiner Hilfstyp in `fyneform_gen.go`, der nicht gesetzte Werte an das aktive Theme weiterreicht.

### 5.4 Toolbox (Widgets v1)

| Gruppe | Control | Fyne-Typ | Wichtige Eigenschaften | Events |
|---|---|---|---|---|
| Basis | Label | `widget.Label` | Text, Ausrichtung, Fett/Kursiv, Umbruch | – |
| | Button | `widget.Button` | Text, Icon, Wichtigkeit | Clicked |
| | Entry | `widget.Entry` | Text, Platzhalter, Validierung (Regex) | Changed, Submitted |
| | Password | `widget.NewPasswordEntry` | wie Entry | Changed, Submitted |
| | Multiline-Entry | `widget.NewMultiLineEntry` | Text, Zeilenumbruch, Zeilen | Changed |
| | Check | `widget.Check` | Text, Haken gesetzt | Changed |
| | Select | `widget.Select` | Optionen, Auswahl, Platzhalter | Changed |
| | SelectEntry | `widget.SelectEntry` | Optionen | Changed |
| | RadioGroup | `widget.RadioGroup` | Optionen, Ausrichtung horizontal | Changed |
| | Slider | `widget.Slider` | Min, Max, Schritt, Wert | Changed, ChangeEnded |
| | ProgressBar | `widget.ProgressBar` / `…Infinite` | Wert, Endlos | – |
| | Hyperlink | `widget.Hyperlink` | Text, URL | – |
| | Separator | `widget.Separator` | – | – |
| | Icon | `widget.Icon` | Theme-Icon oder Bilddatei | – |
| | Image | `canvas.Image` | Datei (PNG, JPG, SVG), Füllmodus | – |
| Daten | List | `widget.List` | Beispielzeilen (nur Vorschau) | Length, CreateItem, UpdateItem, Selected |
| | Grid (Kacheln) | `widget.GridWrap` | Kachelgröße, Einträge | wie List |
| | Table | `widget.Table` | Spaltenköpfe, Spaltenbreiten, Einträge | Length, CreateCell, UpdateCell, Selected |
| | Tree | `widget.Tree` | Einträge | ChildUIDs, IsBranch, CreateNode, UpdateNode, Selected |
| Container | Panel | eigenes Anker-Layout | Hintergrundfarbe (optional) | – |
| | VBox / HBox | `container.NewVBox/HBox` | – | – |
| | Grid-Layout | `container.NewGridWithColumns/Rows` | Spalten oder Zeilen | – |
| | Border | `container.NewBorder` | Kinder auf Oben/Unten/Links/Rechts/Mitte | – |
| | Center | `container.NewCenter` | – | – |
| | Form-Layout | `container.New(layout.NewFormLayout())` | – | – |
| | Card | `widget.Card` | Titel, Untertitel, Bild | – |
| | Scroll | `container.NewScroll/VScroll/HScroll` | Richtung | – |
| | Split | `container.NewHSplit/VSplit` | Richtung, Teilung (0–1) | – |
| | Pages (Tabs) | `container.AppTabs` | Seiten mit Titel + Icon, Position der Reiter | Selected |
| Menü | Hauptmenü | `fyne.MainMenu` | Menü-Editor (siehe 5.6) | Clicked je Eintrag |
| | Kontextmenü | `fyne.Menu` + Hülle für Rechtsklick | wird Controls per Eigenschaft zugewiesen | Clicked je Eintrag |
| | Toolbar | `widget.Toolbar` | Aktionen mit Icon, Trenner | Clicked je Aktion — **S** |

**Daten-Widgets:** Die im Designer eingetragenen Einträge zeigt auch die App. Der Code kann sie über ein Feld ändern (`f.list1Items`, bei Table `Rows`, bei Tree `Nodes`), danach `Refresh()`. Wer die Daten selbst liefern will, belegt die Daten-Events (Length, CreateItem …). Fyne braucht sie gemeinsam, deshalb werden sie immer zusammen belegt oder gelöst. Dann dienen die Einträge nur der Vorschau.

### 5.5 Komponenten (nicht sichtbar)

| ID | Komponente | Erzeugt | Prio |
|---|---|---|---|
| K1 | FileOpenDialog | Feld + `f.openDialog.Show()`, Filter, Startordner; Event `Selected` | S |
| K2 | FileSaveDialog | wie K1; Event `Selected` | S |
| K3 | FolderDialog | Event `Selected` | S |
| K4 | ConfirmDialog | Titel, Text; Event `Answered(ok bool)` | S |
| K5 | Info-/Fehlerdialog | ohne Komponente – Code-Snippet im Handler genügt (`dialog.ShowInformation`) | – |

**Größe:** K1–K4 haben die Eigenschaften Breite und Höhe (px, leer = normale Größe von Fyne). In der App lässt sich der Dialog an der Ecke unten rechts größer ziehen. Er bleibt mittig und wird höchstens so groß wie das Fenster, denn Fyne zeichnet Dialoge in das Fenster hinein.

### 5.6 Menü-Editor

| ID | Anforderung | Prio |
|---|---|---|
| M1 | Hauptmenü direkt am Formular bearbeiten (Einträge klicken, tippen, Enter = nächster Eintrag) | M |
| M2 | Untermenüs, Trenner, Tastenkürzel, Haken (`Checked`), deaktiviert | M |
| M3 | Kontextmenüs als benannte Menüs in der Komponentenleiste; Control-Eigenschaft „Kontextmenü“ wählt eines aus | M |
| M4 | Doppelklick auf Menüeintrag = Handler anlegen und hinspringen | M |

### 5.7 Bilder und Ressourcen

| ID | Anforderung | Prio |
|---|---|---|
| R1 | Bild auswählen (PNG, JPG, SVG) → wird nach `assets/` im Paketordner kopiert | M |
| R2 | Einbindung per `//go:embed` + `fyne.NewStaticResource` im erzeugten Code | M |
| R3 | Theme-Icons (`theme.DocumentSaveIcon()` …) aus einer Auswahlliste mit Vorschau | M |
| R4 | Bilder aus `assets/` per Drag aus dem Projektbaum auf die Leinwand ziehen | K |

### 5.8 Projekt und Vorschau

| ID | Anforderung | Prio |
|---|---|---|
| P1 | Neues Formular: Rechtsklick auf Ordner → „Neues Fyne-Formular“ → legt `.form.json`, `_gen.go`, `.go` an | M |
| P2 | Wenn kein `main.go` existiert: Angebot, eins anzulegen (`app.New()`, Formular zeigen, `ShowAndRun`) | M |
| P3 | Erzeugen beim Speichern; zusätzlich Aktion „Code neu erzeugen“ | M |
| P4 | „Formular ausführen“: startet das Paket mit `go run` über eine GoLand-Run-Konfiguration | S |
| P5 | Fehler (ungültige Namen, fehlende Bilder, fehlende `go.mod`) als IDE-Meldung, nie als stiller Abbruch | M |
| P6 | Mehrere Formulare pro Paket; Formulare können einander öffnen (`NewSettingsForm(a).Window.Show()`) | M |

## 6. Nicht-funktionale Anforderungen

| ID | Anforderung |
|---|---|
| N1 | **Kein Datenverlust:** Benutzerdatei (`mainform.go`) wird nur ergänzt, nie gekürzt. Ungespeicherte Designer-Änderungen folgen dem normalen IDE-Speichermodell. |
| N2 | **Performance:** Neuzeichnen nach Änderung < 100 ms bei 100 Controls; Ziehen ohne spürbare Verzögerung. |
| N3 | **Plattformen:** macOS, Windows, Linux (dort, wo GoLand und Fyne laufen). |
| N4 | **Versionen:** GoLand ≥ 2025.3, Go ≥ 1.24, Fyne ≥ 2.6, VS Code ≥ 1.95. |
| N5 | **Erzeugter Code** ist `gofmt`-sauber, ohne Warnungen von `go vet`, und gut lesbar. |
| N6 | **Kein Lock-in:** Ohne Plugin bleibt das Projekt baubar; Generierung geht auch per CLI. |
| N7 | **Bedienung:** Alle Designer-Aktionen auch per Tastatur erreichbar; Tastenkürzel wie in GoLand üblich. |
| N8 | **Formatversion** in jeder `.form.json`; spätere Versionen migrieren alte Dateien automatisch. |

## 7. Meilensteine

| # | Ergebnis | Prüfbar durch |
|---|---|---|
| M1 | **Kern:** Format, `generate`, `render`, `ensureHandler` für Basis-Widgets + Panel mit Ankern | Tests + CLI: Beispielformular erzeugen, `go run` zeigt das Fenster |
| M2 | **Designer-UI im Browser** (eigenständig, mit lokalem Kern): Toolbox, Leinwand, Eigenschaften, Auswahl, Ziehen | Formular im Browser bauen und speichern |
| M3 | **GoLand-Plugin:** Editor für `.form.json`, Undo/Redo, Doppelklick → Handler, Neues Formular, Run | Ablauf aus Abschnitt 1 komplett in GoLand |
| M4 | **Vollständige Toolbox:** Layout-Container, Daten-Widgets, Bilder, Menüs, Kontextmenüs, Pages, Komponenten | Beispiel-App „Kundenverwaltung“ ohne Handarbeit am UI-Code |
| M5 | **VS-Code-Plugin** mit derselben UI und demselben Kern (`vscode/build.sh` baut eine `.vsix` für alle Systeme) | Ablauf aus Abschnitt 1 in VS Code |

## 8. Abnahmekriterien v1 (nach M4)

1. Eine App mit Hauptmenü, Tabs, Liste, Formularfeldern, Bild und Kontextmenü lässt sich vollständig im Designer zusammenstellen.
2. Die laufende App (`go run .`) sieht aus wie die Designer-Leinwand.
3. Vergrößern des Fensters verhält sich gemäß Ankern und Layout-Containern.
4. Löschen eines Controls entfernt nur unberührte, leere Handler aus `mainform.go`. Handler mit Code bleiben und stehen im Designer als „Handler ohne Control“ mit „Zeigen“ und „Löschen“ (mit Rückfrage).
5. Erzeugte Dateien bestehen `gofmt -l` und `go vet` ohne Meldung.

## 9. Risiken und offene Punkte

| Thema | Risiko | Umgang |
|---|---|---|
| Kern braucht CGO? | Der Fyne-Software-Renderer könnte über Abhängigkeiten doch CGO/OpenGL verlangen | In M1 zuerst prüfen. Fyne-Entwickler haben CGO ohnehin eingerichtet. |
| Kern-Auslieferung | Fertige Binaries pro Plattform vs. Bauen beim ersten Start mit dem Go des Nutzers | Gelöst ab Plugin 0.4.0: Das Plugin bringt Programme für macOS, Windows und Linux (je amd64 und arm64) mit. Ein selbst installiertes fyneform hat Vorrang |
| Theme-Werte | Manche Größen (Radius, Rahmen) gelten in Fyne für alle Eingabe-Controls gemeinsam; ein Override am Container trifft also alle darin | So gewollt (S8); der Designer zeigt an, welche Kinder betroffen sind |
| Fyne-Version | Kern rendert mit seiner Fyne-Version, Projekt nutzt evtl. eine andere | Kern pinnt eine Version; Abweichung wird als Hinweis angezeigt |
| Kontextmenü auf Entry | Entry hat ein eigenes Kontextmenü (Kopieren/Einfügen) | Für Entry-Typen Eigenschaft deaktiviert oder Einträge anhängen – in M4 entscheiden |
| JCEF | In seltenen GoLand-Setups ohne JCEF-Laufzeit | Klare Fehlermeldung mit Hinweis auf Standard-JBR |
| Build-Umgebung | Auf diesem Mac ist kein JDK installiert | Gradle-Toolchain lädt JDK 21 automatisch, oder GoLands JBR nutzen |

---

### Nächster Schritt: Mockups

Geplante Ansichten:

1. Designer-Hauptansicht in GoLand (Toolbox, Leinwand mit Auswahl, Eigenschaften)
2. Eigenschaften-Panel, Reiter „Events“
3. Menü-Editor am Formular + Kontextmenü-Zuweisung
4. Bild-/Icon-Auswahl
5. Dialog „Neues Fyne-Formular“
