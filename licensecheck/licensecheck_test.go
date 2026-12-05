package licensecheck

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func findingFor(r Report, module string) (Finding, bool) {
	for _, f := range r.Findings {
		if f.Module == module {
			return f, true
		}
	}
	return Finding{}, false
}

func TestBinaryWithGPLAndUnlicensedModulesGivesNamedFindings(t *testing.T) {
	bin, cache := buildFixtureBinary(t, []fixtureModule{
		{path: "example.com/copyleft", version: "v1.2.0", files: map[string]string{"LICENSE": readFixture(t, "GPL-3.0")}},
		{path: "example.com/bare", version: "v0.3.0"},
		{path: "example.com/permissive", version: "v1.0.0", files: map[string]string{"LICENSE": readFixture(t, "MIT")}},
	})
	mods, err := ReadBinary(bin, cache)
	if err != nil {
		t.Fatal(err)
	}
	r := Scan(mods, Policy{})
	gpl, ok := findingFor(r, "example.com/copyleft")
	if !ok || gpl.Version != "v1.2.0" || gpl.License != "GPL" || gpl.Rule != RuleRefused {
		t.Errorf("GPL finding = %+v, %v", gpl, ok)
	}
	bare, ok := findingFor(r, "example.com/bare")
	if !ok || bare.License != NoLicense || bare.Rule != RuleNoLicense {
		t.Errorf("no-license finding = %+v, %v", bare, ok)
	}
	if _, ok := findingFor(r, "example.com/permissive"); ok {
		t.Errorf("MIT module gave a finding: %+v", r.Findings)
	}
	if r.Err() == nil || !strings.Contains(r.Err().Error(), "example.com/copyleft@v1.2.0") {
		t.Errorf("Err() = %v, want it to name the GPL module", r.Err())
	}
}

func TestReadBinaryListsDependenciesNotTheMainModule(t *testing.T) {
	bin, cache := buildFixtureBinary(t, []fixtureModule{
		{path: "example.com/Upper", version: "v1.0.0", files: map[string]string{"LICENSE": readFixture(t, "MIT")}},
	})
	mods, err := ReadBinary(bin, cache)
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) != 1 || mods[0].Path != "example.com/Upper" || mods[0].Version != "v1.0.0" {
		t.Fatalf("modules = %+v", mods)
	}
	if want := filepath.Join(cache, "example.com", "!upper@v1.0.0"); mods[0].Dir != want {
		t.Errorf("Dir = %q, want %q", mods[0].Dir, want)
	}
}

func TestReadBinaryRefusesANonGoFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "not-a-binary")
	write(t, p, "hello")
	if _, err := ReadBinary(p, t.TempDir()); err == nil {
		t.Fatal("ReadBinary of a text file returned no error")
	}
}

func TestScanFailsClosedOnNoModules(t *testing.T) {
	if Scan(nil, Policy{}).Err() == nil {
		t.Fatal("Scan of no modules passed")
	}
}

func licensedModule(t *testing.T, path, version string, files map[string]string) Module {
	t.Helper()
	dir := filepath.Join(t.TempDir(), filepath.Base(path))
	for name, body := range files {
		write(t, filepath.Join(dir, name), body)
	}
	return Module{Path: path, Version: version, Dir: dir}
}

func TestNoticesListEveryModuleWithCopyrightLicenseAndApacheNotice(t *testing.T) {
	mods := []Module{
		licensedModule(t, "example.com/mit", "v1.0.0", map[string]string{"LICENSE": readFixture(t, "MIT")}),
		licensedModule(t, "example.com/apache", "v2.3.4", map[string]string{"LICENSE": readFixture(t, "Apache-2.0"), "NOTICE": readFixture(t, "NOTICE")}),
	}
	r := Scan(mods, Policy{})
	if r.Err() != nil {
		t.Fatalf("clean scan: %v", r.Err())
	}
	for _, want := range []string{
		"example.com/mit v1.0.0", "License: MIT", "Copyright (c) 2012-2020 Mat Ryer, Tyler Bunnell and contributors.",
		"Permission is hereby granted, free of charge",
		"example.com/apache v2.3.4", "License: Apache-2.0", "Copyright 2024 Example Authors",
		"TERMS AND CONDITIONS FOR USE, REPRODUCTION, AND DISTRIBUTION",
		"This product includes software developed by Example Authors.",
	} {
		if !strings.Contains(r.Notices, want) {
			t.Errorf("notices lack %q", want)
		}
	}
	if strings.Index(r.Notices, "example.com/apache") > strings.Index(r.Notices, "example.com/mit") {
		t.Error("notices are not sorted by module path")
	}
}

func TestScanDeduplicatesModulesAcrossBinaries(t *testing.T) {
	m := licensedModule(t, "example.com/mit", "v1.0.0", map[string]string{"LICENSE": readFixture(t, "MIT")})
	r := Scan([]Module{m, m}, Policy{})
	if n := strings.Count(r.Notices, "example.com/mit v1.0.0"); n != 1 {
		t.Errorf("module listed %d times", n)
	}
}

func TestEveryLicenseFileMustPass(t *testing.T) {
	m := licensedModule(t, "example.com/dual", "v1.0.0", map[string]string{
		"LICENSE-MIT": readFixture(t, "MIT"), "COPYING": readFixture(t, "GPL-3.0"),
	})
	f, ok := findingFor(Scan([]Module{m}, Policy{}), "example.com/dual")
	if !ok || f.Rule != RuleRefused {
		t.Errorf("finding = %+v, %v", f, ok)
	}
}

func TestLockfileProductionPackagesOnly(t *testing.T) {
	for _, tc := range []struct {
		dir  string
		want []string
	}{
		{"lock-v2", []string{"@scope/util@2.1.0", "inner@0.2.0", "left-pad@1.3.0"}},
		{"lock-v3", []string{"fsevents@2.3.3", "preact@10.19.3"}},
	} {
		t.Run(tc.dir, func(t *testing.T) {
			lock := filepath.Join("testdata", tc.dir, "package-lock.json")
			mods, err := ReadLockfile(lock)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, m := range mods {
				got = append(got, m.Path+"@"+m.Version)
				if !strings.HasPrefix(m.Dir, filepath.Join("testdata", tc.dir, "node_modules")) {
					t.Errorf("%s Dir = %q", m.Path, m.Dir)
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Errorf("packages = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLockfileV1IsRefused(t *testing.T) {
	p := filepath.Join(t.TempDir(), "package-lock.json")
	write(t, p, `{"lockfileVersion":1,"dependencies":{"a":{"version":"1.0.0"}}}`)
	if _, err := ReadLockfile(p); err == nil {
		t.Fatal("v1 lockfile accepted")
	}
}

func TestUnreadableLicenseDirFailsClosed(t *testing.T) {
	m := Module{Path: "example.com/gone", Version: "v1.0.0", Dir: filepath.Join(t.TempDir(), "missing")}
	f, ok := findingFor(Scan([]Module{m}, Policy{}), "example.com/gone")
	if !ok || f.Rule != RuleNoLicense {
		t.Errorf("finding = %+v, %v", f, ok)
	}
}
