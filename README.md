# FyneForm

A visual form designer for Go apps built with [Fyne](https://fyne.io), modelled on Windows Forms. It runs as a plugin in **GoLand** and **VS Code**, and in the browser without a plugin.

Drag controls onto the form, set properties and events, save: the result is plain Go code. The preview is drawn by Fyne itself, so it looks like the finished app.

![The designer in VS Code: toolbox on the left, the form in the middle, the properties of the selected button on the right](docs/designer.png)

The same form as a running app (`examples/showcase`):

<img src="docs/app.png" width="600" alt="The running sample app with tabs, a customer list, input fields and buttons">

The designer's own menus and labels are in German.

## Install

Ready-made packages are under [Releases](../../releases/latest), together with the instructions. To build the apps, the computer needs Go and a C compiler, as for every Fyne app.

**GoLand closes when you resize its window (Linux, Wayland):** this is a [known bug in GoLand's Java runtime](https://youtrack.jetbrains.com/issue/JBR-10755), seen with GoLand 2026.3.2, not in the plugin. Until an update fixes it, open **Help → Edit Custom VM Options…**, add the line `-Dsun.java2d.vulkan=false` and restart GoLand.

## How it works

These files belong to a form `MainForm`:

| File | Content |
|---|---|
| `mainform.form.json` | the form, as the designer saves it |
| `mainform_gen.go` | generated code, rewritten on every save |
| `mainform.go` | your event handlers; the designer only adds missing ones |
| `fyneform_gen.go` | shared helper code, generated |

This starts the app:

```go
func main() {
	a := app.New()
	NewMainForm(a).Window.ShowAndRun()
}
```

Controls are fields of the form, for example `f.nameEntry.SetText("Anna")`.

Colours can change while the app runs, on every control except separators:

```go
f.SetColor(f.nameLabel, "#1E88E5")       // text, #rrggbb
f.SetBgColor(f.nameEntry, "#FFE0E080")   // background, #rrggbbaa for a see-through one
f.SetColor(f.nameLabel, "")              // back to the colour from the designer
```

From a goroutine, wrap the calls in `fyne.Do`, as with everything in Fyne.

A control with a colour of its own, from the designer or from the code, stands in a frame:

- Hide it with `Hide()`. `Remove` of its container no longer finds it, and `Move` puts it in the wrong place.
- Controls added later to a coloured container follow after the next `SetColor` or `SetBgColor` on that container.
- Screen readers do not find it, nor anything in it. That is a limit of Fyne's theme overrides.

## Without a plugin

```bash
go install ./cmd/fyneform
fyneform new MainForm myproject                        # create the form, its code and main.go
(cd myproject && go mod init myproject && go mod tidy)  # only for a new project
fyneform design myproject/mainform.form.json           # open the designer in the browser
fyneform generate myproject                            # regenerate the code of all forms
fyneform render myproject/mainform.form.json form.png  # draw the form as an image
```

## Development

| Folder | Content |
|---|---|
| `cmd/fyneform` | the program and the designer page (`web/`) |
| `internal` | form model, controls, code generation, preview, helper code for the apps |
| `goland` | plugin for GoLand (Kotlin) |
| `vscode` | extension for VS Code |
| `examples` | two sample apps |

[SPECIFICATION.md](SPECIFICATION.md) describes what the designer should do and why it is built this way.

```bash
go test ./...                                                 # tests
go run ./examples/showcase                                    # run a sample app
go run ./cmd/fyneform design examples/showcase/showform.form.json
sh vscode/build.sh                                            # vscode/dist/fyneform-<version>.vsix
```

Gradle builds the GoLand plugin with the Java that comes with GoLand:

```bash
cd goland
export JAVA_HOME=/Applications/GoLand.app/Contents/jbr/Contents/Home
gradle buildPlugin -Porg.gradle.java.installations.paths=$JAVA_HOME   # build/distributions/*.zip
gradle publishLocal -Porg.gradle.java.installations.paths=$JAVA_HOME  # offer it to your own GoLand as an update
```

Both packages contain the program for macOS, Windows and Linux. They are built on a Mac, because the macOS program needs cgo.

**New version:** raise the number in `vscode/package.json` and `goland/build.gradle.kts`, then run `./release.sh OWNER/REPO push`. Without `push`, the script only builds into `release/`. `INSTALL.md` is the template for the instructions on the release page.
