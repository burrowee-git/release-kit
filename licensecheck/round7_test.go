package licensecheck

import "testing"

func TestVersionedShortRefusedNamesKeepTheLine(t *testing.T) {
	for _, name := range []string{
		"GPLv3", "GPLv2+", "GPL3", "GPL 3", "gpl_v2", "AGPLv3", "AGPL-3.0+",
		"LGPLv2.1", "LGPL-2.1-only", "GPL-3.0-or-later", "SSPLv1", "BUSL-1.1", "BUSL",
	} {
		line := "Copyright 2020 Foo, " + name
		for _, got := range classifyAboveAndBelowMIT(t, line) {
			if got == "MIT" {
				t.Errorf("Classify with %q = MIT, want a finding", line)
			}
		}
	}
}

func TestHoldersThatOnlyStartWithShortNamesStillPass(t *testing.T) {
	for _, line := range []string{
		"Copyright 2020 GPLabs Inc.",
		"Copyright 2020 Gnutella Partners",
		"Copyright 2020 Busline Ltd",
	} {
		for _, got := range classifyAboveAndBelowMIT(t, line) {
			if got != "MIT" {
				t.Errorf("Classify with %q = %q, want MIT", line, got)
			}
		}
	}
}
