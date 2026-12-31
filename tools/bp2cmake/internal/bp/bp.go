// Copyright 2026 The freebsd-android-native Authors.
// SPDX-License-Identifier: BSD-2-Clause
//
// Loading and flattening of Android.bp modules for the bp2cmake generator.

package bp

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"freebsd-android-native/tools/bp2cmake/internal/parser"
)

// Config is the Soong target configuration the generator evaluates for.
type Config struct {
	OS           string            // "android" (device) or "linux" (host)
	Arch         string            // arm, arm64, x86, x86_64, riscv64
	ProductVars  map[string]string // e.g. "debuggable": "true"
	ReleaseFlags map[string]string // --release-flag name=value
	SoongConfig  map[string]map[string]string
}

// Module is one top-level module in an Android.bp file.
type Module struct {
	Type  string
	Name  string
	File  string // path relative to the AOSP root
	Dir   string // directory relative to the AOSP root
	Props []*parser.Property
}

// Loader indexes the modules of all Android.bp files under Root.
type Loader struct {
	Root     string
	Modules  []*Module
	byName   map[string][]*Module
	Warnings []string
	warnSeen map[string]bool
}

// Supported module types. Everything else is skipped and never generated.
var supportedTypes = map[string]bool{
	"cc_defaults":           true,
	"cc_library":            true,
	"cc_library_static":     true,
	"cc_library_shared":     true,
	"cc_library_headers":    true,
	"cc_binary":             true,
	"cc_object":             true,
	"cc_test":               true,
	"filegroup":             true,
	"genrule":               true,
	"art_cc_defaults":       true,
	"art_global_defaults":   true,
	"art_cc_library":        true,
	"art_cc_library_static": true,
	"art_cc_library_shared": true,
	"art_cc_binary":         true,
}

// IsSupportedType reports whether the generator handles this module type.
func IsSupportedType(t string) bool { return supportedTypes[t] }

// Load parses every Android.bp under root.
func Load(root string) (*Loader, error) {
	l := &Loader{Root: root, byName: map[string][]*Module{}, warnSeen: map[string]bool{}}
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".repo", "out", ".mlai":
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() == "Android.bp" {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	for _, path := range files {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return nil, err
		}
		rel = filepath.ToSlash(rel)
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		bpFile, errs := parser.ParseAndEval(rel, f, parser.NewScope(nil))
		f.Close()
		if len(errs) > 0 {
			return nil, fmt.Errorf("%s: %v", rel, errs[0])
		}
		dir := filepath.ToSlash(filepath.Dir(rel))
		if dir == "." {
			dir = ""
		}
		for _, def := range bpFile.Defs {
			m, ok := def.(*parser.Module)
			if !ok {
				continue
			}
			mod := &Module{
				Type:  m.Type,
				Name:  m.Name(),
				File:  rel,
				Dir:   dir,
				Props: m.Map.Properties,
			}
			l.Modules = append(l.Modules, mod)
			l.byName[mod.Name] = append(l.byName[mod.Name], mod)
		}
	}
	return l, nil
}

// warn records a de-duplicated warning.
func (l *Loader) warn(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if !l.warnSeen[msg] {
		l.warnSeen[msg] = true
		l.Warnings = append(l.Warnings, msg)
	}
}

// Find returns the module with this name that can be generated. Duplicate names
// are legal in Soong across module types (for example ndk_library liblog), so
// modules of unsupported types are ignored.
func (l *Loader) Find(name string) (*Module, error) {
	var found []*Module
	for _, m := range l.byName[name] {
		if IsSupportedType(m.Type) {
			found = append(found, m)
		}
	}
	switch len(found) {
	case 0:
		return nil, fmt.Errorf("module %q not found (or its type is not supported)", name)
	case 1:
		return found[0], nil
	}
	var types []string
	for _, m := range found {
		types = append(types, m.Type)
	}
	return nil, fmt.Errorf("module %q is ambiguous: %s", name, strings.Join(types, ", "))
}

// defaultsModule finds a cc_defaults/art_cc_defaults module by name.
func (l *Loader) defaultsModule(name string) *Module {
	for _, m := range l.byName[name] {
		if m.Type == "cc_defaults" || m.Type == "art_cc_defaults" || m.Type == "art_global_defaults" {
			return m
		}
	}
	return nil
}

// filegroup returns the files of a filegroup module.
func (l *Loader) filegroup(name string) (*Module, bool) {
	for _, m := range l.byName[name] {
		if m.Type == "filegroup" {
			return m, true
		}
	}
	return nil, false
}

// Props is an ordered property set after defaults are merged.
type Props struct {
	order []string
	vals  map[string]parser.Expression
}

func newProps() *Props { return &Props{vals: map[string]parser.Expression{}} }

func (p *Props) get(name string) (parser.Expression, bool) {
	v, ok := p.vals[name]
	return v, ok
}

func (p *Props) set(name string, v parser.Expression) {
	if _, ok := p.vals[name]; !ok {
		p.order = append(p.order, name)
	}
	p.vals[name] = v
}
