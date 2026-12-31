// Copyright 2026 The freebsd-android-native Authors.
// SPDX-License-Identifier: BSD-2-Clause
//
// Soong target/arch/product_variables and select() evaluation.

package bp

import (
	"fmt"
	"strconv"
	"strings"

	"freebsd-android-native/tools/bp2cmake/internal/parser"
)

var archNames = map[string]bool{
	"arm": true, "arm64": true, "x86": true, "x86_64": true,
	"riscv32": true, "riscv64": true, "mips": true, "mips64": true,
}

// applyArch evaluates an arch block for the configured architecture.
func (r *resolver) applyArch(m, out *parser.Map, path string) error {
	for _, p := range m.Properties {
		if !archNames[p.Name] {
			return fmt.Errorf("%s: module %s (%s): property %q: unknown architecture %q", r.mod.File, r.mod.Name, r.mod.Type, path, p.Name)
		}
		if p.Name != r.cfg.Arch {
			continue
		}
		bm, ok := p.Value.(*parser.Map)
		if !ok {
			return fmt.Errorf("%s: module %s (%s): property %q: expected map, got %s", r.mod.File, r.mod.Name, r.mod.Type, path+"."+p.Name, p.Value.Type())
		}
		if err := r.mergeBlock(bm, out, path+"."+p.Name, targetBlockProps); err != nil {
			return err
		}
	}
	return nil
}

// applyTarget evaluates a target block for the configured OS and partition.
func (r *resolver) applyTarget(m, out *parser.Map, path string) error {
	for _, p := range m.Properties {
		ok, known := r.targetCondition(p.Name)
		if !known {
			return fmt.Errorf("%s: module %s (%s): property %q: unknown target condition %q", r.mod.File, r.mod.Name, r.mod.Type, path, p.Name)
		}
		if !ok {
			continue
		}
		bm, isMap := p.Value.(*parser.Map)
		if !isMap {
			return fmt.Errorf("%s: module %s (%s): property %q: expected map, got %s", r.mod.File, r.mod.Name, r.mod.Type, path+"."+p.Name, p.Value.Type())
		}
		if err := r.mergeBlock(bm, out, path+"."+p.Name, targetBlockProps); err != nil {
			return err
		}
	}
	return nil
}

func (r *resolver) targetCondition(key string) (value, known bool) {
	if key == "linux_bionic" || key == "linux_musl" {
		return false, true
	}
	for _, osKey := range []string{"linux_bionic", "linux_musl", "android", "linux", "darwin", "windows"} {
		if strings.HasPrefix(key, osKey+"_") {
			arch := strings.TrimPrefix(key, osKey+"_")
			if !archNames[arch] {
				return false, false
			}
			match, ok := r.targetCondition(osKey)
			return match && ok && r.cfg.Arch == arch, true
		}
	}
	os := r.cfg.OS
	if os == "" {
		os = "android"
	}
	host := os != "android"
	switch key {
	case "android":
		return os == "android", true
	case "linux":
		// Soong's OsType.Linux() is true for Android, Linux, LinuxBionic, LinuxMusl.
		return os == "android" || os == "linux", true
	case "linux_bionic", "linux_musl":
		return false, true
	case "darwin", "windows":
		return false, true
	case "not_windows":
		return true, true
	case "device":
		return !host, true
	case "host":
		return host, true
	case "vendor", "product", "recovery", "ramdisk", "vendor_ramdisk", "native_bridge":
		return false, true
	case "host_linux":
		return host && os == "linux", true
	case "host_darwin", "host_windows", "host_bionic":
		return false, true
	}
	return false, false
}

// applyProductVars evaluates product_variables blocks for the configured vars.
func (r *resolver) applyProductVars(m, out *parser.Map, path string) error {
	for _, p := range m.Properties {
		bm, ok := p.Value.(*parser.Map)
		if !ok {
			return fmt.Errorf("%s: module %s (%s): property %q: expected map, got %s", r.mod.File, r.mod.Name, r.mod.Type, path+"."+p.Name, p.Value.Type())
		}
		if !truthy(r.cfg.ProductVars[p.Name]) {
			continue
		}
		if err := r.mergeBlock(bm, out, path+"."+p.Name, propVarProps); err != nil {
			return err
		}
	}
	return nil
}

// mergeBlock validates and merges a condition block into dst. A "defaults"
// entry expands the named cc_defaults module into the block.
func (r *resolver) mergeBlock(block, dst *parser.Map, path string, allowed map[string]bool) error {
	for _, p := range block.Properties {
		if ignoredProps[p.Name] {
			if r.ignored == nil {
				r.ignored = map[string]bool{}
			}
			r.ignored[p.Name] = true
			continue
		}
		if p.Name == "static" || p.Name == "shared" {
			bm, ok := p.Value.(*parser.Map)
			if !ok {
				return fmt.Errorf("%s: module %s (%s): unsupported property %q", r.mod.File, r.mod.Name, r.mod.Type, path+"."+p.Name)
			}
			// bp2cmake generates static archives, so only "static" applies.
			if p.Name == "shared" {
				continue
			}
			if err := r.mergeBlock(bm, dst, path+"."+p.Name, allowed); err != nil {
				return err
			}
			continue
		}
		if !allowed[p.Name] {
			return fmt.Errorf("%s: module %s (%s): unsupported property %q", r.mod.File, r.mod.Name, r.mod.Type, path+"."+p.Name)
		}
		if p.Name == "defaults" {
			names, err := r.stringList(p.Value)
			if err != nil {
				return fmt.Errorf("%s: module %s (%s): property %q: %v", r.mod.File, r.mod.Name, r.mod.Type, path+".defaults", err)
			}
			for _, dn := range names {
				dm := r.l.defaultsModule(dn)
				if dm == nil {
					r.missing = append(r.missing, dn)
					r.l.warn("module %s (%s): defaults %q not found in the loaded tree; skipped", r.mod.Name, r.mod.File, dn)
					continue
				}
				var chain []*Module
				if err := r.defaultChain(dm, map[string]bool{}, map[string]bool{}, &chain); err != nil {
					return err
				}
				chain = append(chain, dm)
				for _, cm := range chain {
					for _, cp := range cm.Props {
						if cp.Name == "name" || cp.Name == "defaults" || !allowed[cp.Name] {
							continue
						}
						nv, err := r.resolveExpr(cp.Value, path+"."+cp.Name)
						if err != nil {
							return err
						}
						merged, err := mergeInto(mapGet(dst, cp.Name), nv)
						if err != nil {
							return err
						}
						mapSet(dst, cp.Name, merged)
					}
				}
			}
			continue
		}
		merged, err := mergeInto(mapGet(dst, p.Name), p.Value)
		if err != nil {
			return fmt.Errorf("%s: module %s (%s): property %q: %v", r.mod.File, r.mod.Name, r.mod.Type, path+"."+p.Name, err)
		}
		mapSet(dst, p.Name, merged)
	}
	return nil
}

func truthy(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "0", "false", "no", "off", "release":
		return false
	}
	return true
}

// resolveSelect evaluates a select() expression for cfg.
func isDefaultPattern(e parser.Expression) bool {
	str, ok := e.(*parser.String)
	return ok && str.Value == "__soong_conditions_default__"
}

func (r *resolver) resolveSelect(s *parser.Select, path string) (parser.Expression, error) {
	scope := s.Scope
	if scope == nil {
		scope = parser.NewScope(nil)
	}
	var defaults []*parser.SelectCase
	for _, c := range s.Cases {
		if len(c.Patterns) != len(s.Conditions) {
			return nil, fmt.Errorf("%s: module %s (%s): property %q: select case has %d patterns for %d conditions",
				r.mod.File, r.mod.Name, r.mod.Type, path, len(c.Patterns), len(s.Conditions))
		}
		allDefault := true
		for _, p := range c.Patterns {
			if !isDefaultPattern(p.Value) {
				allDefault = false
				break
			}
		}
		if allDefault {
			defaults = append(defaults, c)
			continue
		}
		caseScope := scope
		match := true
		for i, cond := range s.Conditions {
			pat := c.Patterns[i]
			if isDefaultPattern(pat.Value) {
				// A default pattern in a multi-condition case is a fallback for
				// that condition; only the concrete patterns decide the case.
				continue
			}
			ok, actual, err := r.matchCondition(cond, pat.Value, path)
			if err != nil {
				return nil, err
			}
			if !ok {
				match = false
				break
			}
			if pat.Binding.Name != "" {
				child := parser.NewScope(caseScope)
				if err := child.HandleAssignment(&parser.Assignment{Name: pat.Binding.Name, Assigner: "=", Value: &parser.String{Value: actual}}); err != nil {
					return nil, fmt.Errorf("%s: module %s (%s): property %q: select binding %s: %v", r.mod.File, r.mod.Name, r.mod.Type, path, pat.Binding.Name, err)
				}
				caseScope = child
			}
		}
		if match {
			return r.evalSelectValue(c.Value, caseScope, path)
		}
	}
	if len(defaults) > 0 {
		return r.evalSelectValue(defaults[0].Value, scope, path)
	}
	return nil, fmt.Errorf("%s: module %s (%s): property %q: no select branch matches target %s/%s and there is no default",
		r.mod.File, r.mod.Name, r.mod.Type, path, r.cfg.OS, r.cfg.Arch)
}

func (r *resolver) evalSelectValue(v parser.Expression, scope *parser.Scope, path string) (parser.Expression, error) {
	ev, err := v.Eval(scope)
	if err != nil {
		return nil, fmt.Errorf("%s: module %s (%s): property %q: select value: %v", r.mod.File, r.mod.Name, r.mod.Type, path, err)
	}
	return ev, nil
}

func patternString(v parser.Expression) (string, bool) {
	switch p := v.(type) {
	case *parser.String:
		return p.Value, true
	case *parser.Bool:
		return strconv.FormatBool(p.Value), true
	case *parser.Int64:
		return strconv.FormatInt(p.Value, 10), true
	}
	return "", false
}

// matchCondition reports whether pattern matches cond, and the condition's
// configured value (used for `any @ binding` patterns).
func (r *resolver) matchCondition(cond parser.ConfigurableCondition, pattern parser.Expression, path string) (bool, string, error) {
	var pv string
	isAny := false
	if str, ok := pattern.(*parser.String); ok && str.Value == "__soong_conditions_any__" {
		isAny = true
	} else {
		var ok bool
		pv, ok = patternString(pattern)
		if !ok {
			return false, "", fmt.Errorf("%s: module %s (%s): property %q: unsupported select pattern %s", r.mod.File, r.mod.Name, r.mod.Type, path, pattern.Type())
		}
	}
	args := make([]string, len(cond.Args))
	for i, a := range cond.Args {
		args[i] = a.Value
	}
	var actual string
	var have bool
	switch cond.FunctionName {
	case "soong_config_variable":
		if len(args) != 2 {
			return false, "", fmt.Errorf("%s: module %s (%s): property %q: soong_config_variable takes 2 arguments", r.mod.File, r.mod.Name, r.mod.Type, path)
		}
		if ns, ok := r.cfg.SoongConfig[args[0]]; ok {
			actual, have = ns[args[1]]
		}
	case "product_variable":
		if len(args) != 1 {
			return false, "", fmt.Errorf("%s: module %s (%s): property %q: product_variable takes 1 argument", r.mod.File, r.mod.Name, r.mod.Type, path)
		}
		actual, have = r.cfg.ProductVars[args[0]]
		if !have {
			actual, have = "false", true
		}
	case "release_flag":
		if len(args) != 1 {
			return false, "", fmt.Errorf("%s: module %s (%s): property %q: release_flag takes 1 argument", r.mod.File, r.mod.Name, r.mod.Type, path)
		}
		actual, have = r.cfg.ReleaseFlags[args[0]]
	case "arch":
		if len(args) != 0 {
			return false, "", fmt.Errorf("%s: module %s (%s): property %q: arch() takes no arguments", r.mod.File, r.mod.Name, r.mod.Type, path)
		}
		actual, have = r.cfg.Arch, true
	case "os":
		if len(args) != 0 {
			return false, "", fmt.Errorf("%s: module %s (%s): property %q: os() takes no arguments", r.mod.File, r.mod.Name, r.mod.Type, path)
		}
		if r.cfg.OS == "" || r.cfg.OS == "android" {
			actual, have = "android", true
		} else {
			actual, have = r.cfg.OS, true
		}
	default:
		return false, "", fmt.Errorf("%s: module %s (%s): property %q: unsupported select condition %s", r.mod.File, r.mod.Name, r.mod.Type, path, cond.String())
	}
	if isAny {
		// "any" matches any value the condition has; an unset condition falls
		// through to the default branch.
		return have, actual, nil
	}
	if !have {
		return false, "", nil
	}
	return actual == pv, actual, nil
}

// stringList evaluates a string-list expression.
func (r *resolver) stringList(e parser.Expression) ([]string, error) {
	switch v := e.(type) {
	case *parser.String:
		return []string{v.Value}, nil
	case *parser.List:
		var out []string
		for _, item := range v.Values {
			s, ok := item.(*parser.String)
			if !ok {
				return nil, fmt.Errorf("expected string, got %s", item.Type())
			}
			out = append(out, s.Value)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("expected list of strings, got %s", e.Type())
	}
}

func mapGet(m *parser.Map, name string) parser.Expression {
	if p, ok := m.GetProperty(name); ok {
		return p.Value
	}
	return nil
}

func mapSet(m *parser.Map, name string, v parser.Expression) {
	if p, ok := m.GetProperty(name); ok {
		p.Value = v
		return
	}
	m.Properties = append(m.Properties, &parser.Property{Name: name, Value: v})
}
