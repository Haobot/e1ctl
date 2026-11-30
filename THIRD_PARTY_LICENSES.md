# Third-party notices

`e1ctl` is licensed under **GPL-3.0-or-later** (see `LICENSE`). Some files and
embedded assets come from the companion **yinloo** project
(<https://github.com/seabird000/yinloo>), which is licensed under the **MIT
License**. MIT is compatible with GPL-3.0, so those parts are distributed under
MIT terms while the work as a whole is GPL-3.0-or-later.

## MIT-licensed parts

Copyright (C) 2026 seabird000

| File in e1ctl | Origin in yinloo |
|---|---|
| `internal/assets/e1sync.sh` | `pen/e1sync.sh` |
| `internal/assets/auto_reboot.sh` | `pen/auto_reboot.sh` |
| `internal/assets/e1wifi-arm64` | built from the vendored `pen/e1wifi/main.go` (upstream `pen/e1wifi/main.go`) |
| `pen/e1wifi/{main.go,main_test.go,go.mod,LICENSE,README.md}` | verbatim vendored copy of upstream `pen/e1wifi/` plus provenance notes |
| detection/probe strings, recording query and sync rules in `internal/e1`, `internal/adb`, `internal/sync` | behaviour copied from `app/Sources/E1Recorder/{Pen.swift,Pipeline+USB.swift,Pipeline+WiFi.swift}` |

The two shell scripts carry their own `SPDX-License-Identifier: MIT` header and
keep that identifier in the copies installed on the pen.

## MIT License text

```
MIT License

Copyright (c) 2026 seabird000

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

## Other dependencies

Built against, and linked into the binary:

| Module | Licence |
|---|---|
| `github.com/spf13/cobra` | Apache-2.0 |
| `gopkg.in/yaml.v3` | MIT **and** Apache-2.0 (dual, at your choice) |
| `modernc.org/sqlite` | BSD-3-Clause, plus its bundled SQLite and third-party notices |
| `github.com/grandcat/zeroconf` | MIT |
| `github.com/miekg/dns` | BSD-3-Clause |
| `github.com/cenkalti/backoff` | MIT |
| `github.com/pkg/errors` | BSD-2-Clause (module-graph only; not linked into the binary) |
| `golang.org/x/net` | BSD-3-Clause |
| `golang.org/x/sys` | BSD-3-Clause |
| `golang.org/x/mod` | BSD-3-Clause (indirect, not linked) |
| `golang.org/x/sync` | BSD-3-Clause (indirect, not linked) |
| `golang.org/x/tools` | BSD-3-Clause (indirect, not linked) |

The `grandcat/zeroconf`, `miekg/dns`, `cenkalti/backoff`, `pkg/errors` and
`golang.org/x/*` modules are pulled in by the mDNS discovery feature
(`internal/mdns`). They are not modified or vendored; their licence files ship
with the modules.

None of them are modified or vendored here; their licence files ship with the
modules.
