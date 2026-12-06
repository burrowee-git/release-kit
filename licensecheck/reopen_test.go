package licensecheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func firstPartyPolicy(t *testing.T, lines string) Policy {
	t.Helper()
	p, err := ParsePolicy(strings.NewReader(lines))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFirstPartyPrefixExemptsOnlyOnAPathBoundary(t *testing.T) {
	for _, prefix := range []string{"github.com/burrowee-git/", "github.com/burrowee-git"} {
		p := firstPartyPolicy(t, "firstparty "+prefix+"\n")
		r := Scan([]Module{
			{Path: "github.com/burrowee-git/core/relay", Version: "v0.1.80"},
			{Path: "github.com/burrowee-git", Version: "v0.0.1"},
			{Path: "github.com/burrowee-gitx/foo", Version: "v1.0.0"},
		}, p)
		if _, ok := findingFor(r, "github.com/burrowee-git/core/relay"); ok {
			t.Errorf("prefix %q: first-party module has a finding: %v", prefix, r.Findings)
		}
		if f, ok := findingFor(r, "github.com/burrowee-gitx/foo"); !ok || f.Rule != RuleNoLicense {
			t.Errorf("prefix %q: burrowee-gitx finding = %+v, %v", prefix, f, ok)
		}
		if strings.Contains(r.Notices, "core/relay") {
			t.Errorf("prefix %q: notices name an exempt module:\n%s", prefix, r.Notices)
		}
		if !strings.Contains(r.Notices, "github.com/burrowee-gitx/foo v1.0.0") {
			t.Errorf("prefix %q: notices miss the third-party module:\n%s", prefix, r.Notices)
		}
	}
}

func TestFirstPartyLocalReplaceIsExempt(t *testing.T) {
	r := Scan([]Module{{Path: "github.com/burrowee-git/relay"}}, firstPartyPolicy(t, "firstparty github.com/burrowee-git/\n"))
	if len(r.Findings) != 0 {
		t.Errorf("findings = %v", r.Findings)
	}
}

func TestFirstPartyReplacedByAnOutsideModuleIsJudged(t *testing.T) {
	fork := fixtureModule{path: "example.com/fork", version: "v1.1.0", files: map[string]string{"LICENSE": readFixture(t, "GPL-3.0")}}
	bin, cache := buildFixtureBinary(t, []fixtureModule{
		{path: "github.com/burrowee-git/orig", version: "v1.0.0", swapTo: &fork},
	})
	mods, err := ReadBinary(bin, cache)
	if err != nil {
		t.Fatal(err)
	}
	if len(mods) != 1 || mods[0].Replacement != "example.com/fork" {
		t.Fatalf("modules = %+v", mods)
	}
	r := Scan(mods, firstPartyPolicy(t, "firstparty github.com/burrowee-git/\n"))
	if f, ok := findingFor(r, "github.com/burrowee-git/orig"); !ok || f.Rule != RuleRefused {
		t.Errorf("finding = %+v, %v", f, ok)
	}
}

func TestFirstPartyReplacedInsideThePrefixStaysExempt(t *testing.T) {
	m := Module{Path: "github.com/burrowee-git/orig", Version: "v1.0.0", Replacement: "github.com/burrowee-git/fork"}
	if r := Scan([]Module{m}, firstPartyPolicy(t, "firstparty github.com/burrowee-git/\n")); len(r.Findings) != 0 {
		t.Errorf("findings = %v", r.Findings)
	}
}

func TestAPolicyWithNoPrefixesExemptsNothing(t *testing.T) {
	r := Scan([]Module{{Path: "github.com/burrowee-git/core", Version: "v0.3.46"}}, Policy{})
	if f, ok := findingFor(r, "github.com/burrowee-git/core"); !ok || f.Rule != RuleNoLicense {
		t.Errorf("finding = %+v, %v", f, ok)
	}
}

func TestFirstPartyLineNeedsOnePrefix(t *testing.T) {
	for _, line := range []string{"firstparty\n", "firstparty a/ b/\n", "firstparty /\n"} {
		if _, err := ParsePolicy(strings.NewReader(line)); err == nil {
			t.Errorf("ParsePolicy(%q) returned no error", line)
		}
	}
}

func realModule(name string) Module {
	return Module{Path: "example.com/" + name, Version: "v1.0.0", Dir: filepath.Join("testdata", "modules", name)}
}

func TestTheSixRealTextsClassifyAsAllowed(t *testing.T) {
	for _, c := range []struct{ file, want string }{
		{"coder-websocket/LICENSE.txt", "ISC"},
		{"go-humanize/LICENSE", "MIT"},
		{"mathutil/LICENSE", "BSD-3-Clause"},
		{"libc/LICENSE", "BSD-3-Clause"},
		{"memory/LICENSE", "BSD-3-Clause"},
		{"memory/LICENSE-GO", "BSD-3-Clause"},
		{"memory/LICENSE-MMAP-GO", "BSD-3-Clause"},
	} {
		b, err := os.ReadFile(filepath.Join("testdata", "modules", c.file))
		if err != nil {
			t.Fatal(err)
		}
		if got := Classify(string(b)); got != c.want {
			t.Errorf("Classify(%s) = %q, want %q", c.file, got, c.want)
		}
	}
	for _, name := range []string{"coder-websocket", "go-humanize", "klauspost-compress", "mathutil", "libc", "memory"} {
		if r := Scan([]Module{realModule(name)}, Policy{}); len(r.Findings) != 0 {
			t.Errorf("%s: findings = %v", name, r.Findings)
		}
	}
}

func TestAFileOfSeveralSectionsIsJudgedSectionBySection(t *testing.T) {
	r := Scan([]Module{realModule("klauspost-compress")}, Policy{})
	want := "License: BSD-3-Clause AND Apache-2.0 AND MIT AND BSD-3-Clause AND MIT\n"
	if !strings.Contains(r.Notices, want) {
		t.Errorf("notices miss %q:\n%.600s", want, r.Notices)
	}
	if !strings.Contains(r.Notices, "Files: gzhttp/*") {
		t.Error("notices dropped the section headers")
	}
	b, err := os.ReadFile(filepath.Join("testdata", "modules", "klauspost-compress", "LICENSE"))
	if err != nil {
		t.Fatal(err)
	}
	altered := strings.Replace(string(b), "Copyright 2016 The filepathx Authors\n", "Copyright 2016 The filepathx Authors\n\nUse is permitted on Tuesdays.\n", 1)
	m := licensedModule(t, "example.com/sections", "v1.0.0", map[string]string{"LICENSE": altered})
	if f, ok := findingFor(Scan([]Module{m}, Policy{}), "example.com/sections"); !ok || f.Rule != RuleUnrecognised {
		t.Errorf("one unrecognised section: finding = %+v, %v", f, ok)
	}
}

func TestNoticeFilesGoIntoTheNoticesAndPass(t *testing.T) {
	r := Scan([]Module{realModule("libc"), realModule("memory")}, Policy{})
	if len(r.Findings) != 0 {
		t.Fatalf("findings = %v", r.Findings)
	}
	for _, want := range []string{"Third-Party Software Notices", "Memory_infra_logo.png", "License: BSD-3-Clause\n"} {
		if !strings.Contains(r.Notices, want) {
			t.Errorf("notices miss %q", want)
		}
	}
}

func TestANoticeFileWithRefusedVocabularyRefusesItsModule(t *testing.T) {
	for _, c := range []struct{ name, body, want string }{
		{"LICENSE-3RD-PARTY.md", "## foo\n\nThis part is under the GNU General Public License v3.\n", "GPL"},
		{"LICENSE-3RD-PARTY.md", "## foo\n\nLicensed under GPLv2.\n", "GPL"},
		{"LICENSE-3RD-PARTY", "## foo\n\nFor non-commercial use only.\n", "Non-Commercial"},
		{"LICENSE-LOGO", "Logo under A\u200bGPL-3.0\n", "AGPL"},
		{"LICENSE-3RD-PARTY.md", "## foo\n\nLicensed under G\u034fPL.\n", "GPL"},
	} {
		m := licensedModule(t, "example.com/noticed", "v1.0.0", map[string]string{"LICENSE": readFixture(t, "MIT"), c.name: c.body})
		f, ok := findingFor(Scan([]Module{m}, Policy{}), "example.com/noticed")
		if !ok || f.Rule != RuleRefused || f.License != c.want {
			t.Errorf("%s %q: finding = %+v, %v", c.name, c.body, f, ok)
		}
	}
}

func TestAnyOtherExtraFileIsStillALicense(t *testing.T) {
	for _, name := range []string{"LICENSE-EXTRA", "LICENSE-3RD", "LICENSE-LOGO-2", "COPYING-3RD-PARTY"} {
		m := licensedModule(t, "example.com/extra", "v1.0.0", map[string]string{"LICENSE": readFixture(t, "MIT"), name: "Anything goes.\n"})
		if f, ok := findingFor(Scan([]Module{m}, Policy{}), "example.com/extra"); !ok || f.Rule != RuleUnrecognised {
			t.Errorf("%s: finding = %+v, %v", name, f, ok)
		}
	}
}

func TestInvisibleCharactersCannotHideARefusedName(t *testing.T) {
	for _, name := range []string{"G\u200bPL", "GP\u00adL", "A\u200dGPL", "\ufeffGPL", "GPL\u2060v3", "L\u200cGPL",
		"G\u034fPL", "G\ufe0fPL", "G\U000E0100PL", "G\u3164PL", "G\u115fPL", "G\u180bPL"} {
		line := "Copyright 2020 Foo, " + name
		for _, got := range classifyAboveAndBelowMIT(t, line) {
			if got == "MIT" {
				t.Errorf("Classify with %q = MIT, want a finding", line)
			}
		}
	}
	if got := Classify("G\u200bNU G\u00adENERAL PUBLIC LICENSE\nVersion 3\n"); got != "GPL" {
		t.Errorf("hidden GPL heading = %q, want GPL", got)
	}
}

func TestInvisibleCharactersLeavePlainTextsAsTheyWere(t *testing.T) {
	for _, c := range []struct{ name, want string }{{"MIT", "MIT"}, {"BSD-3-Clause", "BSD-3-Clause"}, {"Apache-2.0", "Apache-2.0"}} {
		text := readFixture(t, c.name)
		for _, variant := range []string{text, "\ufeff" + text, strings.Replace(text, "Permission", "Per\u00admission", 1)} {
			if got := Classify(variant); got != c.want {
				t.Errorf("%s variant: Classify = %q, want %q", c.name, got, c.want)
			}
		}
	}
}

func TestGoStandardLibraryGetsANoticeEntry(t *testing.T) {
	bin, _ := buildFixtureBinary(t, []fixtureModule{
		{path: "example.com/dep", version: "v1.0.0", files: map[string]string{"LICENSE": readFixture(t, "MIT")}},
	})
	out, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	goroot := strings.TrimSpace(string(out))
	std, err := ReadGoStd(bin, goroot)
	if err != nil {
		t.Fatal(err)
	}
	if std.Path != GoStd || std.Version != runtime.Version() || std.Dir != goroot {
		t.Fatalf("std = %+v", std)
	}
	r := Scan([]Module{std}, Policy{})
	if len(r.Findings) != 0 {
		t.Fatalf("findings = %v", r.Findings)
	}
	for _, want := range []string{"std " + runtime.Version() + "\n", "License: BSD-3-Clause\n", "--- LICENSE ---\n", "The Go Authors"} {
		if !strings.Contains(r.Notices, want) {
			t.Errorf("notices miss %q", want)
		}
	}
}

func TestGoStandardLibraryNeedsAGoroot(t *testing.T) {
	bin, _ := buildFixtureBinary(t, []fixtureModule{
		{path: "example.com/dep", version: "v1.0.0", files: map[string]string{"LICENSE": readFixture(t, "MIT")}},
	})
	_, err := ReadGoStd(bin, "")
	if err == nil || !strings.Contains(err.Error(), "GOROOT") {
		t.Errorf("ReadGoStd(real binary, \"\") error = %v, want one naming GOROOT", err)
	}
}
