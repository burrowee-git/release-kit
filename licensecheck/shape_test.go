package licensecheck

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestClassifyKeepsAnyCopyrightLineWithASecondSentence(t *testing.T) {
	for _, line := range []string{
		"Copyright 2020 Foo. Resale prohibited.",
		"Copyright (c) 2020 Foo. Military applications forbidden.",
		"Copyright 2020 Foo, resale prohibited",
		"Copyright 2020 Foo Corp; may not be resold.",
		"© 2021 Foo. Evaluation copy.",
		"Copyright 2020 Foo. Resale Prohibited.",
		"Copyright 2020 Foo Inc. No Military Use",
	} {
		if got := Classify(line + "\n\n" + mitBody(t)); got != Unrecognised {
			t.Errorf("Classify(%q + MIT) = %q, want %q", line, got, Unrecognised)
		}
		if got := Classify(mitBody(t) + "\n" + line + "\n"); got != Unrecognised {
			t.Errorf("Classify(MIT + %q) = %q, want %q", line, got, Unrecognised)
		}
	}
}

func TestClassifySetsAsideEveryPlainNoticeShape(t *testing.T) {
	for _, line := range []string{
		"Copyright 2020 Foo",
		"Copyright 2020 Foo.",
		"Copyright (c) 2012-2020 Mat Ryer, Tyler Bunnell and contributors.",
		"Copyright 2009 The Go Authors. All rights reserved.",
		"Copyright 2009 The Go Authors, All Rights Reserved",
		"Copyright © 2021, 2022 Example Corp <legal@example.com>",
		"Copyright (C) 2007 Free Software Foundation, Inc. <https://fsf.org/>",
		"Copyright (c) 2015, Dave Cheney <dave@cheney.net>",
		"Copyright 2014 HashiCorp, Inc.",
		"Copyright 2015-present Facebook, Inc. and its affiliates",
		"Copyright (c) 2018 – 2023 J. R. R. Tolkien",
		"(c) 2019 Acme Ltd.",
		"Copyright 2016, 2018-2020 Foo Bar and Baz Qux. All rights reserved",
		"Copyright 2020 Foo (https://foo.example)",
	} {
		if got := Classify(line + "\n\n" + mitBody(t)); got != "MIT" {
			t.Errorf("Classify(%q + MIT) = %q, want MIT", line, got)
		}
	}
}

func TestClassifyAcceptsAFilledApacheAppendixCopyright(t *testing.T) {
	text := strings.Replace(readFixture(t, "Apache-2.0"), "Copyright [yyyy] [name of copyright owner]", "Copyright 2015 Google Inc.", 1)
	if got := Classify(text); got != "Apache-2.0" {
		t.Errorf("Classify(Apache with filled appendix) = %q, want Apache-2.0", got)
	}
}

func TestClassifyRejectsAFilledApacheAppendixWithTerms(t *testing.T) {
	text := strings.Replace(readFixture(t, "Apache-2.0"), "Copyright [yyyy] [name of copyright owner]", "Copyright 2015 Google Inc. Resale prohibited.", 1)
	if got := Classify(text); got != Unrecognised {
		t.Errorf("Classify(Apache with filled appendix + terms) = %q, want %q", got, Unrecognised)
	}
}

func TestLockfileLinkToAScannedEntryIsListedOnce(t *testing.T) {
	mods, err := ReadLockfile(filepath.Join("testdata", "lock-workspace", "package-lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	for _, m := range mods {
		count[m.Path]++
		if m.Path == "@acme/lib-core" && m.Version != "1.0.0" {
			t.Errorf("@acme/lib-core listed with version %q", m.Version)
		}
	}
	if count["@acme/lib-core"] != 1 {
		t.Errorf("@acme/lib-core listed %d times", count["@acme/lib-core"])
	}
	if !slices.ContainsFunc(mods, func(m Module) bool {
		return m.Path == "ext" && m.Dir == filepath.Join("testdata", "outside", "ext")
	}) {
		t.Errorf("link to a path outside the lockfile is not listed: %+v", mods)
	}
}
