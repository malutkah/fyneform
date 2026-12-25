# Fyne Designer

Grafischer Formular-Designer für Go-Apps mit [Fyne](https://fyne.io), als Plugin für GoLand und VS Code.

## Das braucht der Rechner

- Go ab 1.24
- einen C-Compiler, weil Fyne einen braucht
  - macOS: `xcode-select --install`
  - Windows: [MSYS2](https://www.msys2.org) mit `mingw-w64-ucrt-x86_64-gcc`, dessen Ordner `bin` im `PATH` stehen muss
  - Linux: `gcc` und die [Pakete, die Fyne nennt](https://docs.fyne.io/started/)

## GoLand (ab 2026.2)

1. **Settings → Plugins → Zahnrad → Manage Plugin Repositories …** öffnen und diese Adresse eintragen:

   ```
   {url}/latest/download/updatePlugins.xml
   ```

2. Unter **Marketplace** nach „Fyne Designer“ suchen und **Install** klicken.

Neue Versionen bietet GoLand danach von selbst an.

## VS Code

macOS und Linux, im Terminal:

```bash
curl -fL -o /tmp/fyneform.vsix {url}/latest/download/fyneform.vsix && code --install-extension /tmp/fyneform.vsix --force
```

Windows, in der PowerShell:

```powershell
curl.exe -fL -o "$env:TEMP\fyneform.vsix" {url}/latest/download/fyneform.vsix; code --install-extension "$env:TEMP\fyneform.vsix" --force
```

Danach VS Code neu laden. Für eine neue Version denselben Befehl noch einmal ausführen.

Kennt das Terminal auf dem Mac den Befehl `code` nicht: in VS Code ⇧⌘P drücken und **Shell Command: Install 'code' command in PATH** wählen.
