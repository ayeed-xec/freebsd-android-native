# bp2cmake: Soong Android.bp to tier-0 CMake

`tools/bp2cmake` is a Go command that reads Android.bp files with the Android
blueprint parser (vendored from `build/blueprint` revision
`7f2058de8155b05ea3c3f8317d33bfe732cacf8b`, BSD-2-Clause, `internal/parser/`),
flattens `defaults`, evaluates `arch`, `target`, `product_variables` and
`select()` for one target configuration, and writes CMake in the style of
`aosp/cmake/tier0/bionic/soong-flags.cmake` (`aosp_library`, `soong_cc`).

    go build -o bp2cmake ./tools/bp2cmake
    bp2cmake -root <AOSP checkout> -arch arm64 -os android \
        -product-var debuggable=true -out <dir> libbase liblog libcutils libutils

Supported module types: `cc_defaults`, `cc_library`, `cc_library_static`,
`cc_library_shared`, `cc_library_headers`, `cc_binary`, `cc_object`, `cc_test`,
`filegroup`, `genrule`, `art_cc_defaults`, `art_cc_library`,
`art_cc_library_static`, `art_cc_library_shared`, `art_cc_binary`.

Supported properties are the explicit lists in `internal/bp/eval.go`
(`mappedProps`, `targetBlockProps`, `propVarProps`, `filegroupProps`,
`genruleProps`, plus a fixed list of build-policy metadata in `ignoredProps`
that has no effect on the tier-0 static build and is recorded in the output).
Any other property is an error that names the file, module name, module type and
property path, for example:

    bad/Android.bp: module libbad (cc_library): unsupported property "made_up_property"

Missing `defaults` modules (defined outside the loaded tree) are skipped with a
warning and recorded in the generated file header.

## Generated files

`aosp/cmake/generated/` holds the generator output for the verified set, built
from the manifest revisions:

- `libbase`, `liblog`, `libcutils`, `libutils` (the four checked below)
- `libbase_headers`, `liblog_headers`, `libcutils_headers`, `libutils_headers`,
  `libutils_binder_headers` (interface libraries for `header_libs`)
- `libutils_binder` (whole static dependency of `libutils`)

Paths use `${AOSP_SYSTEM}` for `system/...`, `${AOSP_EXTERNAL}` for
`external/...`, and `${AOSP_SRC}` for anything else (the ART checkout root).

## Comparison with the hand-written CMake

The hand-written definitions are `base`, `log` in
`aosp/cmake/tier0/bionic/CMakeLists.txt` and `cutils`, `cutils_sockets`,
`utils`, `utils_binder` in `aosp/cmake/tier0/bionic/system-tests.cmake`.

### libbase

- Sources: identical 17 files in the same order. `errors_unix.cpp` comes from
  `target.linux`, which is also true on Android, so it is appended last.
- Flags: identical. `FLAGS -D_FILE_OFFSET_BITS=64` from `target.android.cflags`
  and `CPPFLAGS -Wexit-time-destructors` from the defaults `cppflags`. The
  `sanitize: { misc_undefined: ["integer"] }` entry is build-policy metadata and
  is ignored (recorded in the header).
- Includes: hand-written lists `libbase/include`, `liblog/include`,
  `fmtlib/include`. Generated emits `libbase` (module dir) and
  `libbase/include` (local and public export) and gets the other two
  transitively from the linked `liblog` and `fmtlib` targets.
- Links: hand-written `target_link_libraries(base INTERFACE fmtlib)`; generated
  emits `fmtlib`, `liblog`, `libbase_headers`, matching `whole_static_libs`,
  `shared_libs` and `header_libs` of the module.

### liblog

- Sources: identical 13 files. `event_tag_map.cpp` appears in both
  `target.android.srcs` and `target.not_windows.srcs`; generated deduplicates
  preserving first occurrence.
- Flags: identical order: `-Wexit-time-destructors`, `-DLIBLOG_LOG_TAG=1006`,
  `-DSNET_EVENT_LOG_TAG=1397638484`, `-DANDROID_DEBUGGABLE=0`, then
  `product_variables.debuggable` appends `-UANDROID_DEBUGGABLE
  -DANDROID_DEBUGGABLE=1`. The hand-written `LIBLOG_CFLAGS` matches exactly.
- Includes: generated resolves `header_libs` to `libbase/include`,
  `core/libcutils/include`, `logging/liblog/include` (plus the module dir).
  The hand-written list also names `core/libutils/include` and
  `core/libsystem/include`, which the module does not declare as header
  libraries (they come from the global system include path in the tier-0
  build).
- Version script: `liblog.map.txt` is noted as not applied to a static library;
  the hand-written file omits it.
- Missing defaults: `liblog.defaults` references `bug_24465209_workaround`,
  which is not in this tree; skipped with a warning (it only sets a build-id
  workaround flag in Soong).

### libcutils

- Sources: generated expands 20 files (including `libcutils_sockets` through
  `whole_static_libs`). Hand-written has 18: `iosched_policy.cpp` and
  `uevent.cpp` are deliberately left out (`system-tests.cmake`: they need
  linux-compat headers that bionic-freebsd does not have yet). This is the
  expected difference, not a generator error.
- Flags: generated `-Wno-exit-time-destructors`, `-Werror`, `-Wall`, `-Wextra`
  (defaults, then module `cflags`). Hand-written adds
  `-Wno-missing-designated-field-initializers` (clang 22 warning suppression
  local to the tier-0 build, not in Android.bp).
- Structure: `libcutils_sockets` is a separate `cc_library` linked through
  `whole_static_libs`; generated keeps it as its own module target and links it,
  like the hand-written `cutils_sockets`/`cutils` split.
- Links and includes: generated emits `libasync_safe`, `libcutils_sockets`,
  `liblog`, `libbase`, `libbase_headers`, `libcutils_headers`,
  `libprocessgroup_headers` and `core/libcutils/include` plus
  `libbase/include`. Hand-written uses the shared `${SYSTEM_INCLUDES}` list and
  links only `cutils_sockets`, with the rest supplied by the tier-0 global
  settings.

### libutils

- Sources: identical 13 files: 11 common, `Trace.cpp` from `target.android`,
  `Looper.cpp` from `target.linux`. Order differs (generated keeps Android.bp
  order; hand-written puts `Looper.cpp` second); the set is the same.
- Flags: identical: `-Wall -Werror -Wno-exit-time-destructors
  -DANDROID_UTILS_REF_BASE_DISABLE_IMPLICIT_CONSTRUCTION -Wthread-safety` from
  the defaults chain, plus `-fvisibility=protected` from `target.android`.
- Links: generated emits `libutils_binder` (`whole_static_libs`), `libcutils`,
  `liblog`, `libvndksupport` (`target.android.shared_libs`), plus
  `libbase_headers` and `libutils_headers`. Hand-written emits
  `target_link_libraries(utils INTERFACE utils_binder)` and relies on the
  global include/link lists for the rest; `utils_binder` is the same module
  split as the generated `libutils_binder`.
- Includes: generated `core/libutils`, `libbase/include`, `core/libutils/include`
  and public export `core/libutils/include`; hand-written `${LIBUTILS_INCLUDES}`
  plus `${LIBVNDKSUPPORT}/include` (the generated target gets the vndksupport
  path from the `libvndksupport` dependency).
- Missing defaults: `apex-lowest-min-sdk-version` (referenced by the libutils
  and binder defaults) is defined outside the loaded tree; skipped with a
  warning. It only sets `min_sdk_version`.

### libutils_binder

- Sources: identical 8 files. Flags identical, including the target.android
  `-fvisibility=protected` and the module `-Winvalid-offsetof -Wsequence-point
  -Wzero-as-null-pointer-constant`.
- Includes: generated has only `core/libutils/binder` (module dir) and the
  public export `core/libutils/binder/include`, because the module declares no
  `local_include_dirs` or `header_libs`. Hand-written adds
  `${LIBUTILS_INCLUDES}` and `${LIBVNDKSUPPORT}/include`; the generated target
  receives the vndksupport include transitively from its `shared_libs`.

## Determinism

Two full runs of the generator over the same tree produce byte-identical
output (`diff -r` of two output directories is empty). File discovery is
sorted; module properties keep Android.bp order; globs are sorted.

## Tests

`go test ./...` in `tools/bp2cmake` covers the fixture in
`internal/bp/testdata/src/Android.bp`: defaults chains with a shared default
reachable twice (applied once), `arch`/`target`/`product_variables`/`select()`
with a matching branch and the default branch, filegroup expansion, genrule
command translation, `cc_library_headers`, `cc_binary`, `cc_object`, `cc_test`,
`art_cc_defaults`/`art_cc_library`/`art_cc_binary`, `version_script`,
`whole_static_libs`, and the unsupported-property error text.

## ART and dex2oat

`aosp/cmake/generated/art/` holds the generator output for `libartbase`,
`libdexfile`, `libart` and `dex2oat` from the `platform/art` checkout at
manifest revision `b753cf97923c3695338d21466fa14c57b480a59a` (dependencies
`libnativehelper`, `vixl`, `cpu_features` fetched at the same manifest):

- `libartbase.cmake`: 30 sources, `aosp_library` plus `target_link_libraries`.
- `libdexfile.cmake`: 15 sources; `static: { cflags: ["-DSTATIC_LIB"] }` and
  the `static`/`shared` variant blocks are resolved for a static build
  (`static` applied, `shared` skipped). `#impl` variant selectors in
  dependency lists are mapped to the plain module name.
- `libart.cmake`: 0 own sources (the module groups `libart-compiler`,
  `libart-runtime` and friends through `whole_static_libs`).
- `dex2oat.cmake`: `add_executable`, 2 sources, links `libart` and its
  dependencies.

ART-specific conditions handled: `target` keys such as `linux_x86`,
`host_linux`, per-architecture blocks, `select()` with tuples of conditions,
`default` patterns mixed with concrete patterns (`("android", default)`), and
`any @ binding` patterns (an unset condition falls through to `default`).
ART's `art_global_defaults` / `art_cc_*` `codegen` property is computed in Go
by ART's Soong plugin (`build/soong/art`), which bp2cmake does not run; it is
recorded as ignored in the generated file headers. The defaults module
`no_bti` (from a build policy project not in the tree) is skipped with a
warning.

Compile check: NOT RUN. None of the generated files has been compiled. A real
build of these modules with 4 jobs needs the FreeBSD 15.1 arm64 sysroot and
the bionic tier-0 build tree; the archive `tier0-build-files.tar.gz` is now in
the workspace (not committed) but the build has not been run. Compilation
stays NOT RUN until it is. Two generator runs over the same tree produce
identical output (`diff -r` empty). See `report/state.md`.

## TestDefaultsAppliedOnce

An early run failed this test before the per-module `applied` map in
`applyDefaultsChain`/`defaultChain` was added: a shared defaults module
reachable through two paths was applied twice and appended its flags twice
(`-Wall appears 2 times, want 1`). The committed code applies each defaults
module once; the test passes in every run, including `-count=50` and
`-shuffle=on`.

## go.work

Not shipped. The module works from `tools/bp2cmake` (`go vet ./...`,
`go test -count=1 ./...`); `go.work` was only for running the same commands
from the repository root and was removed before the push.

## Archive hand-written files

The hand-written files compared above are the ones in the archive tree:
`tree/aosp/cmake/tier0/bionic/CMakeLists.txt` (`base`, `log`) and
`system-tests.cmake` (`cutils`, `cutils_sockets`, `utils`, `utils_binder`).
Sources and flag order match the generated files for all four libraries; the
differences listed per library (transitive includes, `header_libs` resolved
into includes, `whole_static_libs`/`shared_libs` as link targets) are the
complete set.
