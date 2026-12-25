// Command fyneform is the designer core: code generation, rendering and handler stubs,
// as a CLI and as a JSON-lines server (serve) for the IDE plugins.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"fyneform/internal/form"
	"fyneform/internal/gen"
	"fyneform/internal/kinds"
	"fyneform/internal/render"
)

const usage = `fyneform – Fyne form designer core

  fyneform new [-package main] <Name> [dir]   create <name>.form.json, generated code and main.go
  fyneform generate <file.form.json | dir>    write <name>_gen.go and add missing handlers;
                                              for a dir, do it for every form below it
  fyneform render [-dark] [-scale 2] <file.form.json> <out.png>
  fyneform describe                           print the toolbox as JSON
  fyneform serve                              JSON lines on stdin/stdout for IDE plugins
  fyneform design [-open=false] <file.form.json>   open the visual designer in the browser
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch cmd, args := os.Args[1], os.Args[2:]; cmd {
	case "new":
		err = cmdNew(args)
	case "generate":
		err = cmdGenerate(args)
	case "render":
		err = cmdRender(args)
	case "describe":
		err = json.NewEncoder(os.Stdout).Encode(kinds.All())
	case "serve":
		err = serve(os.Stdin, os.Stdout)
	case "design":
		err = cmdDesign(args)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "fyneform:", err)
		os.Exit(1)
	}
}

func cmdNew(args []string) error {
	fs := flag.NewFlagSet("new", flag.ExitOnError)
	pkg := fs.String("package", "main", "Go package name")
	fs.Parse(args)
	if fs.NArg() < 1 {
		return errors.New("usage: fyneform new <Name> [dir]")
	}
	dir := "."
	if fs.NArg() > 1 {
		dir = fs.Arg(1)
	}
	f := form.New(fs.Arg(0), *pkg)
	if err := kinds.Validate(f); err != nil {
		return err
	}
	path := filepath.Join(dir, f.BaseName()+".form.json")
	if _, err := os.Stat(path); err == nil {
		return fmt.Errorf("%s already exists", path)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := f.Save(path); err != nil {
		return err
	}
	mainGo := filepath.Join(dir, "main.go")
	if _, err := os.Stat(mainGo); os.IsNotExist(err) && *pkg == "main" {
		src := fmt.Sprintf("package main\n\nimport \"fyne.io/fyne/v2/app\"\n\nfunc main() {\n\ta := app.New()\n\tNew%s(a).Window.ShowAndRun()\n}\n", f.Name)
		if err := os.WriteFile(mainGo, []byte(src), 0o644); err != nil {
			return err
		}
	}
	// After main.go: the handler file of a form called Main is the same file.
	if _, err := gen.Generate(path); err != nil {
		return err
	}
	fmt.Println(path)
	return nil
}

func cmdGenerate(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: fyneform generate <file.form.json | dir>")
	}
	paths, err := formFiles(args[0])
	if err != nil {
		return err
	}
	// One broken form must not keep the others from being generated.
	var errs []error
	for _, path := range paths {
		res, err := gen.Generate(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		for _, p := range res.Written {
			fmt.Printf("updated %s\n", filepath.Base(p))
		}
		for _, h := range res.Handlers {
			fmt.Printf("added %s to %s:%d\n", h.Name, filepath.Base(h.File), h.Line)
		}
	}
	return errors.Join(errs...)
}

// formFiles returns path itself, or every form below it if it is a directory.
func formFiles(path string) ([]string, error) {
	if st, err := os.Stat(path); err != nil || !st.IsDir() {
		return []string{path}, err
	}
	var out []string
	err := filepath.WalkDir(path, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			if e != nil && e.IsDir() && p != path {
				return filepath.SkipDir // an unreadable folder is not ours to generate in
			}
			return err
		}
		if n := e.Name(); e.IsDir() && p != path &&
			(strings.HasPrefix(n, ".") || n == "vendor" || n == "node_modules" || n == "testdata") {
			return filepath.SkipDir
		}
		if !e.IsDir() && strings.HasSuffix(p, ".form.json") {
			out = append(out, p)
		}
		return nil
	})
	return out, err
}

func cmdRender(args []string) error {
	fs := flag.NewFlagSet("render", flag.ExitOnError)
	dark := fs.Bool("dark", false, "draw as on a dark system")
	scale := fs.Float64("scale", 1, "pixel scale")
	fs.Parse(args)
	if fs.NArg() != 2 {
		return errors.New("usage: fyneform render [-dark] [-scale 2] <file.form.json> <out.png>")
	}
	f, err := form.Load(fs.Arg(0))
	if err != nil {
		return err
	}
	res, err := render.Render(f, render.Options{Dark: *dark, Scale: float32(*scale)})
	if err != nil {
		return err
	}
	return os.WriteFile(fs.Arg(1), res.PNG, 0o644)
}
