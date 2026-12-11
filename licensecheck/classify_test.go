package licensecheck

import (
	"strings"
	"testing"
)

func TestClassifyByText(t *testing.T) {
	for _, tc := range []struct {
		fixture string
		want    string
		rule    string
	}{
		{"MIT", "MIT", ""},
		{"BSD-2-Clause", "BSD-2-Clause", ""},
		{"BSD-3-Clause", "BSD-3-Clause", ""},
		{"ISC", "ISC", ""},
		{"Apache-2.0", "Apache-2.0", ""},
		{"MPL-2.0", "MPL-2.0", RuleRulingRequired},
		{"MIT-altered", Unrecognised, RuleUnrecognised},
		{"GPL-3.0", "GPL", RuleRefused},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			if got := Classify(readFixture(t, tc.fixture)); got != tc.want {
				t.Fatalf("Classify = %q, want %q", got, tc.want)
			}
			m := licensedModule(t, "example.com/m", "v1.0.0", map[string]string{"LICENSE": readFixture(t, tc.fixture)})
			f, found := findingFor(Scan([]Module{m}, Policy{}), "example.com/m")
			if found != (tc.rule != "") || f.Rule != tc.rule {
				t.Errorf("finding = %+v, found %v, want rule %q", f, found, tc.rule)
			}
		})
	}
}

func TestClassifyTemplatesOfTheRemainingAllowedLicenses(t *testing.T) {
	for _, id := range []string{"MIT-0", "0BSD", "Zlib", "Unlicense"} {
		body, err := templates.ReadFile("templates/" + id + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(string(body), "<<>>", "the author")
		if got := Classify("Copyright (c) 2020 Someone\n\n" + text); got != id {
			t.Errorf("Classify(%s) = %q", id, got)
		}
	}
}

func TestClassifyRefusedFamilies(t *testing.T) {
	for text, want := range map[string]string{
		"GNU LESSER GENERAL PUBLIC LICENSE Version 3":   "LGPL",
		"GNU AFFERO GENERAL PUBLIC LICENSE Version 3":   "AGPL",
		"Server Side Public License VERSION 1":          "SSPL",
		"Business Source License 1.1":                   "BUSL",
		"\"Commons Clause\" License Condition v1.0":     "Commons-Clause",
		"Licensed for non-commercial use only. MIT ...": "Non-Commercial",
		"":                                    NoLicense,
		"Some bespoke words nobody has seen.": Unrecognised,
	} {
		if got := Classify(text); got != want {
			t.Errorf("Classify(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestClassifyRejectsTrailingAdditionsToAnAllowedText(t *testing.T) {
	text := readFixture(t, "MIT") + "\nAdditional term: you may not sell this software.\n"
	if got := Classify(text); got != Unrecognised {
		t.Errorf("Classify(MIT + extra term) = %q", got)
	}
}

func TestClassifyChecksApacheListItemsThatStartWithC(t *testing.T) {
	text := strings.Replace(readFixture(t, "Apache-2.0"), "(c) You must retain", "(c) You need not retain", 1)
	if got := Classify(text); got != Unrecognised {
		t.Errorf("Classify(Apache with clause (c) altered) = %q", got)
	}
}

func TestCopyrightLinePrefersLicenseThenNotice(t *testing.T) {
	if got := copyrightLine(readFixture(t, "BSD-2-Clause"), ""); got != "Copyright (c) 2015, Dave Cheney <dave@cheney.net>" {
		t.Errorf("copyrightLine = %q", got)
	}
	if got := copyrightLine(readFixture(t, "Apache-2.0"), readFixture(t, "NOTICE")); got != "Copyright 2024 Example Authors" {
		t.Errorf("copyrightLine Apache = %q", got)
	}
	if got := copyrightLine("no holder here", ""); got != noCopyright {
		t.Errorf("copyrightLine none = %q", got)
	}
}
