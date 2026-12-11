package licensecheck

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const yearSpan = `\d{4}(?:\s*[-–]\s*(?:\d{4}|present))?`

var (
	noticeRe        = regexp.MustCompile(`(?i)^(copyright\s*(?:\(c\)|©)?|\(c\)|©)\s*((?:` + yearSpan + `)(?:\s*,\s*` + yearSpan + `)*)?\s*,?\s*(.*)$`)
	markerStartRe   = regexp.MustCompile(`(?i)^(?:copyright|\(c\)|©)`)
	reservedEnd     = regexp.MustCompile(`(?i)[\s.,;]*all rights reserved\.?$`)
	reservedOnly    = regexp.MustCompile(`(?i)^all rights reserved\.?$`)
	restrictionRe   = regexp.MustCompile(`\b(?:prohibit\w*|forbid\w*|restrict\w*|except\w*|evaluation|military|resale|noncommercial|non commercial|not for|may not|must not|only for|internal use|no(?: [a-z0-9]+){0,3} use)\b`)
	sentenceBreakRe = regexp.MustCompile(`[.;!?](?:\s+|$)`)
	shortRefusedRe  = regexp.MustCompile(`\b(?:gpl|agpl|lgpl|sspl|busl|gnu)(?:v|v?\d+)?\b`)
)

var holderAbbreviations = []string{"inc", "ltd", "co", "corp", "llc", "gmbh", "ag", "sa", "s.a", "bv", "b.v", "nv", "n.v", "jr", "sr", "st", "pty", "plc", "l.l.c", "ab", "oy", "srl", "kg", "al"}

var bodyWordsAfterMarker = []string{"notice", "notices", "holder", "holders", "owner", "owners", "and", "law", "laws", "interest", "statement", "license", "licence", "protection", "act", "of", "in"}

func plainCopyright(line string) bool {
	s := strings.TrimSpace(line)
	if !noticeRe.MatchString(withoutLeadingWord(s)) || hasRestriction(s) {
		return false
	}
	for _, sentence := range splitSentences(s) {
		if !reservedOnly.MatchString(sentence) && !plainSentence(sentence) {
			return false
		}
	}
	return true
}

func withoutLeadingWord(s string) string {
	if markerStartRe.MatchString(s) {
		return s
	}
	word, rest, ok := strings.Cut(s, " ")
	first, _ := utf8.DecodeRuneInString(word)
	if !ok || !unicode.IsUpper(first) || !strings.ContainsFunc(word, unicode.IsLetter) || strings.ContainsAny(word, ".,;:") {
		return s
	}
	return strings.TrimLeft(rest, " ")
}

func hasRestriction(s string) bool {
	words := " " + strings.TrimSpace(nonWordRe.ReplaceAllString(strings.ToLower(s), " ")) + " "
	for _, f := range refusedFamilies {
		if strings.Contains(words, " "+f.phrase+" ") {
			return true
		}
	}
	return restrictionRe.MatchString(words) || shortRefusedRe.MatchString(words)
}

func splitSentences(s string) []string {
	var out []string
	start := 0
	for _, loc := range sentenceBreakRe.FindAllStringIndex(s, -1) {
		if s[loc[0]] == '.' && endsWithAbbreviation(s[start:loc[0]]) {
			continue
		}
		out = append(out, strings.TrimSpace(s[start:loc[0]+1]))
		start = loc[1]
	}
	if rest := strings.TrimSpace(s[start:]); rest != "" {
		out = append(out, rest)
	}
	return out
}

func endsWithAbbreviation(s string) bool {
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return false
	}
	last := strings.Trim(fields[len(fields)-1], "(),\"'")
	return utf8.RuneCountInString(last) == 1 || slices.Contains(holderAbbreviations, strings.ToLower(last))
}

func plainSentence(sentence string) bool {
	m := noticeRe.FindStringSubmatch(withoutLeadingWord(strings.TrimRight(sentence, " .")))
	if m == nil {
		return false
	}
	marker, years := strings.ToLower(m[1]), m[2]
	holder := strings.TrimRight(reservedEnd.ReplaceAllString(m[3], ""), " .,")
	if !strings.ContainsFunc(holder, unicode.IsLetter) {
		return false
	}
	bare := !strings.HasPrefix(marker, "copyright")
	symbol := strings.ContainsAny(marker, "©(")
	if bare && years == "" {
		return false
	}
	first := strings.ToLower(strings.Trim(strings.SplitN(holder, " ", 2)[0], ",.;:"))
	return symbol || years != "" || !slices.Contains(bodyWordsAfterMarker, first)
}
