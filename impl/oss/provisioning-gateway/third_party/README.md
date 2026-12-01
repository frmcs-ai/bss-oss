# third_party — shared-library submodules

Reusable code pulled in as **git submodules** (not copies) — single source of
truth, standalone build.

| Path | Repo | Module | Why |
|---|---|---|---|
| `mmt-studio-core/` | [`mmt-sbi`](https://github.com/Makemytechnology/mmt-sbi) | `github.com/makemytechnology/mmt-studio-core` | 3GPP SBI models (Nudr, Nnrf, common) + `platform/startup`, shared with the 5G core |

`go.mod` keeps `replace github.com/makemytechnology/mmt-studio-core => ./third_party/mmt-studio-core`,
so `go build ./...` works with no core repo checkout.

**Clone:** `git clone --recursive` (or `git submodule update --init`).
**Bump:** `git -C <path> fetch && checkout <tag>`, then `go mod tidy` + commit the pointer.
