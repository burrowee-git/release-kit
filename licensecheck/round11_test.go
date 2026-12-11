package licensecheck

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func realText(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "modules", file))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAFilesLineThatIsNotAPathListStaysInItsSection(t *testing.T) {
	mit := readFixture(t, "MIT")
	for _, text := range []string{
		"Files: a/*\n\n" + mit + "\n------------------\n\nFiles: b/* not for commercial use, may not be resold\n\n" + mit,
		mit + "\n------------------\n\nFiles: b/* licensed under the GPLv3\n\n" + mit,
		mit + "\n------------------\n\nFiles: b/* evaluation only\n",
	} {
		m := licensedModule(t, "example.com/files", "v1.0.0", map[string]string{"LICENSE": text})
		if _, ok := findingFor(Scan([]Module{m}, Policy{}), "example.com/files"); !ok {
			t.Errorf("no finding for a Files: line holding terms:\n%.200s…", text[len(text)-160:])
		}
	}
	m := licensedModule(t, "example.com/paths", "v1.0.0", map[string]string{
		"LICENSE": "Files: a/* b/c.go {d}/f_g-h.txt\n\n" + mit + "\n------------------\n\nFiles: s2/cmd/internal/readahead/*\n\n" + mit,
	})
	if r := Scan([]Module{m}, Policy{}); len(r.Findings) != 0 {
		t.Errorf("path-list Files: lines: findings = %v", r.Findings)
	}
}

func TestTheUnlicenseGrantIsNotANonCommercialRestriction(t *testing.T) {
	body, err := templates.ReadFile("templates/Unlicense.txt")
	if err != nil {
		t.Fatal(err)
	}
	if got := Classify(string(body)); got != "Unlicense" {
		t.Errorf("Classify(Unlicense) = %q, want Unlicense", got)
	}
	for _, extra := range []string{"\nFor noncommercial use only.\n", "\nNon-commercial use only.\n"} {
		if got := Classify(string(body) + extra); got != "Non-Commercial" {
			t.Errorf("Unlicense + %q: Classify = %q, want Non-Commercial", extra, got)
		}
	}
}

func TestRestrictionWordsInAHolderSlotAreRefused(t *testing.T) {
	isc := realText(t, "coder-websocket/LICENSE.txt")
	bsd := realText(t, "mathutil/LICENSE")
	std := readFixture(t, "BSD-3-Clause")
	for _, c := range []struct{ name, text string }{
		{"isc noncommercial", strings.Replace(isc, `"AS IS" AND THE AUTHOR DISCLAIMS`, `"AS IS" AND THE AUTHOR FOR NONCOMMERCIAL USE ONLY DISCLAIMS`, 1)},
		{"bsd-authors noncommercial", strings.Replace(bsd, "THE COPYRIGHT HOLDERS AND CONTRIBUTORS\n\"AS IS\"", "THE AUTHORS FOR NONCOMMERCIAL EVALUATION ONLY \"AS IS\"", 1)},
		{"bsd noncommercial name", strings.Replace(std, "Neither the name of Google LLC nor", "Neither the name of the noncommercial evaluation only nor", 1)},
		{"isc first slot resale", strings.Replace(isc, `"AS IS" AND THE AUTHOR DISCLAIMS`, `"AS IS" AND THE AUTHOR, NOT FOR RESALE, DISCLAIMS`, 1)},
		{"isc last slot resale", strings.Replace(isc, "IN NO EVENT SHALL THE AUTHOR BE LIABLE", "IN NO EVENT SHALL THE AUTHOR WHO MAY NOT BE RESOLD BE LIABLE", 1)},
		{"bsd name gplv3", strings.Replace(std, "Neither the name of Google LLC nor", "Neither the name of the GPLv3 project nor", 1)},
		{"bsd last slot internal use", strings.Replace(std, "IN NO EVENT SHALL THE COPYRIGHT\nOWNER OR CONTRIBUTORS", "IN NO EVENT SHALL THE OWNER FOR INTERNAL USE", 1)},
	} {
		if strings.Count(c.text, "\n") == 0 {
			t.Fatalf("%s: probe text empty", c.name)
		}
		if got := Classify(c.text); slices.Contains(Allowed, got) {
			t.Errorf("%s: Classify = %q, want a finding", c.name, got)
		}
	}
	for _, file := range []string{"coder-websocket/LICENSE.txt", "mathutil/LICENSE", "go-humanize/LICENSE"} {
		if got := Classify(realText(t, file)); !slices.Contains(Allowed, got) {
			t.Errorf("real %s: Classify = %q, want allowed", file, got)
		}
	}
}
