package main

import (
	"bytes"
	"cmp"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/fontscan"
)

// systemFont is one face installed on this computer.
type systemFont struct {
	ID     int    `json:"id"`
	Family string `json:"family"`
	Style  string `json:"style,omitempty"` // "Bold Italic"; empty for the regular face
	Weight int    `json:"weight"`
	Italic bool   `json:"italic,omitempty"`

	path  string
	index int // face in a collection (.ttc)
	many  bool
}

// systemFonts lists the installed fonts Fyne can draw. The folders are those of macOS, Windows and Linux.
var systemFonts = sync.OnceValue(func() []systemFont {
	dirs, err := fontscan.DefaultFontDirectories(log.New(os.Stderr, "", 0))
	if err != nil {
		log.Print(err)
	}
	out, seen := []systemFont{}, map[string]bool{}
	for _, dir := range dirs {
		filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() || !slices.Contains([]string{".ttf", ".otf", ".ttc", ".otc"}, strings.ToLower(filepath.Ext(p))) {
				return nil // an unreadable folder only hides its own fonts
			}
			f, err := os.Open(p)
			if err != nil {
				return nil
			}
			defer f.Close()
			lds, err := ot.NewLoaders(f)
			if err != nil {
				return nil
			}
			for i, ld := range lds {
				outlines := ld.HasTable(ot.MustNewTag("glyf")) || ld.HasTable(ot.MustNewTag("CFF ")) || ld.HasTable(ot.MustNewTag("CFF2"))
				d, _ := font.Describe(ld, nil)
				if !outlines || d.Family == "" || strings.HasPrefix(d.Family, ".") { // emoji pictures, system internals
					continue
				}
				sf := systemFont{Family: d.Family, Weight: int(d.Aspect.Weight), Italic: d.Aspect.Style == font.StyleItalic, path: p, index: i, many: len(lds) > 1}
				sf.Style = styleName(d.Aspect)
				if key := sf.Family + "|" + sf.Style; !seen[key] {
					seen[key] = true
					out = append(out, sf)
				}
			}
			return nil
		})
	}
	slices.SortStableFunc(out, func(a, b systemFont) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Family), strings.ToLower(b.Family)), cmp.Compare(len(a.Style), len(b.Style)), cmp.Compare(a.Style, b.Style))
	})
	for i := range out {
		out[i].ID = i
	}
	return out
})

func styleName(a font.Aspect) string {
	var parts []string
	switch s := a.Stretch; {
	case s > 0 && s < font.StretchSemiCondensed:
		parts = append(parts, "Condensed")
	case s > font.StretchSemiExpanded:
		parts = append(parts, "Expanded")
	}
	names := []string{"Thin", "ExtraLight", "Light", "", "Medium", "SemiBold", "Bold", "ExtraBold", "Black"}
	if i := int(a.Weight+50)/100 - 1; i >= 0 && i < len(names) && names[i] != "" {
		parts = append(parts, names[i])
	}
	if a.Style == font.StyleItalic {
		parts = append(parts, "Italic")
	}
	return strings.Join(parts, " ")
}

var notInFileNames = regexp.MustCompile(`[^A-Za-z0-9]+`)

// fontFile returns an installed font as a file of its own to embed into the app: Fyne reads
// single fonts only, so a face of a collection is taken out of it.
func fontFile(id int) (name string, data []byte, err error) {
	all := systemFonts()
	if id < 0 || id >= len(all) {
		return "", nil, fmt.Errorf("diese Schrift gibt es nicht")
	}
	sf := all[id]
	if data, err = os.ReadFile(sf.path); err != nil {
		return "", nil, err
	}
	ext := strings.ToLower(filepath.Ext(sf.path))
	if sf.many || ext == ".ttc" || ext == ".otc" {
		lds, err := ot.NewLoaders(bytes.NewReader(data))
		if err != nil || sf.index >= len(lds) {
			return "", nil, fmt.Errorf("%s ist nicht lesbar: %v", sf.path, err)
		}
		ld := lds[sf.index]
		tags := ld.Tables()
		slices.Sort(tags)
		var ts []ot.Table
		for _, t := range tags {
			b, err := ld.RawTable(t)
			if err != nil {
				return "", nil, err
			}
			ts = append(ts, ot.Table{Tag: t, Content: b})
		}
		data, ext = ot.WriteTTF(ts), ".ttf"
	}
	if _, err := font.ParseTTF(bytes.NewReader(data)); err != nil {
		return "", nil, fmt.Errorf("Fyne kann %s nicht lesen: %w", sf.Family, err)
	}
	base := strings.Trim(notInFileNames.ReplaceAllString(strings.TrimSpace(sf.Family+" "+sf.Style), "-"), "-")
	if base == "" {
		base = fmt.Sprintf("Schrift-%d", id)
	}
	return base + ext, data, nil
}
