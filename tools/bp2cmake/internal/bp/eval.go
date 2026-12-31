// Copyright 2026 The freebsd-android-native Authors.
// SPDX-License-Identifier: BSD-2-Clause
//
// Property whitelist, defaults flattening and Soong condition evaluation.

package bp

import (
	"fmt"
	"sort"

	"freebsd-android-native/tools/bp2cmake/internal/parser"
)

// Properties that bp2cmake maps to CMake output for every C/C++ module type.
var mappedProps = map[string]bool{
	"name":                         true,
	"defaults":                     true,
	"srcs":                         true,
	"exclude_srcs":                 true,
	"cflags":                       true,
	"conlyflags":                   true,
	"cppflags":                     true,
	"asflags":                      true,
	"ldflags":                      true,
	"c_std":                        true,
	"cpp_std":                      true,
	"shared_libs":                  true,
	"static_libs":                  true,
	"whole_static_libs":            true,
	"header_libs":                  true,
	"export_header_lib_headers":    true,
	"export_shared_lib_headers":    true,
	"export_static_lib_headers":    true,
	"export_include_dirs":          true,
	"export_system_include_dirs":   true,
	"override_export_include_dirs": true,
	"local_include_dirs":           true,
	"include_dirs":                 true,
	"system_include_dirs":          true,
	"generated_sources":            true,
	"generated_headers":            true,
	"export_generated_headers":     true,
	"target":                       true,
	"arch":                         true,
	"product_variables":            true,
	"rtti":                         true,
	"exceptions":                   true,
	"enabled":                      true,
	"allow_undefined_symbols":      true,
	"version_script":               true,
	"stl":                          true,
	"static":                       true,
	"shared":                       true,
}

// Soong build-policy metadata that has no effect on a static, Linux/Android
// arm64 tier-0 build. It is accepted, recorded in the generated file and
// otherwise ignored.
var ignoredProps = map[string]bool{
	"sanitize":                      true,
	"visibility":                    true,
	"host_supported":                true,
	"device_supported":              true,
	"vendor_available":              true,
	"product_available":             true,
	"recovery_available":            true,
	"ramdisk_available":             true,
	"vendor_ramdisk_available":      true,
	"native_bridge_supported":       true,
	"apex_available":                true,
	"min_sdk_version":               true,
	"sdk_version":                   true,
	"system_shared_libs":            true,
	"llndk":                         true,
	"stubs":                         true,
	"double_loadable":               true,
	"require_root":                  true,
	"logtags":                       true,
	"afdo":                          true,
	"fuzz_config":                   true,
	"test_config":                   true,
	"test_suites":                   true,
	"test_options":                  true,
	"data_libs":                     true,
	"data":                          true,
	"data_bins":                     true,
	"data_files":                    true,
	"tidy":                          true,
	"tidy_checks_as_errors":         true,
	"tidy_flags":                    true,
	"dictionary":                    true,
	"installable":                   true,
	"no_standard_libs":              true,
	"compile_multilib":              true,
	"multilib":                      true,
	"strip":                         true,
	"cmake_snapshot_supported":      true,
	"static_executable":             true,
	"host_ldlibs":                   true,
	"prefer_static_libs":            true,
	"enforce_uses_libs":             true,
	"proto":                         true,
	"aidl":                          true,
	"include_build_directory":       true,
	"tags":                          true,
	"bazel_module":                  true,
	"dist":                          true,
	"extra_outputs":                 true,
	"check_elf_files":               true,
	"min_sdk_version_for_abi_check": true,
	"tidy_timeout_srcs":             true,
	"tidy_checks":                   true,
	"lto":                           true,
	"symlink_preferred_arch":        true,
	"runtime_libs":                  true,
}

var filegroupProps = map[string]bool{
	"name":     true,
	"srcs":     true,
	"path":     true,
	"defaults": true,
	"enabled":  true,
}

var genruleProps = map[string]bool{
	"name":                       true,
	"srcs":                       true,
	"tools":                      true,
	"cmd":                        true,
	"out":                        true,
	"depfile":                    true,
	"export_include_dirs":        true,
	"export_system_include_dirs": true,
	"defaults":                   true,
	"enabled":                    true,
	"visibility":                 true,
	"dist":                       true,
	"bazel_module":               true,
	"extra_srcs":                 true,
	"generated_headers":          true,
}

// Properties a product_variables entry may adjust.
var propVarProps = map[string]bool{
	"cflags":                    true,
	"conlyflags":                true,
	"cppflags":                  true,
	"asflags":                   true,
	"ldflags":                   true,
	"srcs":                      true,
	"exclude_srcs":              true,
	"defaults":                  true,
	"shared_libs":               true,
	"static_libs":               true,
	"whole_static_libs":         true,
	"header_libs":               true,
	"export_header_lib_headers": true,
	"export_static_lib_headers": true,
	"export_include_dirs":       true,
	"local_include_dirs":        true,
	"include_dirs":              true,
	"generated_sources":         true,
	"generated_headers":         true,
	"enabled":                   true,
}

// Properties a target or arch block may contain.
var targetBlockProps = map[string]bool{
	"srcs":                         true,
	"exclude_srcs":                 true,
	"cflags":                       true,
	"conlyflags":                   true,
	"cppflags":                     true,
	"asflags":                      true,
	"ldflags":                      true,
	"shared_libs":                  true,
	"static_libs":                  true,
	"whole_static_libs":            true,
	"header_libs":                  true,
	"export_header_lib_headers":    true,
	"export_shared_lib_headers":    true,
	"export_static_lib_headers":    true,
	"export_include_dirs":          true,
	"export_system_include_dirs":   true,
	"override_export_include_dirs": true,
	"local_include_dirs":           true,
	"include_dirs":                 true,
	"system_include_dirs":          true,
	"generated_sources":            true,
	"generated_headers":            true,
	"export_generated_headers":     true,
	"defaults":                     true,
	"enabled":                      true,
	"version_script":               true,
	"allow_undefined_symbols":      true,
	"rtti":                         true,
	"exceptions":                   true,
	"c_std":                        true,
	"cpp_std":                      true,
	"stl":                          true,
	"sanitize":                     true,
	"min_sdk_version":              true,
	"sdk_version":                  true,
	"lto":                          true,
}

func allowedProp(mtype, name string) (ok bool, ignored bool) {
	switch mtype {
	case "filegroup":
		return filegroupProps[name], false
	case "genrule":
		return genruleProps[name], false
	case "art_global_defaults":
		// art.go synthesizes variant defaults from "codegen" and adds flags
		// computed in Go; bp2cmake keeps the literal defaults and records the
		// property as ignored.
		if name == "codegen" {
			return true, true
		}
		return mappedProps[name] || ignoredProps[name], ignoredProps[name]
	default:
		if name == "codegen" && len(mtype) > 4 && mtype[:4] == "art_" {
			// ART's Soong plugin property; variant flags are computed in
			// art.go and are not reproduced by bp2cmake.
			return true, true
		}
		if mappedProps[name] {
			return true, false
		}
		if ignoredProps[name] {
			return true, true
		}
		return false, false
	}
}

// Resolved is the flattened, condition-evaluated module.
type Resolved struct {
	Module  *Module
	Props   *Props
	Ignored []string // ignored property names, sorted
	Missing []string // missing defaults names, sorted
}

type resolver struct {
	l       *Loader
	cfg     *Config
	mod     *Module
	missing []string
	ignored map[string]bool
}

// Resolve flattens defaults and evaluates arch/target/product_variables/select
// for module m under cfg.
func (l *Loader) Resolve(m *Module, cfg *Config) (*Resolved, error) {
	r := &resolver{l: l, cfg: cfg, mod: m, ignored: map[string]bool{}}
	out := newProps()
	ignored := r.ignored
	_, err := r.applyDefaultsChain(m, map[string]bool{}, map[string]bool{}, func(dm *Module) error {
		for _, p := range dm.Props {
			ok, ign := allowedProp(dm.Type, p.Name)
			if !ok {
				return fmt.Errorf("%s: module %s (%s): unsupported property %q", dm.File, dm.Name, dm.Type, p.Name)
			}
			if ign {
				ignored[p.Name] = true
			}
			if p.Name == "defaults" {
				continue
			}
			if mappedProps[p.Name] && p.Name != "name" {
				if _, isMap := p.Value.(*parser.Map); isMap && p.Name != "target" && p.Name != "arch" && p.Name != "product_variables" && p.Name != "static" && p.Name != "shared" {
					return fmt.Errorf("%s: module %s (%s): property %q: unexpected map", dm.File, dm.Name, dm.Type, p.Name)
				}
			}
			merged, err := mergeInto(out.vals[p.Name], p.Value)
			if err != nil {
				return fmt.Errorf("%s: module %s (%s): property %q: %v", dm.File, dm.Name, dm.Type, p.Name, err)
			}
			out.set(p.Name, merged)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	final := newProps()
	var condMaps []*parser.Map
	for _, name := range out.order {
		v := out.vals[name]
		switch name {
		case "target", "arch", "product_variables":
			cm, err := r.resolveConditionalMap(v, name)
			if err != nil {
				return nil, err
			}
			condMaps = append(condMaps, cm)
		case "static", "shared":
			// Soong picks the static or shared variant; bp2cmake generates
			// static archives, so only "static" blocks apply.
			if name == "shared" {
				continue
			}
			nv, err := r.resolveExpr(v, name)
			if err != nil {
				return nil, err
			}
			bm, ok := nv.(*parser.Map)
			if !ok {
				return nil, fmt.Errorf("%s: module %s (%s): property %q: expected map, got %s", m.File, m.Name, m.Type, name, nv.Type())
			}
			cm := &parser.Map{}
			if err := r.mergeBlock(bm, cm, name, targetBlockProps); err != nil {
				return nil, err
			}
			condMaps = append(condMaps, cm)
		default:
			nv, err := r.resolveExpr(v, name)
			if err != nil {
				return nil, err
			}
			final.set(name, nv)
		}
	}
	for _, cm := range condMaps {
		for _, p := range cm.Properties {
			if ignoredProps[p.Name] {
				ignored[p.Name] = true
				continue
			}
			if !mappedProps[p.Name] {
				return nil, fmt.Errorf("%s: module %s (%s): unsupported property %q", m.File, m.Name, m.Type, p.Name)
			}
			if p.Name == "defaults" || p.Name == "name" {
				continue
			}
			merged, err := mergeInto(final.vals[p.Name], p.Value)
			if err != nil {
				return nil, fmt.Errorf("%s: module %s (%s): property %q: %v", m.File, m.Name, m.Type, p.Name, err)
			}
			final.set(p.Name, merged)
		}
	}
	miss := append([]string(nil), r.missing...)
	sort.Strings(miss)
	return &Resolved{Module: m, Props: final, Ignored: sortedKeys(ignored), Missing: dedupe(miss)}, nil
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func dedupe(in []string) []string {
	var out []string
	for _, s := range in {
		if len(out) == 0 || out[len(out)-1] != s {
			out = append(out, s)
		}
	}
	return out
}

// applyDefaultsChain applies the defaults chain of m (depth first), calling
// fn for every module in the chain, then m itself. A defaults module that is
// reachable through several paths is applied once, as Soong does.
func (r *resolver) applyDefaultsChain(m *Module, visiting, applied map[string]bool, fn func(*Module) error) (bool, error) {
	if visiting[m.Name] {
		return false, fmt.Errorf("%s: module %s (%s): defaults cycle", m.File, m.Name, m.Type)
	}
	visiting[m.Name] = true
	defer delete(visiting, m.Name)
	var defs []string
	for _, p := range m.Props {
		if p.Name != "defaults" {
			continue
		}
		names, err := r.stringList(p.Value)
		if err != nil {
			return false, fmt.Errorf("%s: module %s (%s): property %q: %v", m.File, m.Name, m.Type, "defaults", err)
		}
		defs = append(defs, names...)
	}
	for _, dn := range defs {
		if applied[dn] {
			continue
		}
		dm := r.l.defaultsModule(dn)
		if dm == nil {
			r.missing = append(r.missing, dn)
			r.l.warn("module %s (%s): defaults %q not found in the loaded tree; skipped", m.Name, m.File, dn)
			continue
		}
		applied[dn] = true
		if _, err := r.applyDefaultsChain(dm, visiting, applied, fn); err != nil {
			return false, err
		}
	}
	if err := fn(m); err != nil {
		return false, err
	}
	return true, nil
}

// defaultChain collects the default modules of m in application order.
func (r *resolver) defaultChain(m *Module, visiting, applied map[string]bool, out *[]*Module) error {
	if visiting[m.Name] {
		return fmt.Errorf("%s: module %s (%s): defaults cycle", m.File, m.Name, m.Type)
	}
	visiting[m.Name] = true
	defer delete(visiting, m.Name)
	var defs []string
	for _, p := range m.Props {
		if p.Name != "defaults" {
			continue
		}
		names, err := r.stringList(p.Value)
		if err != nil {
			return fmt.Errorf("%s: module %s (%s): property %q: %v", m.File, m.Name, m.Type, "defaults", err)
		}
		defs = append(defs, names...)
	}
	for _, dn := range defs {
		if applied[dn] {
			continue
		}
		dm := r.l.defaultsModule(dn)
		if dm == nil {
			r.missing = append(r.missing, dn)
			r.l.warn("module %s (%s): defaults %q not found in the loaded tree; skipped", m.Name, m.File, dn)
			continue
		}
		applied[dn] = true
		if err := r.defaultChain(dm, visiting, applied, out); err != nil {
			return err
		}
		*out = append(*out, dm)
	}
	return nil
}

// mergeInto merges src into dst (nil means no existing value). Lists append,
// maps merge recursively by key, scalars replace.
func mergeInto(dst, src parser.Expression) (parser.Expression, error) {
	if dst == nil {
		return src, nil
	}
	// A select() or an unevaluated `+` expression cannot be merged before the
	// configuration is known; defer it to resolveExpr as a `+` operator.
	_, dsel := dst.(*parser.Select)
	_, dop := dst.(*parser.Operator)
	_, ssel := src.(*parser.Select)
	_, sop := src.(*parser.Operator)
	if dsel || dop || ssel || sop {
		return &parser.Operator{Args: [2]parser.Expression{dst, src}, Operator: '+'}, nil
	}
	switch d := dst.(type) {
	case *parser.List:
		s, ok := src.(*parser.List)
		if !ok {
			return nil, fmt.Errorf("cannot merge %s into list", src.Type())
		}
		vals := make([]parser.Expression, 0, len(d.Values)+len(s.Values))
		vals = append(vals, d.Values...)
		vals = append(vals, s.Values...)
		return &parser.List{LBracePos: d.LBracePos, RBracePos: d.RBracePos, Values: vals}, nil
	case *parser.Map:
		s, ok := src.(*parser.Map)
		if !ok {
			return nil, fmt.Errorf("cannot merge %s into map", src.Type())
		}
		return mergeMaps(d, s), nil
	default:
		return src, nil
	}
}

func mergeMaps(dst, src *parser.Map) *parser.Map {
	out := &parser.Map{LBracePos: dst.LBracePos, RBracePos: dst.RBracePos}
	out.Properties = append(out.Properties, dst.Properties...)
	for _, sp := range src.Properties {
		merged := false
		for i, dp := range out.Properties {
			if dp.Name == sp.Name {
				v, err := mergeInto(dp.Value, sp.Value)
				if err != nil {
					v = sp.Value
				}
				np := *dp
				np.Value = v
				out.Properties[i] = &np
				merged = true
				break
			}
		}
		if !merged {
			out.Properties = append(out.Properties, sp)
		}
	}
	return out
}

// resolveExpr evaluates selects nested anywhere in a value.
func (r *resolver) resolveExpr(e parser.Expression, path string) (parser.Expression, error) {
	switch v := e.(type) {
	case *parser.Select:
		res, err := r.resolveSelect(v, path)
		if err != nil {
			return nil, err
		}
		return r.resolveExpr(res, path)
	case *parser.List:
		var vals []parser.Expression
		for _, item := range v.Values {
			res, err := r.resolveExpr(item, path)
			if err != nil {
				return nil, err
			}
			if l, ok := res.(*parser.List); ok {
				vals = append(vals, l.Values...)
			} else {
				vals = append(vals, res)
			}
		}
		return &parser.List{LBracePos: v.LBracePos, RBracePos: v.RBracePos, Values: vals}, nil
	case *parser.Map:
		out := &parser.Map{LBracePos: v.LBracePos, RBracePos: v.RBracePos}
		for _, p := range v.Properties {
			nv, err := r.resolveExpr(p.Value, path+"."+p.Name)
			if err != nil {
				return nil, err
			}
			np := *p
			np.Value = nv
			out.Properties = append(out.Properties, &np)
		}
		return out, nil
	case *parser.Variable:
		return nil, fmt.Errorf("%s: module %s (%s): property %q: unresolved variable %q", r.mod.File, r.mod.Name, r.mod.Type, path, v.Name)
	case *parser.Operator:
		if v.Operator != '+' {
			return nil, fmt.Errorf("%s: module %s (%s): property %q: unsupported operator %c", r.mod.File, r.mod.Name, r.mod.Type, path, v.Operator)
		}
		left, err := r.resolveExpr(v.Args[0], path)
		if err != nil {
			return nil, err
		}
		right, err := r.resolveExpr(v.Args[1], path)
		if err != nil {
			return nil, err
		}
		switch lv := left.(type) {
		case *parser.List:
			rv, ok := right.(*parser.List)
			if !ok {
				return nil, fmt.Errorf("%s: module %s (%s): property %q: cannot add %s to list", r.mod.File, r.mod.Name, r.mod.Type, path, right.Type())
			}
			vals := make([]parser.Expression, 0, len(lv.Values)+len(rv.Values))
			vals = append(vals, lv.Values...)
			vals = append(vals, rv.Values...)
			return &parser.List{LBracePos: lv.LBracePos, RBracePos: lv.RBracePos, Values: vals}, nil
		case *parser.String:
			rv, ok := right.(*parser.String)
			if !ok {
				return nil, fmt.Errorf("%s: module %s (%s): property %q: cannot add %s to string", r.mod.File, r.mod.Name, r.mod.Type, path, right.Type())
			}
			return &parser.String{Value: lv.Value + rv.Value}, nil
		default:
			return nil, fmt.Errorf("%s: module %s (%s): property %q: unsupported operands %s + %s", r.mod.File, r.mod.Name, r.mod.Type, path, left.Type(), right.Type())
		}
	default:
		return e, nil
	}
}

// resolveConditionalMap evaluates a top-level target/arch/product_variables
// property into the merged map of matching branches.
func (r *resolver) resolveConditionalMap(e parser.Expression, kind string) (*parser.Map, error) {
	e, err := r.resolveExpr(e, kind)
	if err != nil {
		return nil, err
	}
	m, ok := e.(*parser.Map)
	if !ok {
		return nil, fmt.Errorf("%s: module %s (%s): property %q: expected map, got %s", r.mod.File, r.mod.Name, r.mod.Type, kind, e.Type())
	}
	out := &parser.Map{}
	switch kind {
	case "arch":
		if err := r.applyArch(m, out, kind); err != nil {
			return nil, err
		}
	case "target":
		if err := r.applyTarget(m, out, kind); err != nil {
			return nil, err
		}
	case "product_variables":
		if err := r.applyProductVars(m, out, kind); err != nil {
			return nil, err
		}
	}
	return out, nil
}
