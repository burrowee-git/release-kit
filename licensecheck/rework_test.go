package licensecheck

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestClassifyRejectsAnAdditionAfterTheApacheAppendix(t *testing.T) {
	text := readFixture(t, "Apache-2.0") + "\nAdditional term: you may not sell this software.\n"
	if got := Classify(text); got != Unrecognised {
		t.Errorf("Classify(Apache + appendix + extra term) = %q, want %q", got, Unrecognised)
	}
}

func TestClassifyRejectsAChangedApacheAppendix(t *testing.T) {
	base := readFixture(t, "Apache-2.0")
	text := base[:len(base)-len("limitations under the License.\n")] + "limitations under the License, except resale.\n"
	if got := Classify(text); got != Unrecognised {
		t.Errorf("Classify(Apache with changed appendix) = %q, want %q", got, Unrecognised)
	}
}

func mitBody(t *testing.T) string {
	t.Helper()
	body, err := templates.ReadFile("templates/MIT.txt")
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestClassifySeesARefusedLicenseOnACopyrightLine(t *testing.T) {
	text := "Copyright 2020 Foo. Licensed under the GNU General Public License v3, not MIT.\n\n" + mitBody(t)
	if got := Classify(text); got != "GPL" {
		t.Errorf("Classify(GPL on copyright line + MIT) = %q, want GPL", got)
	}
}

func TestClassifyRejectsLicenseTermsOnACopyrightLine(t *testing.T) {
	for _, line := range []string{
		"Copyright 2020 Foo, licensed for internal evaluation only.",
		"Copyright (c) 2020 Foo. Use is permitted on Tuesdays.",
	} {
		if got := Classify(line + "\n\n" + mitBody(t)); got != Unrecognised {
			t.Errorf("Classify(%q + MIT) = %q, want %q", line, got, Unrecognised)
		}
	}
}

func TestClassifyStillSetsAsidePlainCopyrightLines(t *testing.T) {
	for _, line := range []string{
		"Copyright (c) 2012-2020 Mat Ryer, Tyler Bunnell and contributors.",
		"Copyright 2009 The Go Authors. All rights reserved.",
		"Copyright © 2021, 2022 Example Corp <legal@example.com>",
	} {
		if got := Classify(line + "\n\n" + mitBody(t)); got != "MIT" {
			t.Errorf("Classify(%q + MIT) = %q, want MIT", line, got)
		}
	}
}

func TestLockfileWorkspaceFileAndLinkEntries(t *testing.T) {
	lock := filepath.Join("testdata", "lock-workspace", "package-lock.json")
	mods, err := ReadLockfile(lock)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	var names []string
	for _, m := range mods {
		got[m.Path+"@"+m.Version] = m.Dir
		names = append(names, m.Path+"@"+m.Version)
	}
	want := []string{"@acme/lib-core@1.0.0", "@s/b@2.0.0", "a@1.1.0", "ext@", "ui@0.4.0", "vendor/local-tool@0.0.1"}
	slices.Sort(names)
	if !slices.Equal(names, want) {
		t.Fatalf("packages = %q, want %q", names, want)
	}
	root := filepath.Join("testdata", "lock-workspace")
	for key, dir := range map[string]string{
		"@acme/lib-core@1.0.0":    filepath.Join(root, "packages", "lib-core"),
		"ext@":                    filepath.Join("testdata", "outside", "ext"),
		"@s/b@2.0.0":              filepath.Join(root, "node_modules", "a", "node_modules", "@s", "b"),
		"ui@0.4.0":                filepath.Join(root, "apps", "ui"),
		"vendor/local-tool@0.0.1": filepath.Join(root, "vendor", "local-tool"),
	} {
		if got[key] != dir {
			t.Errorf("%s Dir = %q, want %q", key, got[key], dir)
		}
	}
}

func TestUnreadableLicenseFileFailsClosed(t *testing.T) {
	m := licensedModule(t, "example.com/locked", "v1.0.0", map[string]string{
		"LICENSE": readFixture(t, "MIT"), "LICENSE-EXTRA": readFixture(t, "MIT"),
	})
	locked := filepath.Join(m.Dir, "LICENSE-EXTRA")
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o644) })
	if _, err := os.ReadFile(locked); err == nil {
		t.Skip("running as a user that reads mode-000 files")
	}
	f, ok := findingFor(Scan([]Module{m}, Policy{}), "example.com/locked")
	if !ok || f.License != Unrecognised || f.Rule != RuleUnrecognised {
		t.Errorf("finding = %+v, %v", f, ok)
	}
}

func TestReplaceToALocalDirectoryFailsClosed(t *testing.T) {
	bin, cache := buildFixtureBinary(t, []fixtureModule{
		{path: "example.com/vendored", version: "v0.0.0", local: true, files: map[string]string{"LICENSE": readFixture(t, "MIT")}},
	})
	mods, err := ReadBinary(bin, cache)
	if err != nil {
		t.Fatal(err)
	}
	f, ok := findingFor(Scan(mods, Policy{}), "example.com/vendored")
	if !ok || f.Rule != RuleNoLicense || f.Version != "" {
		t.Errorf("finding = %+v, %v (modules %+v)", f, ok, mods)
	}
}

func TestReplaceToAnotherVersionReadsTheReplacement(t *testing.T) {
	fork := fixtureModule{path: "example.com/fork", version: "v1.1.0", files: map[string]string{"LICENSE": readFixture(t, "GPL-3.0")}}
	bin, cache := buildFixtureBinary(t, []fixtureModule{
		{path: "example.com/orig", version: "v1.0.0", swapTo: &fork},
	})
	mods, err := ReadBinary(bin, cache)
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) != 1 || mods[0].Path != "example.com/orig" || mods[0].Version != "v1.1.0" ||
		mods[0].Dir != filepath.Join(cache, "example.com", "fork@v1.1.0") {
		t.Fatalf("modules = %+v", mods)
	}
	if f, ok := findingFor(Scan(mods, Policy{}), "example.com/orig"); !ok || f.Rule != RuleRefused {
		t.Errorf("finding = %+v, %v", f, ok)
	}
}

func TestCC0HasNoTemplateSoItIsUnrecognised(t *testing.T) {
	if got := Classify(readFixture(t, "CC0-1.0")); got != Unrecognised {
		t.Errorf("Classify(CC0) = %q, want %q", got, Unrecognised)
	}
}

func TestARefusedLicenseWinsOverAnEarlierFinding(t *testing.T) {
	m := licensedModule(t, "example.com/mixed", "v1.0.0", map[string]string{
		"COPYING": readFixture(t, "MPL-2.0"), "LICENSE": readFixture(t, "GPL-3.0"),
	})
	f, ok := findingFor(Scan([]Module{m}, Policy{}), "example.com/mixed")
	if !ok || f.Rule != RuleRefused || f.License != "GPL" {
		t.Errorf("finding = %+v, %v", f, ok)
	}
}

func TestReadBinaryRefusesAnEmptyModuleCache(t *testing.T) {
	if _, err := ReadBinary("unused", ""); err == nil {
		t.Fatal("ReadBinary with an empty module cache returned no error")
	}
}
