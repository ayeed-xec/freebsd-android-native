// Copyright 2026 The freebsd-android-native Authors.
// SPDX-License-Identifier: BSD-2-Clause
//
// CMake generation in the style of aosp/cmake/tier0/bionic/soong-flags.cmake.

package bp

import (
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"freebsd-android-native/tools/bp2cmake/internal/parser"
)

// GenOptions controls path variables and output.
type GenOptions struct {
	// Vars maps the first path component of a source path to a CMake variable
	// (for example "system" -> "AOSP_SYSTEM"). Other paths use DefaultVar.
	Vars       map[string]string
	DefaultVar string
}

func defaultVars() map[string]string {
	return map[string]string{"system": "AOSP_SYSTEM", "external": "AOSP_EXTERNAL"}
}

// PathExpr renders an AOSP-root-relative path as a CMake variable reference.
func (o GenOptions) PathExpr(rel string) string {
	rel = path.Clean(strings.TrimPrefix(filepath.ToSlash(rel), "./"))
	first := strings.SplitN(rel, "/", 2)[0]
	if v, ok := o.Vars[first]; ok {
		return "${" + v + "}/" + strings.TrimPrefix(rel, first+"/")
	}
	def := o.DefaultVar
	if def == "" {
		def = "AOSP_SRC"
	}
	return "${" + def + "}/" + rel
}

// cmakeQuote quotes one CMake argument.
func cmakeQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}

// Generate renders the CMake text for one resolved module.
func (l *Loader) Generate(res *Resolved, cfg *Config, opts GenOptions) (string, error) {
	if opts.Vars == nil {
		opts.Vars = defaultVars()
	}
	g := &gen{l: l, cfg: cfg, r: res, opts: opts, seenSrc: map[string]bool{}, seenDep: map[string]bool{}}
	switch res.Module.Type {
	case "filegroup":
		return g.genFilegroup()
	case "genrule":
		return g.genGenrule()
	case "cc_library_headers":
		return g.genHeaders()
	default:
		return g.genCC()
	}
}

type gen struct {
	l       *Loader
	cfg     *Config
	r       *Resolved
	opts    GenOptions
	seenSrc map[string]bool
	seenDep map[string]bool
	notes   []string
}

func (g *gen) str(name string) string {
	v, ok := g.r.Props.get(name)
	if !ok {
		return ""
	}
	s, ok := v.(*parser.String)
	if !ok {
		g.notes = append(g.notes, fmt.Sprintf("%s is not a string", name))
		return ""
	}
	return s.Value
}

func (g *gen) boolean(name string, def bool) bool {
	v, ok := g.r.Props.get(name)
	if !ok {
		return def
	}
	b, ok := v.(*parser.Bool)
	if !ok {
		g.notes = append(g.notes, fmt.Sprintf("%s is not a bool", name))
		return def
	}
	return b.Value
}

func (g *gen) list(name string) []string {
	v, ok := g.r.Props.get(name)
	if !ok {
		return nil
	}
	exprs := []parser.Expression{v}
	if l, ok := v.(*parser.List); ok {
		exprs = l.Values
	}
	var out []string
	for _, e := range exprs {
		if s, ok := e.(*parser.String); ok {
			out = append(out, s.Value)
		} else {
			g.notes = append(g.notes, fmt.Sprintf("%s contains non-string %s", name, e.Type()))
		}
	}
	return out
}

func (g *gen) srcs(raw []string) ([]string, error) {
	var out []string
	for _, s := range raw {
		if err := g.addSrc(s, &out, map[string]bool{}); err != nil {
			return nil, err
		}
	}
	var excl []string
	for _, s := range g.list("exclude_srcs") {
		excl = append(excl, path.Join(g.r.Module.Dir, s))
	}
	exclSet := map[string]bool{}
	for _, e := range excl {
		exclSet[e] = true
	}
	var res []string
	seen := map[string]bool{}
	for _, p := range out {
		if exclSet[p] || seen[p] {
			continue
		}
		seen[p] = true
		res = append(res, p)
	}
	return res, nil
}

func (g *gen) addSrc(s string, out *[]string, visiting map[string]bool) error {
	if strings.HasPrefix(s, ":") {
		s = strings.TrimPrefix(s, ":")
	}
	if fg, ok := g.l.filegroup(s); ok {
		if visiting[s] {
			return fmt.Errorf("module %s: filegroup cycle at %q", g.r.Module.Name, s)
		}
		visiting[s] = true
		for _, p := range fg.Props {
			if p.Name == "srcs" {
				var names []string
				exprs := []parser.Expression{p.Value}
				if l, ok := p.Value.(*parser.List); ok {
					exprs = l.Values
				}
				for _, e := range exprs {
					if str, ok := e.(*parser.String); ok {
						names = append(names, str.Value)
					}
				}
				for _, n := range names {
					if err := g.addFileOrModule(fg.Dir, n, out, visiting); err != nil {
						return err
					}
				}
			}
		}
		delete(visiting, s)
		return nil
	}
	return g.addFileOrModule(g.r.Module.Dir, s, out, visiting)
}

func (g *gen) addFileOrModule(dir, s string, out *[]string, visiting map[string]bool) error {
	// A genrule named in srcs contributes its outputs.
	for _, m := range g.l.byName[s] {
		if m.Type == "genrule" {
			res, err := g.l.Resolve(m, g.cfg)
			if err != nil {
				return err
			}
			g.r = &Resolved{Module: g.r.Module, Props: g.r.Props, Ignored: g.r.Ignored, Missing: g.r.Missing}
			gr := &gen{l: g.l, cfg: g.cfg, r: res, opts: g.opts, seenSrc: g.seenSrc, seenDep: g.seenDep}
			outs := gr.list("out")
			outName := ""
			if len(outs) > 0 {
				outName = outs[0]
			}
			if outName == "" {
				return fmt.Errorf("module %s: genrule %q has no out", g.r.Module.Name, s)
			}
			*out = append(*out, path.Join(m.Dir, outName))
			return nil
		}
	}
	if strings.ContainsAny(s, "*?[") {
		pattern := filepath.Join(g.l.Root, dir, s)
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return fmt.Errorf("module %s: bad glob %q: %v", g.r.Module.Name, s, err)
		}
		sort.Strings(matches)
		for _, m := range matches {
			rel, err := filepath.Rel(g.l.Root, m)
			if err != nil {
				return err
			}
			*out = append(*out, filepath.ToSlash(rel))
		}
		return nil
	}
	*out = append(*out, path.Join(dir, s))
	return nil
}

// headerDirs resolves the header_libs and export_header_lib_headers of a
// module to their exported include directories.
func (g *gen) headerDirs(names []string, label string) (dirs []string, targets []string, err error) {
	for _, n := range names {
		hm, err := g.l.Find(n)
		if err != nil || hm.Type != "cc_library_headers" {
			g.notes = append(g.notes, fmt.Sprintf("%s %q is not in the loaded tree; passed through as a link target", label, n))
			targets = append(targets, n)
			continue
		}
		hres, err := g.l.Resolve(hm, g.cfg)
		if err != nil {
			return nil, nil, err
		}
		hg := &gen{l: g.l, cfg: g.cfg, r: hres, opts: g.opts, seenSrc: map[string]bool{}, seenDep: map[string]bool{}}
		for _, d := range hg.exportDirs() {
			dirs = append(dirs, d)
		}
		targets = append(targets, n)
	}
	return dirs, targets, nil
}

// exportDirs returns the module's exported include directories as AOSP-relative paths.
func (g *gen) exportDirs() []string {
	var out []string
	for _, d := range g.list("override_export_include_dirs") {
		out = append(out, path.Join(g.r.Module.Dir, d))
	}
	if len(out) == 0 {
		for _, d := range g.list("export_include_dirs") {
			out = append(out, path.Join(g.r.Module.Dir, d))
		}
	}
	return out
}

func (g *gen) localIncludeDirs() []string {
	var out []string
	if len(g.list("local_include_dirs")) > 0 {
		for _, d := range g.list("local_include_dirs") {
			out = append(out, path.Join(g.r.Module.Dir, d))
		}
	} else {
		out = append(out, g.r.Module.Dir)
	}
	return out
}

func (g *gen) deps(shared, static, whole []string) []string {
	var out []string
	add := func(name string) {
		// Soong variant selectors such as libdexfile#impl name the same
		// module; CMake targets use the plain module name.
		if i := strings.IndexByte(name, '#'); i >= 0 {
			name = name[:i]
		}
		if name == "" || g.seenDep[name] {
			return
		}
		g.seenDep[name] = true
		out = append(out, name)
	}
	for _, s := range static {
		add(s)
	}
	for _, s := range whole {
		add(s)
	}
	for _, s := range shared {
		add(s)
	}
	return out
}

const cmakeLicense = `# Copyright (c) 2026 Ayeed Shaikh <Ayeed.AI10@race.reva.edu.in>
#
# SPDX-License-Identifier: BSD-2-Clause
#
# Redistribution and use in source and binary forms, with or without
# modification, are permitted provided that the following conditions
# are met:
# 1. Redistributions of source code must retain the above copyright
#    notice, this list of conditions and the following disclaimer.
# 2. Redistributions in binary form must reproduce the above copyright
#    notice, this list of conditions and the following disclaimer in the
#    documentation and/or other materials provided with the distribution.
#
# THIS SOFTWARE IS PROVIDED BY THE AUTHOR AND CONTRIBUTORS ` + "``AS IS''" + ` AND
# ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
# IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE
# ARE DISCLAIMED.  IN NO EVENT SHALL THE AUTHOR OR CONTRIBUTORS BE LIABLE
# FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
# DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS
# OR SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION)
# HOWEVER CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT
# LIABILITY, OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY
# OUT OF THE USE OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF
# SUCH DAMAGE.
`

func (g *gen) header() string {
	var b strings.Builder
	b.WriteString(cmakeLicense)
	fmt.Fprintf(&b, "#\n# Generated by tools/bp2cmake from %s; do not edit.\n", g.r.Module.File)
	fmt.Fprintf(&b, "# SOONG_MODULE %s (%s), target %s/%s\n", g.r.Module.Name, g.r.Module.Type, g.cfg.OS, g.cfg.Arch)
	if len(g.r.Ignored) > 0 {
		fmt.Fprintf(&b, "# ignored properties: %s\n", strings.Join(g.r.Ignored, " "))
	}
	if len(g.r.Missing) > 0 {
		fmt.Fprintf(&b, "# missing defaults (not in the loaded tree): %s\n", strings.Join(g.r.Missing, " "))
	}
	for _, n := range g.notes {
		fmt.Fprintf(&b, "# note: %s\n", n)
	}
	return b.String()
}

func (g *gen) emitList(b *strings.Builder, key string, vals []string, indent string) {
	if len(vals) == 0 {
		return
	}
	fmt.Fprintf(b, "%s%s\n", indent, key)
	for _, v := range vals {
		fmt.Fprintf(b, "%s\t%s\n", indent, cmakeQuote(v))
	}
}

func (g *gen) genFilegroup() (string, error) {
	var b strings.Builder
	b.WriteString(g.header())
	srcs, err := g.srcs(g.list("srcs"))
	if err != nil {
		return "", err
	}
	fmt.Fprintf(&b, "set(%s_FILES\n", g.r.Module.Name)
	for _, s := range srcs {
		fmt.Fprintf(&b, "\t%s\n", cmakeQuote(g.opts.PathExpr(s)))
	}
	b.WriteString(")\n")
	return b.String(), nil
}

func (g *gen) genGenrule() (string, error) {
	cmd := g.str("cmd")
	out := g.list("out")
	if len(out) != 1 {
		return "", fmt.Errorf("%s: module %s (genrule): unsupported property %q: expected exactly one output, got %d", g.r.Module.File, g.r.Module.Name, "out", len(out))
	}
	var b strings.Builder
	b.WriteString(g.header())
	srcs, err := g.srcs(g.list("srcs"))
	if err != nil {
		return "", err
	}
	outRel := path.Join(g.r.Module.Dir, out[0])
	fmt.Fprintf(&b, "add_custom_command(\n\tOUTPUT %s\n", cmakeQuote(g.opts.PathExpr(outRel)))
	for _, s := range srcs {
		fmt.Fprintf(&b, "\tDEPENDS %s\n", cmakeQuote(g.opts.PathExpr(s)))
	}
	// Translate the supported Soong genrule expansions: $(out), $(in), $(srcs).
	inList := strings.Join(prefixAll(g.opts, srcs), " ")
	outExpr := g.opts.PathExpr(outRel)
	translated := cmd
	translated = strings.ReplaceAll(translated, "$(out)", outExpr)
	translated = strings.ReplaceAll(translated, "$(in)", inList)
	translated = strings.ReplaceAll(translated, "$(srcs)", inList)
	if strings.Contains(translated, "$(") {
		return "", fmt.Errorf("%s: module %s (genrule): unsupported property %q: unsupported command expansion in %q", g.r.Module.File, g.r.Module.Name, "cmd", cmd)
	}
	fmt.Fprintf(&b, "\tCOMMAND /bin/sh -c %s\n", cmakeQuote(translated))
	fmt.Fprintf(&b, "\tWORKING_DIRECTORY %s\n", cmakeQuote(g.opts.PathExpr(g.r.Module.Dir)))
	b.WriteString("\tVERBATIM\n)\n")
	fmt.Fprintf(&b, "add_custom_target(%s ALL DEPENDS %s)\n", g.r.Module.Name, cmakeQuote(g.opts.PathExpr(outRel)))
	return b.String(), nil
}

func prefixAll(opts GenOptions, srcs []string) []string {
	var out []string
	for _, s := range srcs {
		out = append(out, opts.PathExpr(s))
	}
	return out
}

// genruleIncludeDirs resolves genrule modules named in generated_headers or
// export_generated_headers to the directories that hold their outputs.
func (g *gen) genruleIncludeDirs(names []string, label string) (dirs []string, targets []string, err error) {
	for _, n := range names {
		mod, err := g.l.Find(n)
		if err != nil {
			g.notes = append(g.notes, fmt.Sprintf("%s %q is not in the loaded tree; skipped", label, n))
			continue
		}
		if mod.Type != "genrule" {
			g.notes = append(g.notes, fmt.Sprintf("%s %q is a %s, not a genrule; skipped", label, n, mod.Type))
			continue
		}
		gres, err := g.l.Resolve(mod, g.cfg)
		if err != nil {
			return nil, nil, err
		}
		gg := &gen{l: g.l, cfg: g.cfg, r: gres, opts: g.opts, seenSrc: map[string]bool{}, seenDep: map[string]bool{}}
		exported := append([]string{}, gg.list("export_include_dirs")...)
		exported = append(exported, gg.list("export_system_include_dirs")...)
		if len(exported) == 0 {
			dirs = append(dirs, mod.Dir)
		} else {
			for _, d := range exported {
				dirs = append(dirs, path.Join(mod.Dir, d))
			}
		}
		targets = append(targets, n)
	}
	return dirs, targets, nil
}

func (g *gen) genHeaders() (string, error) {
	var b strings.Builder
	b.WriteString(g.header())
	fmt.Fprintf(&b, "add_library(%s INTERFACE)\n", g.r.Module.Name)
	dirs := g.exportDirs()
	for _, d := range g.list("export_system_include_dirs") {
		dirs = append(dirs, path.Join(g.r.Module.Dir, d))
	}
	gdirs, _, err := g.genruleIncludeDirs(g.list("export_generated_headers"), "export_generated_headers")
	if err != nil {
		return "", err
	}
	dirs = append(dirs, gdirs...)
	if len(dirs) > 0 {
		fmt.Fprintf(&b, "target_include_directories(%s INTERFACE\n", g.r.Module.Name)
		for _, d := range mapSlice(dedupePaths(dirs), g.opts.PathExpr) {
			fmt.Fprintf(&b, "\t%s\n", cmakeQuote(d))
		}
		b.WriteString(")\n")
	}
	return b.String(), nil
}

func (g *gen) genCC() (string, error) {
	if !g.boolean("enabled", true) {
		return g.header() + fmt.Sprintf("# module %s is disabled for this configuration\n", g.r.Module.Name), nil
	}
	raw := g.list("srcs")
	for _, gs := range g.list("generated_sources") {
		raw = append(raw, gs)
	}
	srcs, err := g.srcs(raw)
	if err != nil {
		return "", err
	}
	var srcExprs []string
	for _, s := range srcs {
		srcExprs = append(srcExprs, g.opts.PathExpr(s))
	}

	flags := g.list("cflags")
	flags = append(flags, g.list("asflags")...)
	conly := g.list("conlyflags")
	cpp := g.list("cppflags")
	if !g.boolean("exceptions", true) {
		cpp = append(cpp, "-fno-exceptions")
	}
	includes := g.localIncludeDirs()
	includes = append(includes, g.list("include_dirs")...)
	includes = append(includes, g.list("system_include_dirs")...)

	shared := g.list("shared_libs")
	static := g.list("static_libs")
	whole := g.list("whole_static_libs")
	headerLibs := g.list("header_libs")
	exportHeaderLibs := g.list("export_header_lib_headers")

	hdrDirs, hdrTargets, err := g.headerDirs(headerLibs, "header_libs")
	if err != nil {
		return "", err
	}
	eHdrDirs, eHdrTargets, err := g.headerDirs(exportHeaderLibs, "export_header_lib_headers")
	if err != nil {
		return "", err
	}
	genHdrDirs, genHdrTargets, err := g.genruleIncludeDirs(g.list("generated_headers"), "generated_headers")
	if err != nil {
		return "", err
	}
	expGenHdrDirs, expGenHdrTargets, err := g.genruleIncludeDirs(g.list("export_generated_headers"), "export_generated_headers")
	if err != nil {
		return "", err
	}
	includes = append(includes, hdrDirs...)
	includes = append(includes, eHdrDirs...)
	includes = append(includes, genHdrDirs...)
	includes = dedupePaths(includes)

	exportDirs := g.exportDirs()
	for _, d := range eHdrDirs {
		exportDirs = append(exportDirs, d)
	}
	for _, d := range expGenHdrDirs {
		exportDirs = append(exportDirs, d)
	}
	exportDirs = dedupePaths(exportDirs)
	exportSys := dedupePaths(g.list("export_system_include_dirs"))

	deps := g.deps(shared, static, whole)
	for _, t := range hdrTargets {
		deps = append(deps, g.deps([]string{t}, nil, nil)...)
	}
	for _, t := range eHdrTargets {
		deps = append(deps, g.deps([]string{t}, nil, nil)...)
	}
	for _, t := range g.list("export_static_lib_headers") {
		deps = append(deps, g.deps([]string{t}, nil, nil)...)
	}
	for _, t := range g.list("export_shared_lib_headers") {
		deps = append(deps, g.deps([]string{t}, nil, nil)...)
	}
	for _, t := range genHdrTargets {
		deps = append(deps, g.deps([]string{t}, nil, nil)...)
	}
	for _, t := range expGenHdrTargets {
		deps = append(deps, g.deps([]string{t}, nil, nil)...)
	}

	name := g.r.Module.Name
	mtype := g.r.Module.Type
	isStatic := mtype == "cc_library" || mtype == "cc_library_static" || mtype == "art_cc_library" || mtype == "art_cc_library_static"
	isShared := mtype == "cc_library_shared" || mtype == "art_cc_library_shared"
	isObject := mtype == "cc_object"
	isExe := mtype == "cc_binary" || mtype == "art_cc_binary" || mtype == "cc_test"

	var b strings.Builder
	b.WriteString(g.header())

	soongArgs := []string{}
	if cstd := g.str("c_std"); cstd != "" {
		soongArgs = append(soongArgs, "C_STD", cstd)
	}
	if cppstd := g.str("cpp_std"); cppstd != "" {
		soongArgs = append(soongArgs, "CPP_STD", cppstd)
	}
	if g.boolean("rtti", false) {
		soongArgs = append(soongArgs, "RTTI")
	}
	if g.boolean("allow_undefined_symbols", false) {
		soongArgs = append(soongArgs, "ALLOW_UNDEFINED")
	}
	if isObject {
		soongArgs = append(soongArgs, "CC_OBJECT")
	}
	if mtype == "cc_test" {
		soongArgs = append(soongArgs, "TEST")
	}

	emitFlags := func(b *strings.Builder) {
		g.emitList(b, "FLAGS", flags, "\t")
		g.emitList(b, "CONLYFLAGS", conly, "\t")
		g.emitList(b, "CPPFLAGS", cpp, "\t")
		g.emitList(b, "INCLUDES", mapSlice(includes, g.opts.PathExpr), "\t")
	}

	if isStatic {
		fmt.Fprintf(&b, "aosp_library(%s\n", name)
		g.emitList(&b, "SRCS", srcExprs, "\t")
		emitFlags(&b)
		if len(soongArgs) > 0 {
			fmt.Fprintf(&b, "\tSOONG %s\n", strings.Join(soongArgs, " "))
		}
		b.WriteString(")\n")
	} else {
		kind := "OBJECT"
		if isShared {
			kind = "SHARED"
		}
		if isExe {
			kind = ""
		}
		if isExe {
			fmt.Fprintf(&b, "add_executable(%s\n", name)
		} else {
			fmt.Fprintf(&b, "add_library(%s %s\n", name, kind)
		}
		for _, s := range srcExprs {
			fmt.Fprintf(&b, "\t%s\n", cmakeQuote(s))
		}
		b.WriteString(")\n")
		if len(soongArgs) > 0 {
			fmt.Fprintf(&b, "soong_cc(%s %s)\n", name, strings.Join(soongArgs, " "))
		} else {
			fmt.Fprintf(&b, "soong_cc(%s)\n", name)
		}
		fmt.Fprintf(&b, "soong_system_includes(%s \"${CXX_INCLUDE}\")\n", name)
		if len(includes) > 0 {
			fmt.Fprintf(&b, "target_include_directories(%s PRIVATE\n", name)
			for _, d := range mapSlice(includes, g.opts.PathExpr) {
				fmt.Fprintf(&b, "\t%s\n", cmakeQuote(d))
			}
			b.WriteString(")\n")
		}
		fmt.Fprintf(&b, "target_compile_options(%s PRIVATE\n", name)
		fmt.Fprintf(&b, "\t\"$<$<COMPILE_LANGUAGE:C,CXX>:%s>\"\n", strings.Join(flags, ";"))
		fmt.Fprintf(&b, "\t\"$<$<COMPILE_LANGUAGE:C>:%s>\"\n", strings.Join(conly, ";"))
		fmt.Fprintf(&b, "\t\"$<$<COMPILE_LANGUAGE:CXX>:%s>\"\n", strings.Join(cpp, ";"))
		b.WriteString(")\n")
	}

	if len(exportDirs) > 0 {
		fmt.Fprintf(&b, "target_include_directories(%s PUBLIC\n", name)
		for _, d := range mapSlice(exportDirs, g.opts.PathExpr) {
			fmt.Fprintf(&b, "\t%s\n", cmakeQuote(d))
		}
		b.WriteString(")\n")
	}
	if len(exportSys) > 0 {
		fmt.Fprintf(&b, "target_include_directories(%s SYSTEM INTERFACE\n", name)
		for _, d := range mapSlice(exportSys, g.opts.PathExpr) {
			fmt.Fprintf(&b, "\t%s\n", cmakeQuote(d))
		}
		b.WriteString(")\n")
	}

	vs := g.str("version_script")
	if vs != "" {
		vsRel := path.Join(g.r.Module.Dir, vs)
		if isShared || isExe {
			fmt.Fprintf(&b, "target_link_options(%s PRIVATE %s)\n", name, cmakeQuote("-Wl,--version-script="+g.opts.PathExpr(vsRel)))
		} else {
			fmt.Fprintf(&b, "# version script (not applied to a static library): %s\n", g.opts.PathExpr(vsRel))
		}
	}
	if isShared || isExe {
		ldflags := g.list("ldflags")
		if len(ldflags) > 0 {
			fmt.Fprintf(&b, "target_link_options(%s PRIVATE\n", name)
			for _, f := range ldflags {
				fmt.Fprintf(&b, "\t%s\n", cmakeQuote(f))
			}
			b.WriteString(")\n")
		}
	}

	if len(deps) > 0 {
		sep := "INTERFACE"
		if isExe {
			sep = "PRIVATE"
		}
		fmt.Fprintf(&b, "target_link_libraries(%s %s\n", name, sep)
		for _, d := range deps {
			fmt.Fprintf(&b, "\t%s\n", d)
		}
		b.WriteString(")\n")
	}
	return b.String(), nil
}

func dedupePaths(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range in {
		p = path.Clean(p)
		if p == "." || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	return out
}

func mapSlice(in []string, f func(string) string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = f(s)
	}
	return out
}
