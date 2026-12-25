package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"fyneform/internal/form"
	"fyneform/internal/gen"
	"fyneform/internal/kinds"
	"fyneform/internal/stub"
)

// leftover is a handler whose control is gone or no longer uses it.
type leftover struct {
	stub.Method
	Empty bool `json:"empty"` // still the stub fyneform wrote: nothing is lost with it
}

// leftovers finds the methods named and typed like an event handler that nothing refers to.
func leftovers(dir, formName string) ([]leftover, error) {
	ms, bodies, err := stub.Unused(dir, formName)
	if err != nil {
		return nil, err
	}
	out := []leftover{}
	for i, m := range ms {
		if e := handlerEvent(m); e != nil {
			out = append(out, leftover{m, bodies[i] == "" || bodies[i] == strings.TrimSpace(e.Body)})
		}
	}
	return out, nil
}

// handlerEvent is the event m looks made for: onButton1Clicked with the parameters of Clicked.
func handlerEvent(m stub.Method) *kinds.Event {
	rest, ok := strings.CutPrefix(m.Name, "on")
	if !ok {
		return nil
	}
	ks := append([]kinds.Kind{kinds.FormKind, kinds.MenuItemKind}, kinds.All()...)
	for _, k := range ks {
		for _, e := range k.Events {
			name := strings.ToUpper(e.Name[:1]) + e.Name[1:]
			own := rest == name
			if k.Name != kinds.FormKind.Name {
				own = strings.HasSuffix(rest, name) && rest != name
			}
			if own && m.Signature == stub.TypesOnly(e.Signature()) {
				return &e
			}
		}
	}
	return nil
}

// removeEmpty deletes the leftovers without code of their own and returns the names of those and the rest.
func removeEmpty(dir, formName string) (removed []string, rest []leftover, err error) {
	all, err := leftovers(dir, formName)
	if err != nil {
		return nil, nil, err
	}
	rest = []leftover{}
	for _, l := range all {
		if !l.Empty {
			continue
		}
		if err := stub.Remove(l.File, formName, l.Name); err != nil {
			return removed, nil, err
		}
		removed = append(removed, l.Name)
	}
	if removed != nil { // the lines moved
		if all, err = leftovers(dir, formName); err != nil {
			return removed, nil, err
		}
	}
	for _, l := range all {
		if !slices.Contains(removed, l.Name) {
			rest = append(rest, l)
		}
	}
	return removed, rest, nil
}

// moveHandlers renames handler methods in the code after their control was renamed in the designer.
// links are the pairs of names the designer changed since it was opened; undo makes them go either way.
func moveHandlers(dir string, f *form.Form, links [][2]string) error {
	if len(links) == 0 {
		return nil
	}
	ms, err := stub.Methods(dir, f.Name)
	if err != nil {
		return err
	}
	exists, wired := map[string]bool{}, map[string]bool{}
	for _, m := range ms {
		exists[m.Name] = true
	}
	for _, h := range gen.Handlers(f) {
		wired[h.Method] = true
	}
	names := map[string]string{}
	for want := range wired {
		if exists[want] {
			continue
		}
		seen, queue := map[string]bool{want: true}, []string{want}
		for len(queue) > 0 {
			n := queue[0]
			queue = queue[1:]
			if exists[n] && !wired[n] {
				names[n] = want
				break
			}
			for _, l := range links {
				for i, a := range l {
					if b := l[1-i]; a == n && !seen[b] {
						seen[b] = true
						queue = append(queue, b)
					}
				}
			}
		}
	}
	if len(names) == 0 {
		return nil
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		return err
	}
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
	return nil
}

// removeHandler deletes a leftover the user confirmed.
func removeHandler(dir, formName, name string) ([]leftover, error) {
	all, err := leftovers(dir, formName)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(all, func(l leftover) bool { return l.Name == name })
	if i < 0 {
		return nil, fmt.Errorf("%s wird noch benutzt oder ist schon weg", name)
	}
	if err := stub.Remove(all[i].File, formName, name); err != nil {
		return nil, err
	}
	return leftovers(dir, formName)
}
