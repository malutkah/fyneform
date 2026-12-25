# FyneForm

Grafischer Formular-Designer für Go-Apps mit [Fyne](https://fyne.io), nach dem Vorbild von Windows Forms. Er läuft als Plugin in **GoLand** und **VS Code** und ohne Plugin im Browser.

Controls auf das Formular ziehen, Eigenschaften und Events einstellen, speichern: Daraus entsteht normaler Go-Code. Die Vorschau zeichnet Fyne selbst, sie sieht also aus wie die fertige App.

## Installieren

Fertige Pakete liegen unter [Releases](../../releases/latest), die Anleitung steht dort dabei. Zum Bauen der Apps braucht der Rechner Go und einen C-Compiler, wie bei jeder Fyne-App.

## So funktioniert es

Zu einem Formular `MainForm` gehören diese Dateien:

| Datei | Inhalt |
|---|---|
| `mainform.form.json` | das Formular, wie es der Designer speichert |
| `mainform_gen.go` | erzeugter Code, wird bei jedem Speichern neu geschrieben |
| `mainform.go` | deine Event-Handler, der Designer ergänzt nur fehlende |
| `fyneform_gen.go` | gemeinsamer Hilfscode, erzeugt |

So startet die App:

```go
func main() {
	a := app.New()
	NewMainForm(a).Window.ShowAndRun()
}
```

Controls sind Felder des Formulars, zum Beispiel `f.nameEntry.SetText("Anna")`.

## Ohne Plugin

```bash
go install ./cmd/fyneform
fyneform new MainForm meinprojekt                        # Formular, Code und main.go anlegen
(cd meinprojekt && go mod init meinprojekt && go mod tidy)  # nur bei einem neuen Projekt
fyneform design meinprojekt/mainform.form.json           # Designer im Browser öffnen
fyneform generate meinprojekt                            # Code aller Formulare neu erzeugen
fyneform render meinprojekt/mainform.form.json bild.png  # Formular als Bild
```

## Entwickeln

| Ordner | Inhalt |
|---|---|
| `cmd/fyneform` | das Programm und die Designer-Oberfläche (`web/`) |
| `internal` | Formularmodell, Controls, Code-Erzeugung, Vorschau, Hilfscode der Apps |
| `goland` | Plugin für GoLand (Kotlin) |
| `vscode` | Erweiterung für VS Code |
| `examples` | zwei Beispiel-Apps |

```bash
go test ./...                                                 # Tests
go run ./examples/showcase                                    # Beispiel starten
go run ./cmd/fyneform design examples/showcase/showform.form.json
sh vscode/build.sh                                            # vscode/dist/fyneform-<version>.vsix
```

Das GoLand-Plugin baut Gradle mit dem Java von GoLand:

```bash
cd goland
export JAVA_HOME=/Applications/GoLand.app/Contents/jbr/Contents/Home
gradle buildPlugin -Porg.gradle.java.installations.paths=$JAVA_HOME   # build/distributions/*.zip
gradle publishLocal -Porg.gradle.java.installations.paths=$JAVA_HOME  # dem eigenen GoLand als Update anbieten
```

Beide Pakete enthalten das Programm für macOS, Windows und Linux. Gebaut werden sie auf einem Mac, weil das macOS-Programm cgo braucht.

**Neue Version:** Nummer in `vscode/package.json` und `goland/build.gradle.kts` erhöhen, dann `./release.sh OWNER/REPO push`. Ohne `push` baut das Skript nur nach `release/`. `INSTALL.md` ist die Vorlage für die Anleitung auf der Release-Seite.
