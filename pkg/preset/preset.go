// Package preset names common sets of rules that select the files of a
// project written in one language: the sources and docs to keep, and the
// build artifacts and caches to ignore. The rules are patterns for
// [filter.Filter.Keep] and [filter.Filter.Ignore].
package preset

import (
	"fmt"
	"slices"
	"strings"

	"github.com/i-zaitsev/gitcat/pkg/files"
)

// matcher reports whether a loaded file is generated code. It holds the
// rules of a language that patterns cannot express.
type matcher func(f files.File) bool

// Preset is a set of keep and ignore patterns, and the matchers of
// generated code among the loaded files.
type Preset struct {
	Keep     []string
	Ignore   []string
	matchers []matcher
}

// headerLines is the number of leading lines searched for the markers of
// generated code.
const headerLines = 10

// Option is the preset of one language.
// Language presets store default filtering rules per language, omitting files
// without meaningful information.
type Option int

const (
	Go Option = iota
	Python
	C
	Cpp
)

// names are the names of the options, indexed by option.
var names = []string{"go", "python", "c", "cpp"}

// all is the name that stands for every option in [Parse].
const all = "all"

// All returns every option.
func All() []Option {
	return []Option{Go, Python, C, Cpp}
}

// String returns the name of the option.
func (o Option) String() string {
	return names[o]
}

// New returns the preset with the rules of every option in opts, sorted
// and without duplicates. A file is generated when the matcher of any
// option finds it so. With no options, the preset is empty.
func New(opts ...Option) *Preset {
	var p Preset
	for _, opt := range opts {
		r := one(opt)
		p.Keep = append(p.Keep, r.Keep...)
		p.Ignore = append(p.Ignore, r.Ignore...)
		p.matchers = append(p.matchers, r.matchers...)
	}
	slices.Sort(p.Keep)
	slices.Sort(p.Ignore)
	p.Keep, p.Ignore = slices.Compact(p.Keep), slices.Compact(p.Ignore)
	return &p
}

// Generated reports whether a matcher of the preset finds the loaded file f
// generated. A preset without matchers finds no file generated.
func (p *Preset) Generated(f files.File) bool {
	return slices.ContainsFunc(p.matchers, func(m matcher) bool { return m(f) })
}

// Tests returns the patterns of test files and directories, for
// [filter.Filter.Ignore].
func Tests() []string {
	return []string{"*_test.*", "test_*.*", "conftest.py", "test", "tests", "testdata"}
}

// one returns the rules of the single option opt.
func one(opt Option) *Preset {
	switch opt {
	case Go:
		return &Preset{
			Keep:     []string{".go", "go.mod", ".md"},
			Ignore:   []string{"vendor", "bin"},
			matchers: []matcher{goMatcher},
		}
	case Python:
		return &Preset{
			Keep:     []string{".py", ".pyi", ".md", ".rst", "pyproject.toml"},
			Ignore:   []string{"*.py[cod]", "__pycache__", "*.egg-info", "venv", ".venv", "build", "dist"},
			matchers: []matcher{pythonMatcher},
		}
	case C:
		return &Preset{
			Keep:     []string{".c", ".h", "Makefile", "CMakeLists.txt", ".md"},
			Ignore:   []string{"build", "cmake-build-*", "*.o", "*.a", "*.so"},
			matchers: []matcher{headerMatcher(".c", ".h")},
		}
	case Cpp:
		return &Preset{
			Keep:     []string{".cpp", ".cc", ".hpp", ".h", "Makefile", "CMakeLists.txt", ".md"},
			Ignore:   []string{"build", "cmake-build-*", "*.o", "*.a", "*.so"},
			matchers: []matcher{headerMatcher(".cpp", ".cc", ".hpp", ".h")},
		}
	}
	return &Preset{}
}

// goMatcher finds generated Go files.
func goMatcher(f files.File) bool {
	return f.Ext == ".go" && goGenerated(f.Content)
}

// pythonMatcher finds protobuf modules and Python files with a generated
// header.
func pythonMatcher(f files.File) bool {
	if f.Ext != ".py" && f.Ext != ".pyi" {
		return false
	}
	for _, suffix := range []string{"_pb2.py", "_pb2_grpc.py", "_pb2.pyi"} {
		if strings.HasSuffix(f.Path, suffix) {
			return true
		}
	}
	return generatedHeader(f.Content)
}

// headerMatcher returns a matcher that finds the files with one of exts
// and a generated header.
func headerMatcher(exts ...string) matcher {
	return func(f files.File) bool {
		return slices.Contains(exts, f.Ext) && generatedHeader(f.Content)
	}
}

// goGenerated reports whether the Go source s has the generated code
// comment before its package clause, see https://go.dev/s/generatedcode.
func goGenerated(s string) bool {
	for line := range strings.Lines(s) {
		line = strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(line, "package ") {
			return false
		}
		if rest, ok := strings.CutPrefix(line, "// Code generated "); ok && strings.HasSuffix(rest, " DO NOT EDIT.") {
			return true
		}
	}
	return false
}

// generatedHeader reports whether the first [headerLines] lines of s carry
// a common marker of generated code: "@generated" or "DO NOT EDIT".
func generatedHeader(s string) bool {
	n := 0
	for line := range strings.Lines(s) {
		if n == headerLines {
			break
		}
		if strings.Contains(line, "@generated") || strings.Contains(line, "DO NOT EDIT") {
			return true
		}
		n++
	}
	return false
}

// Names returns the names accepted by [Parse].
func Names() []string {
	return append(slices.Clone(names), all)
}

// Parse returns the options named in value, separated by pipe or comma.
// The name "all" stands for every option. Empty names are skipped.
func Parse(value string) ([]Option, error) {
	var opts []Option
	for item := range strings.FieldsFuncSeq(value, func(r rune) bool { return r == '|' || r == ',' }) {
		name := strings.TrimSpace(item)
		if name == "" {
			continue
		}
		if name == all {
			opts = append(opts, All()...)
			continue
		}
		i := slices.Index(names, name)
		if i < 0 {
			return nil, fmt.Errorf("unknown preset %q: must be one of: %s", name, strings.Join(Names(), ", "))
		}
		opts = append(opts, Option(i))
	}
	return opts, nil
}
