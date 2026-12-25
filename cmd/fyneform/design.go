package main

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"fyneform/internal/form"
	"fyneform/internal/gen"
	"fyneform/internal/kinds"
)

//go:embed web
var webFS embed.FS

// designer serves the web UI for one form file. Every request is bound to that file,
// so the browser can never read or write anything else.
type designer struct {
	path  string
	token string
	mu    sync.Mutex // render uses one global test app and is not safe for concurrent use
	known []byte     // the form file as the page last loaded or saved it
	name  string     // the form's name in the Go code: the one it had when last loaded or generated
}

func cmdDesign(args []string) error {
	fl := flag.NewFlagSet("design", flag.ExitOnError)
	addr := fl.String("addr", "127.0.0.1:0", "listen address")
	open := fl.Bool("open", true, "open the designer in the default browser")
	fl.Parse(args)
	if fl.NArg() != 1 {
		return errors.New("usage: fyneform design [-addr 127.0.0.1:0] [-open=false] <file.form.json>")
	}
	path, err := filepath.Abs(fl.Arg(0))
	if err != nil {
		return err
	}
	if _, err := form.Load(path); err != nil {
		return err
	}
	tok := make([]byte, 16)
	rand.Read(tok)
	d := &designer{path: path, token: hex.EncodeToString(tok)}

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	static, _ := fs.Sub(webFS, "web")
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServerFS(static))
	mux.HandleFunc("/rpc", d.rpc)

	url := fmt.Sprintf("http://%s/#%s", ln.Addr(), d.token)
	fmt.Println(url)
	if *open {
		openBrowser(url)
	} else if runtime.GOOS == "windows" {
		go func() { // Windows keeps a dead parent's id, but closes the pipe to it
			io.Copy(io.Discard, os.Stdin)
			os.Exit(0)
		}()
	} else {
		go exitWithParent()
	}
	return http.Serve(ln, mux)
}

// exitWithParent ends the server when the IDE that started it is gone; the IDE does not always stop it.
func exitWithParent() {
	for parent := os.Getppid(); os.Getppid() == parent; {
		time.Sleep(2 * time.Second)
	}
	os.Exit(0)
}

// systemDark tells the preview how the app will look on this machine; nil means ask the browser.
// The IDE's built-in browser does not reliably know the system setting.
func systemDark() any {
	if runtime.GOOS != "darwin" {
		return nil
	}
	out, _ := exec.Command("defaults", "read", "-g", "AppleInterfaceStyle").Output() // fails when light
	return strings.TrimSpace(string(out)) == "Dark"
}

func openBrowser(url string) {
	switch runtime.GOOS {
	case "darwin":
		exec.Command("open", url).Start()
	case "windows":
		exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	default:
		exec.Command("xdg-open", url).Start()
	}
}

func (d *designer) rpc(w http.ResponseWriter, r *http.Request) {
	// A custom header forces a CORS preflight, which we never answer: other sites cannot call us.
	if r.Method != http.MethodPost || r.Header.Get("X-Fyneform") != d.token {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var req request
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<20)).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	res, err := func() (any, error) {
		if req.Method == "format" { // for every edit in VS Code: must not wait for a render
			return formatForm(req.Params)
		}
		d.mu.Lock()
		defer d.mu.Unlock() // a panic must not leave every later request waiting forever
		return d.dispatch(req)
	}()
	resp := response{ID: req.ID, Result: res}
	if err != nil {
		resp = response{ID: req.ID, Error: err.Error()}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

func (d *designer) dispatch(req request) (any, error) {
	switch req.Method {
	case "load":
		var p struct {
			Text *string `json:"text"` // the file as the IDE has it, maybe not saved yet
			Disk bool    `json:"disk"` // that text has just come from the disk: the code there has the form's name
		}
		if len(req.Params) > 0 {
			if err := json.Unmarshal(req.Params, &p); err != nil {
				return nil, err
			}
		}
		disk, err := os.ReadFile(d.path)
		if err != nil {
			return nil, err
		}
		src := disk
		if p.Text != nil {
			src = []byte(*p.Text)
		}
		f, err := form.Parse(src) // brings older files up to date
		if err != nil {
			return nil, err
		}
		b, err := f.Marshal()
		if err != nil {
			return nil, err
		}
		d.known = disk
		if p.Text == nil || p.Disk || d.name == "" {
			d.name = f.Name
			if old, err := form.Parse(disk); err == nil {
				d.name = old.Name
			}
		}
		left, err := leftovers(filepath.Dir(d.path), d.name)
		if err != nil {
			left = nil // code that does not parse must not keep the designer from opening
		}
		return map[string]any{"file": filepath.Base(d.path), "form": json.RawMessage(b), "unused": left}, nil

	case "outdated": // did someone else change the file, for example in the JSON tab of the IDE?
		b, err := os.ReadFile(d.path)
		return map[string]any{"changed": err != nil || !bytes.Equal(b, d.known), "dark": systemDark()}, nil

	case "save":
		var p struct {
			Form  json.RawMessage `json:"form"`
			Links [][2]string     `json:"links"` // handler names the designer changed with a control's name
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		f, err := form.Parse(p.Form)
		if err != nil {
			return nil, err
		}
		if err := kinds.Validate(f); err != nil {
			return nil, err
		}
		if old, err := form.Load(d.path); err == nil {
			d.name = old.Name
		}
		return d.update(f, p.Links, true)

	case "generate": // the IDE has saved the form file itself: bring the code up to date
		var p struct {
			Links [][2]string `json:"links"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		f, err := form.Load(d.path)
		if err != nil {
			return nil, err
		}
		if err := kinds.Validate(f); err != nil {
			return nil, err
		}
		return d.update(f, p.Links, false)

	case "removeHandler":
		var p struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		f, err := form.Load(d.path)
		if err != nil {
			return nil, err
		}
		return removeHandler(filepath.Dir(d.path), f.Name, p.Name)

	case "systemFonts":
		return systemFonts(), nil

	case "useFont":
		var p struct {
			ID int `json:"id"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		name, data, err := fontFile(p.ID)
		if err != nil {
			return nil, err
		}
		return d.addAsset(name, data)

	case "describe":
		return map[string]any{"kinds": kinds.All(), "form": kinds.FormKind, "menuItem": kinds.MenuItemKind, "icons": kinds.Icons(), "dark": systemDark()}, nil

	case "render":
		var p map[string]any
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		p["dir"] = filepath.Dir(d.path)
		req.Params, _ = json.Marshal(p)
		return dispatch(req)

	case "assets":
		dir := filepath.Dir(d.path)
		fonts, err := assetFiles(dir, ".ttf", ".otf")
		if err != nil {
			return nil, err
		}
		images, err := assetFiles(dir, ".png", ".jpg", ".jpeg", ".svg")
		return map[string]any{"fonts": fonts, "images": images}, err

	case "addAsset":
		// The picker sends a file's bytes; it goes to assets/ next to the form so go:embed can take it.
		var p struct {
			Name string `json:"name"`
			Data []byte `json:"data"` // base64 in JSON
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		name := filepath.Base(p.Name)
		switch strings.ToLower(filepath.Ext(name)) {
		case ".png", ".jpg", ".jpeg", ".svg", ".ttf", ".otf":
		default:
			return nil, fmt.Errorf("%s: nur Bilder (.png, .jpg, .svg) und Schriften (.ttf, .otf)", name)
		}
		if strings.HasPrefix(name, ".") || !fs.ValidPath(name) {
			return nil, fmt.Errorf("ungültiger Dateiname %q", p.Name)
		}
		return d.addAsset(name, p.Data)

	case "listHandlers":
		var p handlerParams
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		p.Dir = filepath.Dir(d.path)
		req.Params, _ = json.Marshal(p)
		return dispatch(req)
	}
	return nil, fmt.Errorf("unknown method %q", req.Method)
}

// update brings the Go code in line with f, and writes the form file if the IDE has not done so.
func (d *designer) update(f *form.Form, links [][2]string, write bool) (any, error) {
	dir := filepath.Dir(d.path)
	if d.name != "" && d.name != f.Name {
		if err := renameForm(dir, d.name, f.Name); err != nil {
			return nil, err
		}
	}
	d.name = f.Name
	if err := moveHandlers(dir, f, links); err != nil {
		return nil, err
	}
	if write {
		if err := f.Save(d.path); err != nil {
			return nil, err
		}
	}
	d.known, _ = os.ReadFile(d.path)
	res, err := gen.Generate(d.path)
	if err != nil {
		return nil, err
	}
	removed, left, err := removeEmpty(dir, f.Name)
	if err != nil {
		log.Print(err) // the form is saved; the list of leftovers can wait
	}
	return map[string]any{"written": res.Written, "handlers": res.Handlers, "removed": removed, "unused": left}, nil
}

// formatForm returns a form as the text of its file.
func formatForm(params json.RawMessage) (any, error) {
	var p struct {
		Form json.RawMessage `json:"form"`
	}
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, err
	}
	f, err := form.Parse(p.Form)
	if err != nil {
		return nil, err
	}
	b, err := f.Marshal()
	return string(b), err
}

// addAsset writes a file to assets/ next to the form, where go:embed can take it.
func (d *designer) addAsset(name string, data []byte) (any, error) {
	dir := filepath.Join(filepath.Dir(d.path), "assets")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	target := filepath.Join(dir, name)
	if old, err := os.ReadFile(target); err == nil && !bytes.Equal(old, data) {
		return nil, fmt.Errorf("assets/%s gibt es schon mit anderem Inhalt. Benenne die Datei um", name)
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return nil, err
	}
	return "assets/" + name, nil
}

// assetFiles lists files with one of exts below dir as slash paths, for the font and image pickers.
func assetFiles(dir string, exts ...string) ([]string, error) {
	out := []string{}
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() && p != dir && (strings.HasPrefix(e.Name(), ".") || e.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if !e.IsDir() && slices.Contains(exts, strings.ToLower(filepath.Ext(p))) {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, filepath.ToSlash(rel))
		}
		if len(out) >= 200 {
			return filepath.SkipAll
		}
		return nil
	})
	return out, err
}
