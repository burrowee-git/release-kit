package licensecheck

import (
	"embed"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	NoLicense    = "none"
	Unrecognised = "unrecognised"
	noCopyright  = "(no copyright line in the license or NOTICE)"
	wildcard     = "(?:[a-z0-9]+ ){0,12}"
	tailSuffix   = ".tail.txt"
)

var licenseTermWords = []string{
	"license", "licence", "licensed", "licenced", "licenses", "licensing", "permission", "permitted", "permit",
	"terms", "term", "conditions", "condition", "gpl", "lgpl", "agpl", "gnu", "use", "used", "using",
	"commercial", "noncommercial", "distribute", "distributed", "distribution", "redistribute", "redistribution",
	"sell", "sale", "not", "only", "except", "warranty", "public", "domain", "proprietary", "restricted",
}

var Allowed = []string{"MIT", "MIT-0", "BSD-2-Clause", "BSD-3-Clause", "ISC", "Apache-2.0", "0BSD", "Zlib", "CC0-1.0", "Unlicense"}

var rulable = []string{"MPL-2.0", Unrecognised, NoLicense}

//go:embed templates/*.txt
var templates embed.FS

var (
	copyrightRe  = regexp.MustCompile(`(?i)^\s*(copyright\s*(\(c\)|©|\d)|(\(c\)|©)\s*\d)`)
	reservedRe   = regexp.MustCompile(`(?i)^\s*all rights reserved\.?\s*$`)
	listMarkerRe = regexp.MustCompile(`^\s*(?:\d+\.|\([a-z0-9]+\)|[*\-•])\s+`)
	nonWordRe    = regexp.MustCompile(`[^a-z0-9]+`)
	matchers     = loadMatchers()
)

var titles = []string{
	"mit license", "the mit license", "the mit license mit", "mit no attribution", "isc license",
	"bsd 2 clause license", "bsd 3 clause license", "the bsd 2 clause license", "the bsd 3 clause license",
	"zero clause bsd", "bsd zero clause license", "zlib license", "the zlib license", "the unlicense", "unlicense",
}

var refusedFamilies = []struct{ phrase, id string }{
	{"gnu affero general public license", "AGPL"},
	{"gnu lesser general public license", "LGPL"},
	{"gnu library general public license", "LGPL"},
	{"gnu general public license", "GPL"},
	{"server side public license", "SSPL"},
	{"business source license", "BUSL"},
	{"commons clause", "Commons-Clause"},
}

type matcher struct {
	id string
	re *regexp.Regexp
}

func loadMatchers() []matcher {
	entries, err := templates.ReadDir("templates")
	if err != nil {
		panic(err)
	}
	var out []matcher
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), tailSuffix) {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".txt")
		pattern := templatePattern("templates/" + e.Name())
		if _, err := templates.ReadFile("templates/" + id + tailSuffix); err == nil {
			pattern += "(?: " + templatePattern("templates/"+id+tailSuffix) + ")?"
		}
		out = append(out, matcher{id: id, re: regexp.MustCompile("^" + pattern + "$")})
	}
	return out
}

func templatePattern(name string) string {
	body, err := templates.ReadFile(name)
	if err != nil {
		panic(err)
	}
	var parts []string
	for _, piece := range strings.Split(string(body), "<<>>") {
		parts = append(parts, regexp.QuoteMeta(normalize(piece, false)))
	}
	return strings.Join(parts, " "+wildcard)
}

func plainCopyright(line string) bool {
	if !copyrightRe.MatchString(line) {
		return false
	}
	for _, w := range strings.Fields(nonWordRe.ReplaceAllString(strings.ToLower(line), " ")) {
		if slices.Contains(licenseTermWords, w) {
			return false
		}
	}
	return true
}

func normalize(text string, keepCopyright bool) string {
	var kept []string
	for _, line := range strings.Split(text, "\n") {
		if !keepCopyright && (plainCopyright(line) || reservedRe.MatchString(line)) {
			continue
		}
		line = listMarkerRe.ReplaceAllString(line, "")
		words := strings.TrimSpace(nonWordRe.ReplaceAllString(strings.ToLower(line), " "))
		if words == "" || (len(kept) == 0 && slices.Contains(titles, words)) {
			continue
		}
		kept = append(kept, words)
	}
	return strings.Join(kept, " ")
}

func Classify(text string) string {
	full := normalize(text, true)
	if full == "" {
		return NoLicense
	}
	norm := normalize(text, false)
	if strings.HasPrefix(norm, "mozilla public license version 2 0") {
		return "MPL-2.0"
	}
	for _, f := range refusedFamilies {
		if strings.Contains(full, f.phrase) {
			return f.id
		}
	}
	for _, m := range matchers {
		if m.re.MatchString(norm) {
			return m.id
		}
	}
	if strings.Contains(full, "non commercial") || strings.Contains(full, "noncommercial") {
		return "Non-Commercial"
	}
	return Unrecognised
}

func copyrightLine(license, notice string) string {
	for _, text := range []string{license, notice} {
		for _, line := range strings.Split(text, "\n") {
			if copyrightRe.MatchString(line) {
				return strings.TrimSpace(line)
			}
		}
	}
	return noCopyright
}

type licenseFile struct {
	name string
	text string
	id   string
}

func readLicenseFiles(dir string) ([]licenseFile, string) {
	entries, err := os.ReadDir(dir)
	if err != nil || dir == "" {
		return nil, ""
	}
	var files []licenseFile
	var notice []string
	for _, e := range entries {
		upper := strings.ToUpper(e.Name())
		isLicense := hasAnyPrefix(upper, "LICENSE", "LICENCE", "COPYING", "UNLICENSE")
		if !e.Type().IsRegular() || (!isLicense && !strings.HasPrefix(upper, "NOTICE")) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			files = append(files, licenseFile{name: e.Name(), id: Unrecognised})
			continue
		}
		if isLicense {
			files = append(files, licenseFile{name: e.Name(), text: string(b), id: Classify(string(b))})
		} else {
			notice = append(notice, string(b))
		}
	}
	return files, strings.Join(notice, "\n")
}

func hasAnyPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
