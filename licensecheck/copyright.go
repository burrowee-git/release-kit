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
	noticeHeadRe = regexp.MustCompile(`(?i)^(?:copyright\s*(?:\(c\)|©)?|\(c\)|©)\s*` + yearSpan + `(?:\s*,\s*` + yearSpan + `)*\s*,?\s+`)
	reservedEnd  = regexp.MustCompile(`(?i)[\s.,;]*all rights reserved\.?$`)
)

var holderConnectors = []string{"and", "&", "the", "of", "its", "affiliates", "contributors", "authors", "de", "der", "van", "von", "du", "la", "le", "da", "di", "y", "et", "al"}

var holderAbbreviations = []string{"inc", "ltd", "co", "corp", "llc", "gmbh", "ag", "sa", "s.a", "bv", "b.v", "nv", "n.v", "jr", "sr", "st", "pty", "plc", "l.l.c", "ab", "oy", "srl", "kg", "al"}

func plainCopyright(line string) bool {
	s := strings.TrimSpace(line)
	head := noticeHeadRe.FindString(s)
	if head == "" {
		return false
	}
	holder := strings.TrimRight(reservedEnd.ReplaceAllString(s[len(head):], ""), " .,")
	tokens := strings.Fields(holder)
	if len(tokens) == 0 {
		return false
	}
	for i, tok := range tokens {
		if isContact(tok) {
			continue
		}
		word := strings.TrimSuffix(strings.TrimRight(tok, ","), ".")
		endsSentence := strings.HasSuffix(strings.TrimRight(tok, ","), ".") && i < len(tokens)-1
		if endsSentence && !isAbbreviation(word) {
			return false
		}
		if !isHolderWord(word) || strings.ContainsAny(word, ";:!?") {
			return false
		}
	}
	return true
}

func isContact(tok string) bool {
	return strings.HasPrefix(tok, "<") || strings.HasPrefix(tok, "(http") || strings.HasPrefix(tok, "http")
}

func isAbbreviation(word string) bool {
	if utf8.RuneCountInString(word) == 1 {
		return true
	}
	return slices.Contains(holderAbbreviations, strings.ToLower(word))
}

func isHolderWord(word string) bool {
	if word == "" {
		return false
	}
	first, _ := utf8.DecodeRuneInString(word)
	return unicode.IsUpper(first) || unicode.IsDigit(first) || slices.Contains(holderConnectors, strings.ToLower(word))
}
