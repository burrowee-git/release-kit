package licensecheck

import (
	"embed"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const (
	NoLicense    = "none"
	Unrecognised = "unrecognised"
	noCopyright  = "(no copyright line in the license or NOTICE)"
	wildcard     = "((?:[a-z0-9]+ ){0,12})"
	tailSuffix   = ".tail.txt"
	optionalLine = "?? "
	variantMark  = "~"
)

var Allowed = []string{"MIT", "MIT-0", "BSD-2-Clause", "BSD-3-Clause", "ISC", "Apache-2.0", "0BSD", "Zlib", "CC0-1.0", "Unlicense"}

var rulable = []string{"MPL-2.0", Unrecognised, NoLicense}

//go:embed templates/*.txt
var templates embed.FS

var (
	copyrightRe  = regexp.MustCompile(`(?i)^\s*(copyright\s*(\(c\)|©|\d)|(\(c\)|©)\s*\d)`)
	reservedRe   = regexp.MustCompile(`(?i)^\s*all rights reserved\.?\s*$`)
	listMarkerRe = regexp.MustCompile(`^\s*(?:\d+\.|\([a-z0-9]+\)|[*\-•])\s+`)
	nonWordRe    = regexp.MustCompile(`[^a-z0-9]+`)
	sectionRe    = regexp.MustCompile(`(?m)^[ \t]*-{3,}[ \t]*$`)
	filesLineRe  = regexp.MustCompile(`(?m)^Files:(?:[ \t]+[\w.{}\-]*[/*][\w./*{}\-]*)+[ \t]*$`)
	matchers     = loadMatchers()
)

var titles = []string{
	"mit license", "the mit license", "the mit license mit", "mit license expat", "mit no attribution", "isc license",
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
		id, _, _ := strings.Cut(strings.TrimSuffix(e.Name(), ".txt"), variantMark)
		pattern := templatePattern("templates/" + e.Name())
		if _, err := templates.ReadFile("templates/" + id + tailSuffix); err == nil {
			pattern += "(?:" + templatePattern("templates/"+id+tailSuffix) + ")?"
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
	var b strings.Builder
	var plain []string
	for _, line := range strings.Split(string(body), "\n") {
		optional, ok := strings.CutPrefix(strings.TrimSpace(line), optionalLine)
		if !ok {
			plain = append(plain, line)
			continue
		}
		b.WriteString(plainPattern(strings.Join(plain, "\n")))
		plain = nil
		b.WriteString("(?:" + regexp.QuoteMeta(normalize(optional, false)) + " )?")
	}
	b.WriteString(plainPattern(strings.Join(plain, "\n")))
	return b.String()
}

func plainPattern(text string) string {
	var b strings.Builder
	for i, piece := range strings.Split(text, "<<>>") {
		if i > 0 {
			b.WriteString(wildcard)
		}
		if n := normalize(piece, false); n != "" {
			b.WriteString(regexp.QuoteMeta(n) + " ")
		}
	}
	return b.String()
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

func visible(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.In(r, unicode.Cf, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point) {
			return -1
		}
		return r
	}, text)
}

func Classify(text string) string {
	text = visible(text)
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
	if nonCommercial(full) {
		return "Non-Commercial"
	}
	for _, m := range matchers {
		if slots := m.re.FindStringSubmatch(norm + " "); slots != nil && cleanSlots(slots[1:]) {
			return m.id
		}
	}
	return Unrecognised
}

func nonCommercial(full string) bool {
	full = strings.ReplaceAll(full, "commercial or non commercial", "")
	return strings.Contains(full, "non commercial") || strings.Contains(full, "noncommercial")
}

func cleanSlots(slots []string) bool {
	for _, s := range slots {
		if hasRestriction(s) {
			return false
		}
	}
	return true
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

func hasAnyPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
