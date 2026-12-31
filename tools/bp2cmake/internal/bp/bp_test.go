// Copyright 2026 The freebsd-android-native Authors.
// SPDX-License-Identifier: BSD-2-Clause

package bp

import (
	"strings"
	"testing"

	"freebsd-android-native/tools/bp2cmake/internal/parser"
)

func strVal(s string) *parser.String { return &parser.String{Value: s} }

func loadFixture(t *testing.T) (*Loader, *Config) {
	t.Helper()
	l, err := Load("testdata/src")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	cfg := &Config{
		OS:           "android",
		Arch:         "arm64",
		ProductVars:  map[string]string{"debuggable": "true"},
		ReleaseFlags: map[string]string{},
		SoongConfig:  map[string]map[string]string{},
	}
	return l, cfg
}

func generate(t *testing.T, l *Loader, cfg *Config, name string) string {
	t.Helper()
	m, err := l.Find(name)
	if err != nil {
		t.Fatalf("Find(%s): %v", name, err)
	}
	res, err := l.Resolve(m, cfg)
	if err != nil {
		t.Fatalf("Resolve(%s): %v", name, err)
	}
	out, err := l.Generate(res, cfg, GenOptions{})
	if err != nil {
		t.Fatalf("Generate(%s): %v", name, err)
	}
	return out
}

func mustContain(t *testing.T, text string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("output does not contain %q:\n%s", w, text)
		}
	}
}

func mustNotContain(t *testing.T, text string, unwanted ...string) {
	t.Helper()
	for _, w := range unwanted {
		if strings.Contains(text, w) {
			t.Errorf("output must not contain %q:\n%s", w, text)
		}
	}
}

func TestLibraryResolution(t *testing.T) {
	l, cfg := loadFixture(t)
	out := generate(t, l, cfg, "libdemo")
	mustContain(t, out,
		"aosp_library(libdemo",
		`"${AOSP_SRC}/a.cpp"`,
		`"${AOSP_SRC}/common.cpp"`,
		`"${AOSP_SRC}/android_only.cpp"`,
		`"${AOSP_SRC}/linux_only.cpp"`,
		"-Wall",
		"-DANDROID=1",
		"-DDEBUGGABLE=1",
		"-DARM64=1",
		"-std=c++17",
		"INCLUDES",
		`"${AOSP_SRC}/include"`,
		"target_link_libraries(libdemo INTERFACE",
		"libdemo_binder",
		"demo_headers",
		"# version script (not applied to a static library): ${AOSP_SRC}/libdemo.map.txt",
	)
	mustNotContain(t, out, "-DDARWIN=1", "windows_only.cpp", "-DX86=1")
}

func TestDefaultsAppliedOnce(t *testing.T) {
	l, cfg := loadFixture(t)
	out := generate(t, l, cfg, "libdemo_binder")
	mustContain(t, out, "aosp_library(libdemo_binder", `"${AOSP_SRC}/binder.cpp"`, "-Wall")
	if n := strings.Count(out, "-Wall"); n != 1 {
		t.Errorf("-Wall appears %d times, want 1:\n%s", n, out)
	}

	// libselect picks the default select branch without soong config.
	sel := generate(t, l, cfg, "libselect")
	mustContain(t, sel, "-DSLOW=1")
	mustNotContain(t, sel, "-DFAST=1")

	cfg.SoongConfig["demo_ns"] = map[string]string{"mode": "fast"}
	sel = generate(t, l, cfg, "libselect")
	mustContain(t, sel, "-DFAST=1")
	mustNotContain(t, sel, "-DSLOW=1")

	// any @ binding picks the default branch when the variable is unset, and
	// binds the value otherwise. A #impl variant selector maps to the module.
	anySel := generate(t, l, cfg, "libselect_any")
	mustContain(t, anySel, "-DOPT_DEFAULT", "\tlibdemo\n")
	mustNotContain(t, anySel, "libdemo#impl", "-DFAST=1")
	cfg.SoongConfig["demo_ns"]["opt_flag"] = "-DOPT_FAST=1"
	anySel = generate(t, l, cfg, "libselect_any")
	mustContain(t, anySel, "-DOPT_FAST=1")
	mustNotContain(t, anySel, "-DOPT_DEFAULT")
}

func TestBinaryObjectTest(t *testing.T) {
	l, cfg := loadFixture(t)
	bin := generate(t, l, cfg, "demo_bin")
	mustContain(t, bin,
		"add_executable(demo_bin",
		"soong_cc(demo_bin CPP_STD gnu++20)",
		"target_link_libraries(demo_bin PRIVATE",
		"libdemo",
		"liblog",
		`"-Wl,--as-needed"`,
	)
	obj := generate(t, l, cfg, "demo_obj")
	mustContain(t, obj, "add_library(demo_obj OBJECT", "soong_cc(demo_obj CC_OBJECT)")
	tst := generate(t, l, cfg, "demo_test")
	mustContain(t, tst, "add_executable(demo_test", "soong_cc(demo_test TEST)")
}

func TestHeadersFilegroupGenrule(t *testing.T) {
	l, cfg := loadFixture(t)
	hdr := generate(t, l, cfg, "demo_headers")
	mustContain(t, hdr, "add_library(demo_headers INTERFACE)", `"${AOSP_SRC}/include"`)
	fg := generate(t, l, cfg, "fg_sources")
	mustContain(t, fg, `set(fg_sources_FILES`, `"${AOSP_SRC}/common.cpp"`)
	gr := generate(t, l, cfg, "gen_version")
	mustContain(t, gr,
		"add_custom_command(",
		`OUTPUT "${AOSP_SRC}/version.cpp"`,
		`DEPENDS "${AOSP_SRC}/version.txt"`,
		`printf 'const char* kV = \"${AOSP_SRC}/version.txt\";' > ${AOSP_SRC}/version.cpp`,
		"add_custom_target(gen_version ALL DEPENDS",
	)
}

func TestArtModules(t *testing.T) {
	l, cfg := loadFixture(t)
	lib := generate(t, l, cfg, "libartdemo")
	mustContain(t, lib, "aosp_library(libartdemo", `"${AOSP_SRC}/runtime.cpp"`, "-DANDROID=1")
	bin := generate(t, l, cfg, "artdemo_bin")
	mustContain(t, bin, "add_executable(artdemo_bin", "art_main.cpp", "libartdemo")
}

func TestUnsupportedPropertyError(t *testing.T) {
	l, cfg := loadFixture(t)
	l.Modules = append(l.Modules, &Module{
		Type: "cc_library",
		Name: "libbad",
		File: "bad/Android.bp",
		Dir:  "bad",
		Props: []*parser.Property{
			{Name: "name", Value: strVal("libbad")},
			{Name: "made_up_property", Value: strVal("x")},
		},
	})
	l.byName["libbad"] = []*Module{l.Modules[len(l.Modules)-1]}
	m, _ := l.Find("libbad")
	_, err := l.Resolve(m, cfg)
	if err == nil {
		t.Fatal("expected an error for an unsupported property")
	}
	msg := err.Error()
	for _, want := range []string{"module libbad (cc_library)", `unsupported property "made_up_property"`, "bad/Android.bp"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q does not contain %q", msg, want)
		}
	}
}
