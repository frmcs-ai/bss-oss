# mmt-sbi — shared FRMCS SBI models

3GPP Service-Based Interface codecs (`codecs/gen/sbi/*`: Nudr, Nnrf, common …)
plus `platform/startup`, a self-contained subset of the 5G core
(`mmt-studio-5g6g-ha`). **Module path kept as
`github.com/makemytechnology/mmt-studio-core`** so existing imports are
unchanged — consumed as a `third_party/` submodule with a `replace` by
**bss-oss** (and, once adopted, the core).
