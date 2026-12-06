package licensecheck

import "testing"

func TestBareAndDottedVersionMarksKeepTheLine(t *testing.T) {
	for _, name := range []string{"GPLv.3", "GPLv", "AGPLv.3", "LGPLv", "GPL v3", "GPLv3.0"} {
		line := "Copyright 2020 Foo, " + name
		for _, got := range classifyAboveAndBelowMIT(t, line) {
			if got == "MIT" {
				t.Errorf("Classify with %q = MIT, want a finding", line)
			}
		}
	}
}

func TestHolderWordsRunningOnPastAVersionMarkStillPass(t *testing.T) {
	for _, line := range []string{
		"Copyright 2020 GPLabs Inc.",
		"Copyright 2020 Gnutella Partners",
		"Copyright 2020 Busline Ltd",
		"Copyright 2020 Gplvision Ltd",
	} {
		for _, got := range classifyAboveAndBelowMIT(t, line) {
			if got != "MIT" {
				t.Errorf("Classify with %q = %q, want MIT", line, got)
			}
		}
	}
}
