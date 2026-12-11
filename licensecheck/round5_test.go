package licensecheck

import "testing"

func classifyAboveAndBelowMIT(t *testing.T, line string) []string {
	t.Helper()
	return []string{
		Classify(line + "\n\n" + mitBody(t)),
		Classify(mitBody(t) + "\n" + line + "\n"),
	}
}

func TestExclamationAndQuestionMarksEndASentence(t *testing.T) {
	for _, line := range []string{
		"Copyright 2020 Foo! Use is permitted on Tuesdays.",
		"Copyright 2020 Foo? Use is permitted on Tuesdays.",
		"Copyright (c) 2020 Foo! Use is permitted on Tuesdays!",
		"Copyright (c) 2020 Foo? Use is permitted on Tuesdays?",
	} {
		for _, got := range classifyAboveAndBelowMIT(t, line) {
			if got != Unrecognised {
				t.Errorf("Classify with %q = %q, want %q", line, got, Unrecognised)
			}
		}
	}
}

func TestPlainNoticesStillPassWithTheWiderSplit(t *testing.T) {
	for _, line := range []string{
		"Copyright 2020 Foo!",
		"Copyright (c) 2009, The Go Authors. Extensions copyright (c) 2011, Miek Gieben!",
	} {
		for _, got := range classifyAboveAndBelowMIT(t, line) {
			if got != "MIT" {
				t.Errorf("Classify with %q = %q, want MIT", line, got)
			}
		}
	}
}

func TestShortRefusedLicenseNamesKeepTheLine(t *testing.T) {
	for _, line := range []string{
		"Copyright 2020 Foo, GPL",
		"Copyright 2020 Foo, gplv3 aside, AGPL",
		"Copyright 2020 Foo, LGPL",
		"Copyright 2020 Foo, sspl",
		"Copyright 2020 Foo, GNU",
		"Copyright 2020 Foo, Commons Clause",
		"Copyright 2020 Foo, commons-clause",
		"Copyright 2020 Foo (gpl)",
	} {
		for _, got := range classifyAboveAndBelowMIT(t, line) {
			if got == "MIT" {
				t.Errorf("Classify with %q = MIT, want a finding", line)
			}
		}
	}
}

func TestHoldersThatOnlyContainShortNamesStillPass(t *testing.T) {
	for _, line := range []string{
		"Copyright 2020 GPLabs Inc.",
		"Copyright (c) 2020 Gnutella Partners",
		"Copyright 2020 Sspleen, Agplex and Lgplus",
		"Copyright 2020 Commonsclauses Ltd.",
	} {
		for _, got := range classifyAboveAndBelowMIT(t, line) {
			if got != "MIT" {
				t.Errorf("Classify with %q = %q, want MIT", line, got)
			}
		}
	}
}
