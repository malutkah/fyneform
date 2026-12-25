package stub

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Unused lists the methods on recv that nothing in the package refers to, with their bodies as written.
// The generated files count as references, so they must be up to date.
func Unused(dir, recv string) (ms []Method, bodies []string, err error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return nil, nil, err
	}
	used := map[string]bool{}
	for _, p := range files {
		src, err := os.ReadFile(p)
		if err != nil {
			return nil, nil, err
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, p, src, parser.SkipObjectResolution|parser.ParseComments)
		if err != nil {
			return nil, nil, fmt.Errorf("cannot read %s: %w", filepath.Base(p), err)
		}
		for _, d := range file.Decls {
			own := ""
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Recv != nil && len(fn.Recv.List) == 1 && recvName(fn.Recv.List[0].Type) == recv && fn.Body != nil {
				own = fn.Name.Name
				if !strings.HasSuffix(p, "_gen.go") && !strings.HasSuffix(p, "_test.go") {
					at := func(pos token.Pos) int { return fset.Position(pos).Offset }
					body := string(src[at(fn.Body.Lbrace)+1 : at(fn.Body.Rbrace)])
					if fn.Doc != nil {
						body = fn.Doc.Text() + body // a comment is work of the user, too
					}
					ms = append(ms, Method{Name: own, Signature: signature(fset, fn.Type), File: p, Line: fset.Position(fn.Pos()).Line})
					bodies = append(bodies, strings.TrimSpace(body))
				}
			}
			ast.Inspect(d, func(n ast.Node) bool {
				if s, ok := n.(*ast.SelectorExpr); ok && s.Sel.Name != own {
					used[s.Sel.Name] = true
				}
				return true
			})
		}
	}
	n := 0
	for i, m := range ms {
		if !used[m.Name] {
			ms[n], bodies[n] = m, bodies[i]
			n++
		}
	}
	return ms[:n], bodies[:n], nil
}

var versionDir = regexp.MustCompile(`^v\d+$`)

// Remove deletes method name of recv from file, and the imports only this method needed.
func Remove(file, recv, name string) error {
	src, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, parser.SkipObjectResolution|parser.ParseComments)
	if err != nil {
		return err
	}
	at := func(p token.Pos) int { return fset.Position(p).Offset }
	var method *ast.FuncDecl
	before, after := map[string]bool{}, map[string]bool{} // package names used in the file, and without the method
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		mine := ok && fn.Recv != nil && len(fn.Recv.List) == 1 && fn.Name.Name == name && recvName(fn.Recv.List[0].Type) == recv
		if mine {
			method = fn
		}
		ast.Inspect(d, func(n ast.Node) bool {
			if s, ok := n.(*ast.SelectorExpr); ok {
				if id, ok := s.X.(*ast.Ident); ok {
					before[id.Name] = true
					after[id.Name] = after[id.Name] || !mine
				}
			}
			return true
		})
	}
	if method == nil {
		return fmt.Errorf("%s: no method %s", filepath.Base(file), name)
	}

	type span struct{ from, to int }
	var cuts []span // in file order: imports come first
	// lines widens a node to whole lines, so no empty line stays behind.
	lines := func(from, to token.Pos) span {
		s := span{at(from), at(to)}
		if i := bytes.LastIndexByte(src[:s.from], '\n') + 1; len(bytes.TrimSpace(src[i:s.from])) == 0 {
			s.from = i
		}
		if i := bytes.IndexByte(src[s.to:], '\n'); i >= 0 && len(bytes.TrimSpace(src[s.to:s.to+i])) == 0 {
			s.to += i + 1
		}
		return s
	}
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.IMPORT {
			continue
		}
		var gone []span
		for _, s := range g.Specs {
			im := s.(*ast.ImportSpec)
			p := path.Clean(strings.Trim(im.Path.Value, "\"`"))
			pkg := path.Base(p)
			if versionDir.MatchString(pkg) {
				pkg = path.Base(path.Dir(p))
			}
			if im.Name != nil {
				pkg = im.Name.Name
			}
			if before[pkg] && !after[pkg] {
				c := lines(im.Pos(), im.End())
				if bytes.HasPrefix(bytes.TrimSpace(src[c.to:]), []byte(")")) {
					c.from = dropBlank(src, c.from)
				}
				gone = append(gone, c)
			}
		}
		if len(gone) > 0 && len(gone) == len(g.Specs) {
			gone = []span{lines(g.Pos(), g.End())}
			gone[0].from = dropBlank(src, gone[0].from)
		}
		cuts = append(cuts, gone...)
	}
	from := method.Pos()
	if method.Doc != nil {
		from = method.Doc.Pos()
	}
	m := lines(from, method.End())
	m.from = dropBlank(src, m.from)
	cuts = append(cuts, m)

	var out []byte
	last := 0
	for _, c := range cuts {
		out = append(out, src[last:c.from]...)
		last = c.to
	}
	return os.WriteFile(file, append(out, src[last:]...), 0o644)
}

// dropBlank moves a line start before an empty line above it.
func dropBlank(src []byte, at int) int {
	if at < 2 || src[at-1] != '\n' {
		return at
	}
	if i := bytes.LastIndexByte(src[:at-1], '\n') + 1; len(bytes.TrimSpace(src[i:at-1])) == 0 {
		return i
	}
	return at
}
