package main

import (
	"bytes"
	"fmt"
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

// renameForm renames a form's Go type in its package: the identifiers Old and NewOld in every
// hand-written file, and the handler file old.go. The generated file goes; saving writes it anew.
func renameForm(dir, from, to string) error {
	lf, lt := strings.ToLower(from), strings.ToLower(to)
	if lf != lt {
		for _, n := range []string{lt + ".go", lt + "_gen.go"} {
			if _, err := os.Stat(filepath.Join(dir, n)); err == nil {
				return fmt.Errorf("%s gibt es schon: wähle einen anderen Namen", n)
			}
		}
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return err
	}
	names := map[string]string{from: to, "New" + from: "New" + to}
	for _, p := range files {
		if strings.HasSuffix(p, "_gen.go") {
			continue
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if out, n := renameIdents(src, names); n > 0 {
			if err := os.WriteFile(p, out, 0o644); err != nil {
				return err
			}
		}
	}
	if err := os.Remove(filepath.Join(dir, lf+"_gen.go")); err != nil && !os.IsNotExist(err) {
		return err
	}
	if lf == lt {
		return nil
	}
	if err := os.Rename(filepath.Join(dir, lf+".go"), filepath.Join(dir, lt+".go")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// renameIdents replaces whole identifiers, never text inside strings or comments.
func renameIdents(src []byte, names map[string]string) ([]byte, int) {
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(src))
	var s scanner.Scanner
	s.Init(file, src, nil, 0)
	var out bytes.Buffer
	last, n := 0, 0
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if to, ok := names[lit]; ok && tok == token.IDENT {
			off := file.Offset(pos)
			out.Write(src[last:off])
			out.WriteString(to)
			last, n = off+len(lit), n+1
		}
	}
	out.Write(src[last:])
	return out.Bytes(), n
}
