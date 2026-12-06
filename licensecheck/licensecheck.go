package licensecheck

import (
	"errors"
	"slices"
	"strings"
)

const (
	RuleRefused        = "refused"
	RuleRulingRequired = "ruling-required"
	RuleUnrecognised   = "unrecognised"
	RuleNoLicense      = "no-license"
	RuleNoModules      = "no-modules"
)

type Module struct {
	Path        string
	Version     string
	Dir         string
	Replacement string
}

type Finding struct {
	Module  string
	Version string
	License string
	Rule    string
}

func (f Finding) Error() string {
	return f.Module + "@" + f.Version + ": license " + f.License + ": " + f.Rule
}

type Report struct {
	Findings []Finding
	Notices  string
}

func (r Report) Err() error {
	errs := make([]error, 0, len(r.Findings))
	for _, f := range r.Findings {
		errs = append(errs, f)
	}
	if err := errors.Join(errs...); err != nil {
		return errors.New("licensecheck: " + err.Error())
	}
	return nil
}

type judged struct {
	module  Module
	files   []licenseFile
	notice  string
	rulings []string
	finding *Finding
}

func Scan(mods []Module, p Policy) Report {
	if len(mods) == 0 {
		return Report{Findings: []Finding{{Module: "(none)", License: NoLicense, Rule: RuleNoModules}}}
	}
	var r Report
	var all []judged
	for _, m := range unique(mods) {
		if p.firstParty(m) {
			continue
		}
		j := judge(m, p)
		if j.finding != nil {
			r.Findings = append(r.Findings, *j.finding)
		}
		all = append(all, j)
	}
	r.Notices = notices(all)
	return r
}

func unique(mods []Module) []Module {
	seen := map[string]bool{}
	var out []Module
	for _, m := range mods {
		key := m.Path + "@" + m.Version
		if !seen[key] {
			seen[key] = true
			out = append(out, m)
		}
	}
	slices.SortFunc(out, func(a, b Module) int {
		return strings.Compare(a.Path+"@"+a.Version, b.Path+"@"+b.Version)
	})
	return out
}

func judge(m Module, p Policy) judged {
	j := judged{module: m}
	j.files, j.notice = readLicenseFiles(m.Dir)
	if len(j.files) == 0 {
		j.files = []licenseFile{{id: NoLicense}}
	}
	var failed []Finding
	for _, f := range j.files {
		if ref, ok := p.allows(m, f.id); ok {
			if ref != "" {
				j.rulings = append(j.rulings, ref)
			}
			continue
		}
		failed = append(failed, Finding{Module: m.Path, Version: m.Version, License: f.id, Rule: ruleFor(f.id)})
	}
	if len(failed) > 0 {
		pick := failed[0]
		for _, f := range failed {
			if f.Rule == RuleRefused {
				pick = f
				break
			}
		}
		j.finding = &pick
	}
	return j
}

func ruleFor(id string) string {
	switch {
	case id == NoLicense:
		return RuleNoLicense
	case id == Unrecognised:
		return RuleUnrecognised
	case slices.Contains(rulable, id):
		return RuleRulingRequired
	}
	return RuleRefused
}
