package main

import "testing"

// Every installed font offered in the designer can be taken over, also out of a collection.
func TestSystemFonts(t *testing.T) {
	all := systemFonts()
	if len(all) == 0 {
		t.Skip("no fonts installed")
	}
	single, collection := false, false
	for _, f := range all {
		if f.many && collection || !f.many && single {
			continue
		}
		if name, data, err := fontFile(f.ID); err != nil || name == "" || len(data) == 0 {
			t.Errorf("%s %s: %v", f.Family, f.Style, err)
		}
		collection, single = collection || f.many, single || !f.many
	}
}
