# Fyne Designer

Grafischer Formular-Designer für Go-Apps mit [Fyne](https://fyne.io), nach dem Vorbild von Windows Forms. Formulare liegen als `*.form.json` im Projekt; beim Speichern entsteht daraus normaler Go-Code.

**Voraussetzungen:** Go ab 1.24 und ein C-Compiler, weil Fyne einen braucht (macOS: Xcode Command Line Tools, Windows: MinGW-w64, Linux: gcc). Das Programm `fyneform` liegt der Erweiterung bei.

## So geht es

1. Rechtsklick auf einen Ordner im Explorer, dann **Neues Fyne-Formular …**. Oder über die Befehlspalette: **Fyne: Neues Fyne-Formular …**.
2. Controls aus der Toolbox auf das Formular ziehen, rechts Eigenschaften und Events einstellen.
3. Doppelklick auf ein Control öffnet seinen Event-Handler im Code.
4. Oben rechts im Tab: ▷ speichert und startet die App, daneben öffnet ein Knopf den Code zum Formular.

Rückgängig, Speichern und automatisches Speichern sind die von VS Code. Eine `*.form.json` lässt sich mit **Reopen Editor With … → Text Editor** auch als Text bearbeiten.

## Einstellung

`fyneform.path`: Pfad zu einem eigenen Programm `fyneform`. Leer lassen, um das mitgelieferte zu nehmen.
