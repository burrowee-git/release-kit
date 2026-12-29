package licensecheck

import (
	"strings"
	"testing"
)

const expatTitle = "MIT License (Expat)\n"

func expatText(t *testing.T, title string) string {
	t.Helper()
	text := realText(t, "go-isatty/LICENSE")
	if strings.Count(text, expatTitle) != 1 {
		t.Fatalf("go-isatty/LICENSE does not hold the line %q once", expatTitle)
	}
	return strings.Replace(text, expatTitle, title, 1)
}

func TestTheRealExpatTitledFileIsMIT(t *testing.T) {
	if got := Classify(expatText(t, expatTitle)); got != "MIT" {
		t.Errorf("Classify(go-isatty) = %q, want MIT", got)
	}
	if r := Scan([]Module{realModule("go-isatty")}, Policy{}); len(r.Findings) != 0 {
		t.Errorf("go-isatty: findings = %v", r.Findings)
	}
}

func TestTheExpatTitleReadsAsTheTextUnderIt(t *testing.T) {
	for _, c := range []struct{ name, under, want string }{
		{"gpl", readFixture(t, "GPL-3.0"), "GPL"},
		{"mit with a restriction", expatText(t, "") + "\nYou may not sell this software.\n", Unrecognised},
		{"nothing", "", NoLicense},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := Classify(c.under); got != c.want {
				t.Errorf("without the title: Classify = %q, want %q", got, c.want)
			}
			if got := Classify(expatTitle + "\n" + c.under); got != c.want {
				t.Errorf("under the title: Classify = %q, want %q", got, c.want)
			}
		})
	}
}

func TestTheExpatTitleIsAWholeLineAtTheTop(t *testing.T) {
	const second = "The above copyright notice"
	bare := expatText(t, "")
	if got := Classify(bare); got != "MIT" {
		t.Fatalf("Classify(go-isatty without its title) = %q, want MIT", got)
	}
	if strings.Count(bare, second) != 1 {
		t.Fatalf("go-isatty/LICENSE does not hold %q once", second)
	}
	for _, c := range []struct{ name, text string }{
		{"in the middle", strings.Replace(bare, second, expatTitle+"\n"+second, 1)},
		{"only the first words", expatText(t, "MIT License (Expat) with exceptions\n")},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := Classify(c.text); got != Unrecognised {
				t.Errorf("Classify = %q, want %q", got, Unrecognised)
			}
		})
	}
}
