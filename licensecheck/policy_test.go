package licensecheck

import (
	"path/filepath"
	"strings"
	"testing"
)

const samplePolicy = `# license policy
ruling example.com/mpl >=v1.2.0,<v2.0.0 MPL-2.0 operator-2026-12-05-mpl
ruling example.com/bare =v0.3.0 none operator-2026-12-06-bare
`

func TestRulingAllowsItsModuleAndVersionRangeOnly(t *testing.T) {
	p, err := ParsePolicy(strings.NewReader(samplePolicy))
	if err != nil {
		t.Fatal(err)
	}
	mpl := readFixture(t, "MPL-2.0")
	for _, tc := range []struct {
		path, version string
		allowed       bool
	}{
		{"example.com/mpl", "v1.2.0", true},
		{"example.com/mpl", "v1.9.3", true},
		{"example.com/mpl", "v1.1.9", false},
		{"example.com/mpl", "v2.0.0", false},
		{"example.com/other", "v1.5.0", false},
	} {
		m := licensedModule(t, tc.path, tc.version, map[string]string{"LICENSE": mpl})
		r := Scan([]Module{m}, p)
		_, found := findingFor(r, tc.path)
		if found == tc.allowed {
			t.Errorf("%s@%s: finding %v, want allowed %v", tc.path, tc.version, found, tc.allowed)
		}
		if tc.allowed && !strings.Contains(r.Notices, "Ruling: operator-2026-12-05-mpl") {
			t.Errorf("notices lack the ruling reference")
		}
	}
}

func TestRulingForNoLicenseNamesTheExactVersion(t *testing.T) {
	p, err := ParsePolicy(strings.NewReader(samplePolicy))
	if err != nil {
		t.Fatal(err)
	}
	for v, allowed := range map[string]bool{"v0.3.0": true, "v0.3.1": false} {
		m := Module{Path: "example.com/bare", Version: v, Dir: filepath.Join(t.TempDir(), "empty")}
		_, found := findingFor(Scan([]Module{m}, p), "example.com/bare")
		if found == allowed {
			t.Errorf("bare@%s: finding %v, want allowed %v", v, found, allowed)
		}
	}
}

func TestRulingNeverOverridesARefusedLicense(t *testing.T) {
	p, err := ParsePolicy(strings.NewReader("ruling example.com/copyleft >=v0.0.0 GPL operator-x\n"))
	if err == nil {
		t.Fatalf("policy ruling a refused license parsed: %+v", p)
	}
}

func TestRulingLicenseMustMatchTheClassification(t *testing.T) {
	p, err := ParsePolicy(strings.NewReader("ruling example.com/m >=v1.0.0 MPL-2.0 operator-x\n"))
	if err != nil {
		t.Fatal(err)
	}
	m := licensedModule(t, "example.com/m", "v1.0.0", map[string]string{"LICENSE": readFixture(t, "MIT-altered")})
	if _, found := findingFor(Scan([]Module{m}, p), "example.com/m"); !found {
		t.Error("an MPL ruling allowed an unrecognised text")
	}
}

func TestParsePolicyRejectsMalformedLines(t *testing.T) {
	for _, line := range []string{
		"ruling example.com/m >=v1.0.0 MPL-2.0",
		"allow example.com/m >=v1.0.0 MPL-2.0 ref",
		"ruling example.com/m ~v1 MPL-2.0 ref",
		"ruling example.com/m >=v1.0.0 MIT ref",
	} {
		if _, err := ParsePolicy(strings.NewReader(line + "\n")); err == nil {
			t.Errorf("accepted %q", line)
		}
	}
}

func TestLoadPolicyReadsAFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "license-policy.txt")
	write(t, p, samplePolicy)
	pol, err := LoadPolicy(p)
	if err != nil || len(pol.Rulings) != 2 {
		t.Fatalf("LoadPolicy = %+v, %v", pol, err)
	}
	if _, err := LoadPolicy(filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Error("absent policy file loaded")
	}
}

func TestVersionCompareHandlesNpmAndPrereleases(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"v1.2.3", "1.2.3", 0},
		{"v1.10.0", "v1.9.0", 1},
		{"v1.0.0-rc1", "v1.0.0", -1},
		{"v0.0.0-20240101000000-abcdef", "v0.0.1", -1},
	} {
		if got := compareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("compareVersions(%q,%q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}
