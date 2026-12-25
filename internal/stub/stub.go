// Package stub finds and adds event handler methods in the user's own Go files.
// It appends; the only thing it removes is a method nothing refers to (Remove).
package stub

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Method is a handler found in the package.
type Method struct {
	Name      string `json:"name"`
	Signature string `json:"signature"` // "(s string)" or "() bool"
	File      string `json:"file"`
	Line      int    `json:"line"`
}

// Methods lists all methods on type recv in the package in dir, skipping generated and test files.
func Methods(dir, recv string) ([]Method, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, err
	}
	var out []Method
	fset := token.NewFileSet()
	for _, path := range files {
		if strings.HasSuffix(path, "_gen.go") || strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, fmt.Errorf("cannot read %s: %w", filepath.Base(path), err)
		}
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) != 1 || recvName(fn.Recv.List[0].Type) != recv {
				continue
			}
			out = append(out, Method{
				Name:      fn.Name.Name,
				Signature: signature(fset, fn.Type),
				File:      path,
				Line:      fset.Position(fn.Pos()).Line,
			})
		}
	}
	return out, nil
}

func recvName(e ast.Expr) string {
	if s, ok := e.(*ast.StarExpr); ok {
		e = s.X
	}
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// signature prints a func type without parameter names: "(string) bool".
func signature(fset *token.FileSet, t *ast.FuncType) string {
	types := func(fl *ast.FieldList) []string {
		if fl == nil {
			return nil
		}
		var out []string
		for _, f := range fl.List {
			var b bytes.Buffer
			printer.Fprint(&b, fset, f.Type)
			n := max(len(f.Names), 1)
			for range n {
				out = append(out, b.String())
			}
		}
		return out
	}
	s := "(" + strings.Join(types(t.Params), ", ") + ")"
	if r := types(t.Results); len(r) == 1 {
		s += " " + r[0]
	} else if len(r) > 1 {
		s += " (" + strings.Join(r, ", ") + ")"
	}
	return s
}

// TypesOnly reduces a declared signature "(s string) bool" to the comparable form "(string) bool".
func TypesOnly(sig string) string {
	src := "package p\nfunc f" + sig + " {}"
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, 0)
	if err != nil {
		return sig
	}
	return signature(fset, file.Decls[0].(*ast.FuncDecl).Type)
}

// Ensure makes sure recv has method name; if not, it appends a stub to userFile
// (creating the file with a package clause if needed). It returns where the method is.
func Ensure(userFile, pkg, recv, name, sig, body string) (m Method, created bool, err error) {
	dir := filepath.Dir(userFile)
	methods, err := Methods(dir, recv)
	if err != nil {
		return Method{}, false, err
	}
	for _, m := range methods {
		if m.Name == name {
			if m.Signature != TypesOnly(sig) {
				return m, false, fmt.Errorf("%s exists with signature %s, the event needs %s", name, m.Signature, TypesOnly(sig))
			}
			return m, false, nil
		}
	}

	src, err := os.ReadFile(userFile)
	if os.IsNotExist(err) {
		src = []byte("package " + pkg + "\n")
	} else if err != nil {
		return Method{}, false, err
	}
	src, err = addImports(src, Imports(sig+" "+body))
	if err != nil {
		return Method{}, false, fmt.Errorf("%s: %w", filepath.Base(userFile), err)
	}
	if len(src) > 0 && src[len(src)-1] != '\n' {
		src = append(src, '\n')
	}
	src = append(src, '\n')
	line := bytes.Count(src, []byte("\n")) + 1
	stub := fmt.Sprintf("func (f *%s) %s%s {\n", recv, name, sig)
	if body != "" {
		stub += "\t" + body + "\n"
	} else {
		stub += "\n" // empty line for the cursor
	}
	src = append(src, stub+"}\n"...)
	if err := os.WriteFile(userFile, src, 0o644); err != nil {
		return Method{}, false, err
	}
	return Method{Name: name, Signature: TypesOnly(sig), File: userFile, Line: line}, true, nil
}

var packages = map[string]string{
	"fyne":      "fyne.io/fyne/v2",
	"widget":    "fyne.io/fyne/v2/widget",
	"container": "fyne.io/fyne/v2/container",
	"canvas":    "fyne.io/fyne/v2/canvas",
	"layout":    "fyne.io/fyne/v2/layout",
	"theme":     "fyne.io/fyne/v2/theme",
	"dialog":    "fyne.io/fyne/v2/dialog",
	"storage":   "fyne.io/fyne/v2/storage",
	"desktop":   "fyne.io/fyne/v2/driver/desktop",
	"color":     "image/color",
}

// A package use is its name followed by an exported identifier, like widget.NewLabel.
// String literals match first and without a name, so "see widget.New" in a text is no use.
var pkgUse = regexp.MustCompile(`"(?:\\.|[^"\\\n])*"|\b(fyne|widget|container|canvas|layout|theme|dialog|storage|desktop|color)\.[A-Z]`)

// Imports lists the import paths Go code needs for the Fyne packages it uses, sorted.
func Imports(code string) []string {
	var out []string
	for _, m := range pkgUse.FindAllStringSubmatch(code, -1) {
		if p := packages[m[1]]; p != "" && !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// addImports inserts an import declaration after the package clause for every path src lacks.
func addImports(src []byte, paths []string) ([]byte, error) {
	if len(paths) == 0 {
		return src, nil
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ImportsOnly)
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, p := range paths {
		if !slices.ContainsFunc(file.Imports, func(i *ast.ImportSpec) bool { return i.Path.Value == strconv.Quote(p) }) {
			missing = append(missing, p)
		}
	}
	if len(missing) == 0 {
		return src, nil
	}
	at := fset.Position(file.Name.End()).Offset
	var decl strings.Builder
	decl.WriteString("\n\nimport (\n")
	for _, p := range missing {
		fmt.Fprintf(&decl, "\t%q\n", p)
	}
	decl.WriteString(")")
	return slices.Concat(src[:at], []byte(decl.String()), src[at:]), nil
}
