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

std, err := licensecheck.ReadGoStd(binPath, goroot)           // the Go standard library, as module std

r := licensecheck.Scan(append(append(mods, web...), std), pol) // dedups by path@version, sorts
if err := r.Err(); err != nil { /* stop the cut */ }
os.WriteFile(filepath.Join(kit, "THIRD_PARTY_NOTICES"), []byte(r.Notices), 0o644)
```

| Name | Meaning |
|---|---|
| `Module{Path, Version, Dir, Replacement}` | one dependency; `Dir` is where its license files are read; `Replacement` is the module path a `replace` points it at (empty when there is no versioned `replace`) |
| `ReadBinary(bin, modCache)` | `Dir` = `<modCache>/<escaped path>@<escaped version>` (the `go env GOMODCACHE` layout, `!` before upper case). A `replace` to a version keeps the required `Path`, and takes the replacement's version, `Dir` and path (as `Replacement`); a `replace` to a filesystem path (`/…`, `./…`, `../…`, which buildinfo reports as version `(devel)`) has no `Dir` and an empty `Version`, so it fails closed as `no-license` |
| `ReadLockfile(path)` | every `packages` entry except the root and `"dev": true`; `Dir` = `<lockfile dir>/<key>` (a `link` entry whose `resolved` is itself a `packages` key is skipped, since that entry is scanned; any other `link`: `<lockfile dir>/<resolved>`, with no version). The name is the path after the last `node_modules` segment (`@scope/name` kept whole); a workspace or `file:` key with no `node_modules` segment takes the entry's `name`, else the key itself. A v1 lockfile, with no `packages` map, is an error. `devOptional` packages are kept: fail closed |
| `ReadGoStd(bin, goroot)` | `Module{Path: "std", Version: <the binary's Go version>, Dir: goroot}` (`GoStd` is `"std"`). Scanned like any module, so `$GOROOT/LICENSE` is judged (BSD-3-Clause) and the Go standard library gets its own notices entry. An empty `goroot` is an error |
| `Scan(mods, policy) Report` | `Report{Findings []Finding, Notices string}`; zero modules is a `no-modules` finding; a first-party module (see the policy file) is skipped: no finding and no notices entry |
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
notices. Before any matching, every default-ignorable character is removed:
Unicode category `Cf` (zero-width space, joiner and non-joiner, word joiner,
byte-order mark, soft hyphen, tag characters…), the variation selectors
(`U+FE00`–`FE0F`, `U+E0100`–`E01EF`, the Mongolian ones) and the other
default-ignorable code points (combining grapheme joiner, Hangul fillers…). So
`G​PL`, `G͏PL` and `GㅤPL` all read as `GPL`.

**Notice files.** The set is closed: a file named `LICENSE-3RD-PARTY*` or exactly
`LICENSE-LOGO` is a notice file, not a license. It goes into the module's notices
under its own name and is scanned only for the refused vocabulary: the
refused-family names, the short names of rule 3 below, `non-commercial` and
`noncommercial`. A hit refuses the module. Any other extra file (`LICENSE-GO`,
`LICENSE-EXTRA`, `COPYING-3RD-PARTY`…) is a license and is classified, failing
closed.

**Sectioned files.** A license file that is `unrecognised` as a whole, and is cut by
lines of three or more dashes into two or more sections, is judged section by
section. A `Files:` line whose value is only a list of path patterns (`Files: gzhttp/*`,
`Files: a/* b/c.go`: tokens of letters, digits and `_ . / * { } -`, each holding a `/`
or a `*`) is set aside for the match;
any other `Files:` line (`Files: b/* not for commercial use`) stays in its section
and so fails closed. Each
section is one license entry (`LICENSE (section 2)`), so the module passes only
when every section is allowed.

The refused-family and non-commercial checks read the whole text,
copyright lines included. For the template match, a copyright line is set aside
for the notices only when every check below passes. A line that fails any check
stays in the text, so the template match fails and the license is `unrecognised`,
wherever in the file the line sits.

1. **Sentences.** The line is split into sentences at `.`, `;`, `!` or `?` followed by
   a space or the end of the line, but a `.` does not split after
   an initial (`J.`) or a company abbreviation (`Inc.`, `Ltd.`, `Corp.`…). Every
   sentence must be a notice or `All rights reserved`. `Copyright 2020 Foo.
   Resale prohibited.` and `Copyright 2020 Foo! Use is permitted on Tuesdays.`
   fail. `Copyright (c) 2009, The Go Authors. Extensions
   copyright (c) 2011, Miek Gieben.` passes.
2. **Notice shape.** A notice sentence is one optional capitalised leading word
   (`Extensions`, `Portions`), then a marker (`Copyright`, `Copyright (c)`,
   `Copyright ©`, `(c)` or `©`), then optional years (`2020`, `2012-2020`,
   `2015-present`, `2009, 2010, 2013-2016`), then a holder, then optionally `All
   rights reserved`. The holder is free text in any case (`xtaci`, `the quic-go
   authors & Google, Inc.`, `Felix Geisendörfer (felix@debuggable.com)`,
   `<…>`). It must hold a letter, so `Copyright (c) 2014` with no holder fails. A
   bare `(c)` or `©` needs years, so a list item such as `(c) You must retain`
   stays in the text. A body line led by `copyright` (`copyright notice, this
   list of conditions…`, `copyright holders…`) also stays in the text.
3. **Restrictions.** A line that passes the shape still stays in the text when it
   holds, in any case and as a phrase, a refused-family name, a refused license's
   short name (`GPL`, `AGPL`, `LGPL`, `SSPL`, `BUSL`, `GNU`, `Commons Clause`)
   in any version or suffix spelling: the name alone or followed, directly or
   after `-`, `_` or a space, by `v`, digits, dots, `+`, `-only` or `-or-later`
   (`GPLv3`, `GPL 3`, `gpl_v2`, `AGPL-3.0+`, `LGPL-2.1-only`, `GPL-3.0-or-later`,
   `BUSL-1.1`). A word that goes on with more letters (`GPLabs`, `Gnutella`,
   `Busline`) is not one. Or it holds one of: `prohibit…`,
   `forbid…`, `restrict…`, `except…`, `evaluation`, `military`, `resale`,
   `non-commercial`, `noncommercial`, `not for`, `may not`, `must not`,
   `only for`, `internal use`, or `no … use` (up to three words between).
   `Copyright 2020 Foo Not For Resale` and `Copyright 2020 J. Resale Prohibited`
   fail.

**Accepted limit:** a restriction worded with none of those phrases is read as a
holder name. Per-module policy review at cut time is the backstop. The full line
always goes into `THIRD_PARTY_NOTICES`. An `All rights reserved` line and a
leading title line are also set aside. List markers are dropped, and the rest
is compared word for word with the canonical text in `templates/`. A holder's
name may vary only where the template has `<<>>` (up to 12 words), and a match is
refused when any `<<>>` span holds rule 3's restriction vocabulary or a refused
license's short name (`THE AUTHOR, NOT FOR RESALE,` or `the GPLv3 project`). The
`non-commercial` check runs before any template, so `noncommercial` anywhere in a
text means `Non-Commercial`; the one exception is the Unlicense's grant phrase
`commercial or non-commercial`, which is not a restriction. An added, removed or changed
word anywhere else makes the text `unrecognised`. An Apache-2.0 text may end with
the standard appendix (`templates/Apache-2.0.tail.txt`), matched word for word too,
so nothing may follow or alter it. Its `Copyright [yyyy] [name of copyright owner]`
placeholder may be left as is or filled with a plain notice. A template line
prefixed `?? ` is optional in this way (MIT's trailing
`<http://www.opensource.org/licenses/mit-license.php>` line). A template named
`<id>~<variant>.txt` is a second accepted wording of `<id>`: `ISC~openbsd` (the
older `modify, and distribute`) and `BSD-3-Clause~authors` (`Neither the names of
the authors nor the names of the contributors`). **Every** license file of a
module must pass. A refused one wins over any other finding.

## Policy file

The allowed and refused sets are fixed in the package. The policy file in each
release repo holds the brand's first-party prefixes and the operator rulings, one per line:

```
# license-policy.txt
firstparty <module path prefix>
firstparty github.com/burrowee-git/
ruling <module> <versions> <license> <ref>
ruling github.com/hashicorp/go-version >=v1.7.0,<v2.0.0 MPL-2.0 operator-2026-12-05-go-version
ruling example.com/bare =v0.3.0 none operator-2026-12-06-bare
```

- `firstparty` names one of the brand's own module-path prefixes; a trailing `/` is
  optional. A module whose path is the prefix or sits under it on a `/` boundary
  is exempt from the check and left out of the notices: `github.com/burrowee-git/`
  covers `github.com/burrowee-git/core/relay`, not `github.com/burrowee-gitx/foo`.
  A local `replace` (no version) of a first-party path is exempt; a versioned
  `replace` to a module outside every prefix is judged as that replacement. With no
  `firstparty` line nothing is exempt, and a third-party module with no license
  file stays a `no-license` finding.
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
