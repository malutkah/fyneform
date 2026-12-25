package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyneform/internal/form"
)

func TestDesignRPCNeedsTokenAndSavesBoundFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "testform.form.json")
	if err := form.New("TestForm", "main").Save(path); err != nil {
		t.Fatal(err)
	}
	d := &designer{path: path, token: "secret"}
	call := func(token, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/rpc", strings.NewReader(body))
		if token != "" {
			r.Header.Set("X-Fyneform", token)
		}
		w := httptest.NewRecorder()
		d.rpc(w, r)
		return w
	}

	if w := call("", `{"method":"load"}`); w.Code != http.StatusForbidden {
		t.Fatalf("no token: got %d, want 403", w.Code)
	}
	if w := call("wrong", `{"method":"load"}`); w.Code != http.StatusForbidden {
		t.Fatalf("wrong token: got %d, want 403", w.Code)
	}

	f := form.New("TestForm", "main")
	f.Title = "Saved"
	b, _ := f.Marshal()
	w := call("secret", `{"method":"save","params":{"form":`+string(b)+`}}`)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), `"error"`) {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	got, err := form.Load(path)
	if err != nil || got.Title != "Saved" {
		t.Fatalf("form not saved: %v %+v", err, got)
	}
	if _, err := os.Stat(filepath.Join(dir, "testform_gen.go")); err != nil {
		t.Fatalf("code not generated: %v", err)
	}

	// The IDE reloads the page only if someone else changed the file.
	if w := call("secret", `{"method":"outdated"}`); !strings.Contains(w.Body.String(), `"changed":false`) {
		t.Errorf("own save counts as a foreign change: %s", w.Body)
	}
	f.Title = "Edited in the JSON tab"
	if err := f.Save(path); err != nil {
		t.Fatal(err)
	}
	if w := call("secret", `{"method":"outdated"}`); !strings.Contains(w.Body.String(), `"changed":true`) {
		t.Errorf("foreign change not noticed: %s", w.Body)
	}
}

// VS Code saves the form file itself: the server formats the text, reads unsaved text and then writes only code.
func TestDesignForAnIDEThatOwnsTheFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "testform.form.json")
	if err := form.New("TestForm", "main").Save(path); err != nil {
		t.Fatal(err)
	}
	disk, _ := os.ReadFile(path)
	d := &designer{path: path, token: "x"}
	call := func(method string, params map[string]any) (map[string]any, string) {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"method": method, "params": params})
		r := httptest.NewRequest(http.MethodPost, "/rpc", bytes.NewReader(b))
		r.Header.Set("X-Fyneform", "x")
		w := httptest.NewRecorder()
		d.rpc(w, r)
		var res struct {
			Result any    `json:"result"`
			Error  string `json:"error"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
			t.Fatalf("%s: %s", method, w.Body)
		}
		if text, ok := res.Result.(string); ok {
			return map[string]any{"text": text}, res.Error
		}
		m, _ := res.Result.(map[string]any)
		return m, res.Error
	}

	f := form.New("TestForm", "main")
	f.Title = "Not saved yet"
	res, msg := call("format", map[string]any{"form": f})
	text, _ := res["text"].(string)
	if want, _ := f.Marshal(); msg != "" || text != string(want) {
		t.Fatalf("format: %q %s", text, msg)
	}
	if res, msg = call("load", map[string]any{"text": text}); msg != "" || res["form"].(map[string]any)["title"] != "Not saved yet" {
		t.Fatalf("load of unsaved text: %v %s", res, msg)
	}
	if _, msg = call("load", map[string]any{"text": "{"}); msg == "" {
		t.Error("broken text loads")
	}
	if now, _ := os.ReadFile(path); string(now) != string(disk) {
		t.Fatal("the form file was written")
	}

	// A form renamed in the IDE is renamed in the code when the file has been saved.
	if _, msg = call("generate", nil); msg != "" {
		t.Fatal(msg)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nvar _ = NewTestForm\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.Name = "OtherForm"
	b, _ := f.Marshal()
	call("load", map[string]any{"text": string(b)})
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, msg = call("generate", nil); msg != "" {
		t.Fatal(msg)
	}
	main, _ := os.ReadFile(filepath.Join(dir, "main.go"))
	if !strings.Contains(string(main), "NewOtherForm") {
		t.Errorf("not renamed in the code: %s", main)
	}
	if _, err := os.Stat(filepath.Join(dir, "testform_gen.go")); err == nil {
		t.Error("the old generated file is still there")
	}

	// git brings back the older form and its code: the name is not a rename then.
	if err := os.WriteFile(path, disk, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"testform.go", "testform_gen.go"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("package main\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	call("load", map[string]any{"text": string(disk), "disk": true})
	if _, msg = call("generate", nil); msg != "" {
		t.Error("after a checkout: " + msg)
	}
}
