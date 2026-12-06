package licensecheck

import (
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

func ReadBinary(bin, modCache string) ([]Module, error) {
	if modCache == "" {
		return nil, errors.New("licensecheck: module cache path is empty")
	}
	info, err := buildinfo.ReadFile(bin)
	if err != nil {
		return nil, fmt.Errorf("licensecheck: %s: %w", bin, err)
	}
	var mods []Module
	for _, d := range info.Deps {
		src := d
		if d.Replace != nil {
			src = d.Replace
		}
		if isFilesystemPath(src.Path) {
			mods = append(mods, Module{Path: d.Path})
			continue
		}
		dir := filepath.Join(modCache, escapeModPath(src.Path)+"@"+escapeModPath(src.Version))
		m := Module{Path: d.Path, Version: src.Version, Dir: dir}
		if d.Replace != nil {
			m.Replacement = src.Path
		}
		mods = append(mods, m)
	}
	return mods, nil
}

const GoStd = "std"

func ReadGoStd(bin, goroot string) (Module, error) {
	if goroot == "" {
		return Module{}, errors.New("licensecheck: GOROOT is empty")
	}
	info, err := buildinfo.ReadFile(bin)
	if err != nil {
		return Module{}, fmt.Errorf("licensecheck: %s: %w", bin, err)
	}
	return Module{Path: GoStd, Version: info.GoVersion, Dir: goroot}, nil
}

func isFilesystemPath(p string) bool {
	return filepath.IsAbs(p) || p == "." || p == ".." || hasAnyPrefix(p, "./", "../", `.\`, `..\`)
}

func escapeModPath(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsUpper(r) {
			b.WriteByte('!')
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return filepath.FromSlash(b.String())
}

type lockfile struct {
	LockfileVersion int                    `json:"lockfileVersion"`
	Packages        map[string]lockPackage `json:"packages"`
}

type lockPackage struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Dev      bool   `json:"dev"`
	Link     bool   `json:"link"`
	Resolved string `json:"resolved"`
}

func packageName(key, declared string) string {
	segs := strings.Split(key, "/")
	for j := len(segs) - 1; j >= 0; j-- {
		if segs[j] == "node_modules" {
			return strings.Join(segs[j+1:], "/")
		}
	}
	if declared != "" {
		return declared
	}
	return key
}

func ReadLockfile(path string) ([]Module, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("licensecheck: %w", err)
	}
	var lf lockfile
	if err := json.Unmarshal(b, &lf); err != nil {
		return nil, fmt.Errorf("licensecheck: %s: %w", path, err)
	}
	if lf.LockfileVersion < 2 || lf.Packages == nil {
		return nil, fmt.Errorf("licensecheck: %s: lockfileVersion %d has no packages map; want 2 or 3", path, lf.LockfileVersion)
	}
	root := filepath.Dir(path)
	var mods []Module
	for _, key := range slices.Sorted(maps.Keys(lf.Packages)) {
		pkg := lf.Packages[key]
		if key == "" || pkg.Dev {
			continue
		}
		if _, scanned := lf.Packages[pkg.Resolved]; pkg.Link && scanned {
			continue
		}
		name := packageName(key, pkg.Name)
		dir := filepath.Join(root, filepath.FromSlash(key))
		if pkg.Link {
			dir = filepath.Join(root, filepath.FromSlash(pkg.Resolved))
		}
		mods = append(mods, Module{Path: name, Version: pkg.Version, Dir: dir})
	}
	return mods, nil
}
