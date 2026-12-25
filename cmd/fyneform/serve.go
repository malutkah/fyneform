package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"

	"fyneform/internal/form"
	"fyneform/internal/gen"
	"fyneform/internal/kinds"
	"fyneform/internal/render"
	"fyneform/internal/stub"
)

// Protocol: one JSON object per line.
//   request  {"id": 1, "method": "render", "params": {...}}
//   response {"id": 1, "result": {...}} or {"id": 1, "error": "message"}

type request struct {
	ID     int             `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type response struct {
	ID     int    `json:"id"`
	Result any    `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

// handlerParams identify an event handler without needing the form file saved.
type handlerParams struct {
	Dir     string `json:"dir"`
	Package string `json:"package"`
	Form    string `json:"form"`   // form type name, e.g. MainForm
	Type    string `json:"type"`   // control kind, or "Form" for window events
	Event   string `json:"event"`  // e.g. Clicked
	Method  string `json:"method"` // ensureHandler only
}

func (p handlerParams) event() (*kinds.Event, error) {
	k := kinds.Get(p.Type)
	if k == nil {
		return nil, fmt.Errorf("unknown type %q", p.Type)
	}
	e := k.Event(p.Event)
	if e == nil {
		return nil, fmt.Errorf("%s has no event %q", p.Type, p.Event)
	}
	return e, nil
}

func serve(in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 1<<20), 64<<20) // forms with many controls make long lines
	enc := json.NewEncoder(out)
	for sc.Scan() {
		var req request
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			enc.Encode(response{Error: "bad request: " + err.Error()})
			continue
		}
		res, err := dispatch(req)
		resp := response{ID: req.ID, Result: res}
		if err != nil {
			resp = response{ID: req.ID, Error: err.Error()}
		}
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return sc.Err()
}

func dispatch(req request) (any, error) {
	switch req.Method {
	case "describe":
		return kinds.All(), nil

	case "render":
		var p struct {
			Form  json.RawMessage `json:"form"`
			Dark  bool            `json:"dark"`
			Scale float32         `json:"scale"`
			Pages []string        `json:"pages"` // tab pages to show
			Dir   string          `json:"dir"`   // folder of the form file, for fonts and images
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		f, err := form.Parse(p.Form)
		if err != nil {
			return nil, err
		}
		f.Dir = p.Dir
		return render.Render(f, render.Options{Dark: p.Dark, Scale: p.Scale, Pages: p.Pages})

	case "generate":
		var p struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		return gen.Generate(p.Path)

	case "ensureHandler":
		var p handlerParams
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		e, err := p.event()
		if err != nil {
			return nil, err
		}
		if !form.IsIdent(p.Method) || !form.IsIdent(p.Form) || !form.IsIdent(p.Package) {
			return nil, fmt.Errorf("method, form and package must be Go identifiers")
		}
		f := &form.Form{Name: p.Form}
		m, created, err := stub.Ensure(f.UserFile(p.Dir), p.Package, p.Form, p.Method, e.Signature(), e.Body)
		if err != nil {
			return nil, err
		}
		return map[string]any{"method": m, "created": created}, nil

	case "listHandlers":
		var p handlerParams
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		e, err := p.event()
		if err != nil {
			return nil, err
		}
		all, err := stub.Methods(p.Dir, p.Form)
		if err != nil {
			return nil, err
		}
		want := stub.TypesOnly(e.Signature())
		matching := []stub.Method{}
		for _, m := range all {
			if m.Signature == want {
				matching = append(matching, m)
			}
		}
		return matching, nil
	}
	return nil, fmt.Errorf("unknown method %q", req.Method)
}
