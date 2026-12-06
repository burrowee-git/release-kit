package licensecheck

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

var noticeFilePrefixes = []string{"LICENSE-3RD-PARTY"}

var noticeFileNames = []string{"LICENSE-LOGO"}

func isNoticeFile(upper string) bool {
	if hasAnyPrefix(upper, noticeFilePrefixes...) {
		return true
	}
	for _, name := range noticeFileNames {
		if upper == name {
			return true
		}
	}
	return false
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
		switch {
		case err != nil:
			files = append(files, licenseFile{name: e.Name(), id: Unrecognised})
		case isLicense && isNoticeFile(upper):
			if id := noticeVerdict(string(b)); id != "" {
				files = append(files, licenseFile{name: e.Name(), text: string(b), id: id})
				continue
			}
			notice = append(notice, "--- "+e.Name()+" ---\n"+string(b))
		case isLicense:
			files = append(files, classifyFile(e.Name(), string(b))...)
		default:
			notice = append(notice, string(b))
		}
	}
	return files, strings.Join(notice, "\n")
}

func classifyFile(name, text string) []licenseFile {
	whole := licenseFile{name: name, text: text, id: Classify(text)}
	parts := sections(text)
	if whole.id != Unrecognised || len(parts) < 2 {
		return []licenseFile{whole}
	}
	out := make([]licenseFile, 0, len(parts))
	for i, part := range parts {
		out = append(out, licenseFile{
			name: name + " (section " + strconv.Itoa(i+1) + ")",
			text: part,
			id:   Classify(filesLineRe.ReplaceAllString(part, "")),
		})
	}
	return out
}

func sections(text string) []string {
	var out []string
	for _, part := range sectionRe.Split(text, -1) {
		if strings.TrimSpace(filesLineRe.ReplaceAllString(part, "")) != "" {
			out = append(out, strings.Trim(part, "\n"))
		}
	}
	return out
}

func noticeVerdict(text string) string {
	full := " " + normalize(visible(text), true) + " "
	for _, f := range refusedFamilies {
		if strings.Contains(full, " "+f.phrase+" ") {
			return f.id
		}
	}
	if short := shortRefusedRe.FindString(full); short != "" {
		if id := strings.ToUpper(strings.TrimRight(short, "v0123456789")); id != "GNU" {
			return id
		}
		return "GPL"
	}
	if strings.Contains(full, " non commercial ") || strings.Contains(full, " noncommercial ") {
		return "Non-Commercial"
	}
	return ""
}
