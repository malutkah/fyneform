# Fyne Designer

A visual form designer for Go apps built with [Fyne](https://fyne.io), modelled on Windows Forms. Forms are `*.form.json` files in your project; saving one turns it into plain Go code.

**Requirements:** Go 1.24 or later and a C compiler, because Fyne needs one (macOS: Xcode Command Line Tools, Windows: MinGW-w64, Linux: gcc). The `fyneform` program comes with the extension.

The menus and the designer itself are in German.

## How to use it

1. Right-click a folder in the Explorer and choose **Neues Fyne-Formular …** (new Fyne form). Or use the Command Palette: **Fyne: Neues Fyne-Formular …**.
2. Drag controls from the toolbox onto the form, and set properties and events on the right.
3. Double-click a control to open its event handler in the code.
4. At the top right of the tab, ▷ saves and starts the app; the button next to it opens the code of the form.

Undo, save and auto save are those of VS Code. You can also edit a `*.form.json` as text with **Reopen Editor With… → Text Editor**.

## Setting

`fyneform.path`: path to a `fyneform` program of your own. Leave it empty to use the one that comes with the extension.
