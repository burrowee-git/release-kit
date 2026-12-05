package licensecheck

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
)

type Ruling struct {
	Module   string
	Versions string
	License  string
	Ref      string
}

type Policy struct {
	Rulings []Ruling
}

type constraint struct {
	op      string
	version string
}

func LoadPolicy(path string) (Policy, error) {
	f, err := os.Open(path)
	if err != nil {
		return Policy{}, fmt.Errorf("licensecheck: policy: %w", err)
	}
	defer f.Close()
	return ParsePolicy(f)
}

func ParsePolicy(r io.Reader) (Policy, error) {
	var p Policy
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		ru, err := parseRuling(line)
		if err != nil {
			return Policy{}, fmt.Errorf("licensecheck: policy line %d: %w", n, err)
		}
		p.Rulings = append(p.Rulings, ru)
	}
	if err := sc.Err(); err != nil {
		return Policy{}, fmt.Errorf("licensecheck: policy: %w", err)
	}
	return p, nil
}

func parseRuling(line string) (Ruling, error) {
	f := strings.Fields(line)
	if len(f) != 5 || f[0] != "ruling" {
		return Ruling{}, fmt.Errorf("want \"ruling <module> <versions> <license> <ref>\", got %q", line)
	}
	ru := Ruling{Module: f[1], Versions: f[2], License: f[3], Ref: f[4]}
	if !slices.Contains(rulable, ru.License) {
		return Ruling{}, fmt.Errorf("license %q cannot be ruled; one of %v", ru.License, rulable)
	}
	if _, err := parseRange(ru.Versions); err != nil {
		return Ruling{}, err
	}
	return ru, nil
}

func parseRange(s string) ([]constraint, error) {
	var out []constraint
	for _, part := range strings.Split(s, ",") {
		c, ok := parseConstraint(part)
		if !ok {
			return nil, fmt.Errorf("bad version constraint %q in %q", part, s)
		}
		out = append(out, c)
	}
	return out, nil
}

func parseConstraint(s string) (constraint, bool) {
	for _, op := range []string{">=", "<=", ">", "<", "="} {
		if v, ok := strings.CutPrefix(s, op); ok {
			v = strings.TrimPrefix(v, "v")
			return constraint{op: op, version: v}, v != "" && v[0] >= '0' && v[0] <= '9'
		}
	}
	return constraint{}, false
}

func (p Policy) allows(m Module, id string) (string, bool) {
	if slices.Contains(Allowed, id) {
		return "", true
	}
	for _, ru := range p.Rulings {
		if ru.Module == m.Path && ru.License == id && inRange(m.Version, ru.Versions) {
			return ru.Ref, true
		}
	}
	return "", false
}

func inRange(version, versions string) bool {
	cs, err := parseRange(versions)
	if err != nil {
		return false
	}
	for _, c := range cs {
		cmp := compareVersions(version, c.version)
		ok := map[string]bool{">=": cmp >= 0, "<=": cmp <= 0, ">": cmp > 0, "<": cmp < 0, "=": cmp == 0}[c.op]
		if !ok {
			return false
		}
	}
	return true
}

func compareVersions(a, b string) int {
	ca, pa := splitVersion(a)
	cb, pb := splitVersion(b)
	for i := range 3 {
		if ca[i] != cb[i] {
			if ca[i] < cb[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case pa == pb:
		return 0
	case pa == "":
		return 1
	case pb == "":
		return -1
	}
	return strings.Compare(pa, pb)
}

func splitVersion(v string) ([3]int, string) {
	v, _, _ = strings.Cut(strings.TrimPrefix(v, "v"), "+")
	core, pre, _ := strings.Cut(v, "-")
	var nums [3]int
	for i, s := range strings.SplitN(core, ".", 3) {
		nums[i], _ = strconv.Atoi(s)
	}
	return nums, pre
}
