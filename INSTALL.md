# Fyne Designer

A visual form designer for Go apps built with [Fyne](https://fyne.io), as a plugin for GoLand and VS Code.

## What the computer needs

- Go 1.24 or later
- a C compiler, because Fyne needs one
  - macOS: `xcode-select --install`
  - Windows: [MSYS2](https://www.msys2.org) with `mingw-w64-ucrt-x86_64-gcc`; its `bin` folder must be in the `PATH`
  - Linux: `gcc` and the [packages Fyne lists](https://docs.fyne.io/started/)

## GoLand (2026.2 or later)

1. Open **Settings → Plugins → gear icon → Manage Plugin Repositories…** and add this address:

   ```
   {url}/latest/download/updatePlugins.xml
   ```

2. Search for "Fyne Designer" under **Marketplace** and click **Install**.

From then on, GoLand offers new versions by itself.

## VS Code

macOS and Linux, in the terminal:

```bash
curl -fL -o /tmp/fyneform.vsix {url}/latest/download/fyneform.vsix && code --install-extension /tmp/fyneform.vsix --force
```

Windows, in PowerShell:

```powershell
curl.exe -fL -o "$env:TEMP\fyneform.vsix" {url}/latest/download/fyneform.vsix; code --install-extension "$env:TEMP\fyneform.vsix" --force
```

Then reload VS Code. To get a new version, run the same command again.

If the terminal on a Mac does not know the `code` command: press ⇧⌘P in VS Code and choose **Shell Command: Install 'code' command in PATH**.
