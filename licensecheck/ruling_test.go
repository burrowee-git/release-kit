package licensecheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRealNoticeLinesClassifyAsTheirLicense(t *testing.T) {
	index, err := os.ReadFile(filepath.Join("testdata", "real", "index.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSpace(string(index)), "\n")
	if len(rows) != 44 {
		t.Fatalf("index has %d rows, want 44", len(rows))
	}
	for _, row := range rows {
		f := strings.Split(row, "\t")
		body, err := os.ReadFile(filepath.Join("testdata", "real", f[0]))
		if err != nil {
			t.Fatal(err)
		}
		if got := Classify(string(body)); got != f[2] {
			t.Errorf("%s: Classify = %q, want %q", f[1], got, f[2])
		}
	}
}

func TestRestrictionProbesFromEveryRoundStayFindings(t *testing.T) {
	for _, line := range []string{
		"Copyright 2020 Foo. Licensed under the GNU General Public License v3, not MIT.",
		"Copyright 2020 Foo, licensed for internal evaluation only.",
		"Copyright (c) 2020 Foo. Use is permitted on Tuesdays.",
		"Copyright 2020 Foo. Resale prohibited.",
		"Copyright (c) 2020 Foo. Military applications forbidden.",
		"Copyright 2020 Foo Inc. No Military Use",
		"Copyright 2020 Foo, not for resale",
		"Copyright 2020 Foo Corp, for internal evaluation",
		"Copyright 2020 Foo Not For Resale",
		"Copyright 2020 J. Resale Prohibited",
		"Copyright 2020 Foo Corp may not be resold",
		"Copyright 2020 Foo, for non-commercial use",
		"Copyright 2020 Foo, noncommercial",
		"Copyright 2020 Foo, use restricted to members",
		"Copyright 2020 Foo, all uses except hosting",
		"Copyright 2020 Foo, only for students",
		"Copyright 2020 Foo, you must not sell it",
		"Copyright 2020 Foo, internal use",
		"Copyright 2020 Foo, no commercial use",
		"Copyright 2020 Foo http://x.example/terms No Resale",
	} {
		for _, text := range []string{line + "\n\n" + mitBody(t), mitBody(t) + "\n" + line + "\n"} {
			if got := Classify(text); got == "MIT" {
				t.Errorf("Classify with %q = MIT, want a finding", line)
			}
		}
	}
}

func TestEverySentenceOfANoticeLineNeedsAMarker(t *testing.T) {
	for line, want := range map[string]string{
		"Copyright (c) 2009, The Go Authors. Extensions copyright (c) 2011, Miek Gieben.": "MIT",
		"Portions Copyright (C) 2001 Bar Ltd. Copyright 2002 Baz":                          "MIT",
		"Copyright (c) Microsoft Corporation. All rights reserved.":                        "MIT",
		"Copyright 2002 Baz. Evaluation build":                                             Unrecognised,
		"Copyright 2002 Baz; see below":                                                    Unrecognised,
		"Copyright 2002 Baz. Extensions by Qux.":                                           Unrecognised,
	} {
		if got := Classify(line + "\n\n" + mitBody(t)); got != want {
			t.Errorf("Classify(%q + MIT) = %q, want %q", line, got, want)
		}
	}
}

func TestPlainNoticeShapeFromTheRuling(t *testing.T) {
	for _, line := range []string{
		"Copyright (c) Microsoft Corporation.",
		"Copyright (c) Doug Clark",
		"Copyright © fsnotify Authors. All rights reserved.",
		"Copyright (c) 2016-2017 xtaci",
		"Copyright (c) 2016 the quic-go authors & Google, Inc.",
		"Copyright (c) 2021 golang-jwt maintainers",
		"Copyright (c) 2022 urfave/cli maintainers",
		"Copyright (c) 2009, 2010, 2013-2016 by the Brotli Authors.",
		"Copyright (C) 2013-2018 by Maxim Bublis <b@codemonkey.ru>",
		"Copyright (c) 2016 Felix Geisendörfer (felix@debuggable.com)",
		"Copyright (c) 2013, Georg Reinke (<guelfey at gmail dot com>), Google",
		"Copyright (c) 2017 Christopher \"Chief\" Najewicz",
		"Extensions copyright (c) 2011, Miek Gieben.",
	} {
		if got := Classify(line + "\n\n" + mitBody(t)); got != "MIT" {
			t.Errorf("Classify(%q + MIT) = %q, want MIT", line, got)
		}
	}
}

func TestAHolderlessNoticeStaysRefused(t *testing.T) {
	if got := Classify("Copyright (c) 2014\n\n" + mitBody(t)); got != Unrecognised {
		t.Errorf("Classify(holder-less notice + MIT) = %q, want %q", got, Unrecognised)
	}
}

func TestBodyLinesThatStartWithCopyrightAreStillCompared(t *testing.T) {
	bsd := readFixture(t, "BSD-3-Clause")
	altered := strings.Replace(bsd, "copyright notice, this list of conditions and the following disclaimer\nin the documentation",
		"copyright notice, this list of conditions and no disclaimer\nin the documentation", 1)
	if altered == bsd {
		t.Fatal("fixture wording changed; the probe no longer alters a copyright-led body line")
	}
	if got := Classify(altered); got != Unrecognised {
		t.Errorf("Classify(BSD with a copyright-led body line altered) = %q, want %q", got, Unrecognised)
	}
}
