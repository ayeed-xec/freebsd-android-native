// Copyright 2026 The freebsd-android-native Authors.
// SPDX-License-Identifier: BSD-2-Clause
//
// bp2cmake turns Soong Android.bp modules into CMake for the tier-0 build.
//
// Usage:
//
//	bp2cmake -root <AOSP checkout> [-arch arm64] [-os android] [-out dir] module...
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"freebsd-android-native/tools/bp2cmake/internal/bp"
)

type kvFlags map[string]string

func (k kvFlags) String() string {
	var keys []string
	for key := range k {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var parts []string
	for _, key := range keys {
		parts = append(parts, key+"="+k[key])
	}
	return strings.Join(parts, ",")
}

func (k kvFlags) Set(s string) error {
	if i := strings.IndexByte(s, '='); i >= 0 {
		k[s[:i]] = s[i+1:]
	} else {
		k[s] = "true"
	}
	return nil
}

func main() {
	root := flag.String("root", "", "AOSP source root containing Android.bp files")
	arch := flag.String("arch", "arm64", "target architecture")
	goos := flag.String("os", "android", "target OS: android (device) or linux (host)")
	outDir := flag.String("out", "", "write one <module>.cmake per module here (default stdout)")
	varsFlag := flag.String("vars", "system=AOSP_SYSTEM,external=AOSP_EXTERNAL", "comma-separated path prefix=CMake variable mapping")
	defaultVar := flag.String("default-var", "AOSP_SRC", "CMake variable for paths not matched by -vars")
	productVars := kvFlags{"debuggable": "true"}
	releaseFlags := kvFlags{}
	soongConfig := kvFlags{}
	flag.Var(productVars, "product-var", "product variable value, name=value (default debuggable=true)")
	flag.Var(releaseFlags, "release-flag", "release flag value, name=value")
	flag.Var(soongConfig, "soong-config", "soong config variable, namespace:name=value")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: bp2cmake -root DIR [-arch arm64] [-os android] [-out DIR] module...\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *root == "" || flag.NArg() == 0 {
		flag.Usage()
		os.Exit(2)
	}

	cfg := &bp.Config{
		OS:           *goos,
		Arch:         *arch,
		ProductVars:  map[string]string(productVars),
		ReleaseFlags: map[string]string(releaseFlags),
		SoongConfig:  map[string]map[string]string{},
	}
	for k, v := range soongConfig {
		ns, name, ok := strings.Cut(k, ":")
		if !ok {
			fmt.Fprintf(os.Stderr, "bp2cmake: -soong-config %q: want namespace:name=value\n", k)
			os.Exit(2)
		}
		if cfg.SoongConfig[ns] == nil {
			cfg.SoongConfig[ns] = map[string]string{}
		}
		cfg.SoongConfig[ns][name] = v
	}

	opts := bp.GenOptions{Vars: map[string]string{}, DefaultVar: *defaultVar}
	for _, pair := range strings.Split(*varsFlag, ",") {
		if pair == "" {
			continue
		}
		p, v, ok := strings.Cut(pair, "=")
		if !ok {
			fmt.Fprintf(os.Stderr, "bp2cmake: -vars %q: want prefix=VAR\n", pair)
			os.Exit(2)
		}
		opts.Vars[p] = v
	}

	loader, err := bp.Load(*root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "bp2cmake: %v\n", err)
		os.Exit(1)
	}

	failed := false
	for _, name := range flag.Args() {
		mod, err := loader.Find(name)
		if err != nil {
			fmt.Fprintf(os.Stderr, "bp2cmake: %v\n", err)
			failed = true
			continue
		}
		res, err := loader.Resolve(mod, cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "bp2cmake: %v\n", err)
			failed = true
			continue
		}
		text, err := loader.Generate(res, cfg, opts)
		if err != nil {
			fmt.Fprintf(os.Stderr, "bp2cmake: %v\n", err)
			failed = true
			continue
		}
		if *outDir == "" {
			fmt.Print(text)
		} else {
			if err := os.MkdirAll(*outDir, 0o755); err != nil {
				fmt.Fprintf(os.Stderr, "bp2cmake: %v\n", err)
				os.Exit(1)
			}
			dst := filepath.Join(*outDir, name+".cmake")
			if err := os.WriteFile(dst, []byte(text), 0o644); err != nil {
				fmt.Fprintf(os.Stderr, "bp2cmake: %v\n", err)
				os.Exit(1)
			}
		}
	}
	for _, w := range loader.Warnings {
		fmt.Fprintf(os.Stderr, "bp2cmake: warning: %s\n", w)
	}
	if failed {
		os.Exit(1)
	}
}
