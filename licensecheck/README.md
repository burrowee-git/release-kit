# licensecheck

A license gate for release cuts. It reads what actually ships, classifies each
license by its text, judges it against a policy, fails closed on anything it
cannot find or recognise, and writes the `THIRD_PARTY_NOTICES` text.

No third-party dependencies; standard library only.

## API

```go
mods, err := licensecheck.ReadBinary(binPath, goModCache)    // debug/buildinfo deps, main module excluded
web, err := licensecheck.ReadLockfile("web/package-lock.json") // npm v2/v3, production packages only
pol, err := licensecheck.LoadPolicy("license-policy.txt")      // or ParsePolicy(io.Reader)

r := licensecheck.Scan(append(mods, web...), pol)              // dedups by path@version, sorts
if err := r.Err(); err != nil { /* stop the cut */ }
os.WriteFile(filepath.Join(kit, "THIRD_PARTY_NOTICES"), []byte(r.Notices), 0o644)
```

| Name | Meaning |
|---|---|
| `Module{Path, Version, Dir}` | one dependency; `Dir` is where its license files are read |
| `ReadBinary(bin, modCache)` | `Dir` = `<modCache>/<escaped path>@<escaped version>` (the `go env GOMODCACHE` layout, `!` before upper case). A `replace` to a version uses the replacement's path and version; a `replace` to a local directory has no `Dir`, so it fails closed as `no-license` |
| `ReadLockfile(path)` | every `packages` entry except the root and `"dev": true`; `Dir` = `<lockfile dir>/<key>` (a `link` entry: `<lockfile dir>/<resolved>`). A v1 lockfile, with no `packages` map, is an error. `devOptional` packages are kept: fail closed |
| `Scan(mods, policy) Report` | `Report{Findings []Finding, Notices string}`; zero modules is a `no-modules` finding |
| `Report.Err()` | nil when no findings, else one error naming every finding |
| `Finding{Module, Version, License, Rule}` | `Error()` is `<module>@<version>: license <license>: <rule>` |
| `Classify(text) string` | the license id of one license text |
| `Allowed` | the license ids that pass with no ruling |

### License ids and rules

| Id | Rule when no ruling covers it |
|---|---|
| `MIT` `MIT-0` `BSD-2-Clause` `BSD-3-Clause` `ISC` `Apache-2.0` `0BSD` `Zlib` `Unlicense` | allowed |
| `MPL-2.0` | `ruling-required` |
| `unrecognised` (any text that is not exactly a known one) | `unrecognised` |
| `none` (no license file, or the directory is missing) | `no-license` |
| `GPL` `LGPL` `AGPL` `SSPL` `BUSL` `Commons-Clause` `Non-Commercial` | `refused`, never ruled |

`CC0-1.0` is in `Allowed` but has no template yet, so a CC0 text classifies
`unrecognised` and needs a ruling until one is added.

**Classification is by text, not by a declared field.** Files whose names begin
`LICENSE`, `LICENCE`, `COPYING` or `UNLICENSE` are read; `NOTICE*` files go into the
notices. Copyright lines (`Copyright <year|(c)|©>…`, `(c) <year>`), `All rights
reserved` and a leading title line are set aside, list markers are dropped, and
the rest is compared word for word with the canonical text in `templates/`. A
holder's name may vary only where the template has `<<>>`. An added, removed or
changed word makes the text `unrecognised`. An Apache-2.0 text may carry the
standard appendix after `END OF TERMS AND CONDITIONS`. **Every** license file of a
module must pass. A refused one wins over any other finding.

## Policy file

The allowed and refused sets are fixed in the package. The policy file in each
release repo holds only operator rulings, one per line:

```
# license-policy.txt
ruling <module> <versions> <license> <ref>
ruling github.com/hashicorp/go-version >=v1.7.0,<v2.0.0 MPL-2.0 operator-2026-12-05-go-version
ruling example.com/bare =v0.3.0 none operator-2026-12-06-bare
```

- `<license>` is one of `MPL-2.0`, `unrecognised` or `none`. A ruling for an
  allowed or a refused license is a parse error.
- `<versions>` is comma-separated constraints, all of which must hold: `>=`, `>`,
  `<=`, `<`, `=` followed by a version (`v` optional, so npm versions work).
  Prereleases sort before their release.
- `<ref>` is one token naming the operator's ruling. It is printed as
  `Ruling: <ref>` in that module's notices entry.
- `#` lines and blank lines are ignored. Anything else is an error.

A ruling allows only its module, only inside its range and only for the license it
names. An MPL ruling does not cover an unrecognised text.

## Notices

`Report.Notices` is the whole `THIRD_PARTY_NOTICES` file. It has a header, then one
entry per module, sorted by `path@version`:

```
================================================================================
<module> <version>
License: <id>[ AND <id>…]
<the first copyright line of the license text, else of the NOTICE>
Ruling: <ref>              (only when a ruling allowed it)

--- <license file name> ---
<full license text>

--- NOTICE ---
<NOTICE text, when the module has one>
```

The notices list every scanned module, findings included, so write the file only
when `Err()` is nil.

## Tests

`*_test.go` with committed fixtures under `testdata/`. The binary fixtures are
built during the test: a `file://` module proxy is generated from committed text
and `go build` runs offline against it, so no opaque binary is committed. Run by
`ci/run-tests.sh` on the CI machine, never `go test` on the workstation.
