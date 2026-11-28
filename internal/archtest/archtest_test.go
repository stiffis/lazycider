package archtest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

const module = canonicalModule + "/"

type file struct {
	rel  string
	pkg  string
	test bool
	ast  *ast.File
	fset *token.FileSet
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func loadFiles(t *testing.T) []file {
	t.Helper()
	root := repoRoot(t)
	var out []file
	for _, top := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
			if err != nil {
				return err
			}
			out = append(out, file{rel: rel, pkg: filepath.ToSlash(filepath.Dir(rel)), test: strings.HasSuffix(rel, "_test.go"), ast: f, fset: fset})
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(out) == 0 {
		t.Fatal("no Go files found")
	}
	return out
}

func match(pattern, pkg string) bool {
	if base, ok := strings.CutSuffix(pattern, "/**"); ok {
		return pkg == base || strings.HasPrefix(pkg, base+"/")
	}
	if base, ok := strings.CutSuffix(pattern, "/*"); ok {
		rest, ok := strings.CutPrefix(pkg, base+"/")
		return ok && !strings.Contains(rest, "/")
	}
	return pattern == pkg
}

func matchAny(patterns []string, pkg string) bool {
	for _, p := range patterns {
		if match(p, pkg) {
			return true
		}
	}
	return false
}

type importRule struct {
	pkg   string
	allow []string
}

func importRules() []importRule {
	domain := []string{"internal/music", "internal/caps"}
	store := append(domain, "internal/safefile", "internal/secret", "internal/i18n", "internal/backend", "internal/text")
	adapter := []string{"internal/backend", "internal/music", "internal/caps", "internal/secret", "internal/clock", "internal/httpx", "internal/text", "internal/safefile"}
	media := []string{"internal/backend", "internal/music", "internal/caps", "internal/httpx", "internal/safefile", "internal/clock", "internal/text"}
	comp := []string{"internal/ui/**", "internal/event", "internal/intent", "internal/music", "internal/caps", "internal/i18n", "internal/clock", "internal/persist", "internal/tui/comp", "internal/text"}
	everything := []string{"internal/**"}
	return []importRule{
		{"internal/caps", nil},
		{"internal/clock", nil},
		{"internal/music", nil},
		{"internal/text", nil},
		{"internal/i18n", nil},
		{"internal/safefile", nil},
		{"internal/archtest", nil},
		{"internal/secret", []string{"internal/safefile"}},
		{"internal/httpx", []string{"internal/secret", "internal/text"}},
		{"internal/backend", []string{"internal/music", "internal/caps", "internal/secret", "internal/clock", "internal/text"}},
		{"internal/backend/*", adapter},
		{"internal/backend/all", []string{"internal/backend/**", "internal/music", "internal/caps"}},
		{"internal/lyrics/**", append(media, "internal/lyrics/**")},
		{"internal/artwork", media},
		{"internal/config", store},
		{"internal/persist", store},
		{"internal/intent", []string{"internal/music", "internal/config"}},
		{"internal/event", []string{"internal/music", "internal/caps", "internal/backend", "internal/artwork", "internal/config", "internal/persist", "internal/i18n", "internal/intent"}},
		{"internal/svc/**", []string{"internal/svc/**", "internal/event", "internal/intent", "internal/backend", "internal/music", "internal/caps", "internal/lyrics", "internal/artwork", "internal/config", "internal/persist", "internal/secret", "internal/clock", "internal/text"}},
		{"internal/term/**", []string{"internal/term/**", "internal/text"}},
		{"internal/ui/**", []string{"internal/ui/**", "internal/music", "internal/caps", "internal/i18n", "internal/artwork", "internal/term/kitty", "internal/term/probe", "internal/text"}},
		{"internal/tui/comp/**", append(comp, "internal/tui/comp/**")},
		{"internal/tui/comp/settings", append(comp, "internal/config")},
		{"internal/tui/pages", append(comp, "internal/tui/comp/**")},
		{"internal/tui", everything},
		{"internal/tui/app", everything},
		{"internal/tui/command", everything},
		{"cmd/lazycider", everything},
	}
}

func ruleFor(pkg string) (importRule, bool) {
	best, found, score := importRule{}, false, -1
	for _, r := range importRules() {
		if !match(r.pkg, pkg) {
			continue
		}
		s := len(r.pkg)
		if !strings.Contains(r.pkg, "*") {
			s += 1000
		}
		if s > score {
			best, found, score = r, true, s
		}
	}
	return best, found
}

func forbiddenInternal(pkg, imp string) bool {
	if match("internal/tui/**", pkg) && !match("internal/tui/comp/**", pkg) && pkg != "internal/tui/pages" {
		adapter := match("internal/backend/*", imp) && !matchAny([]string{"internal/backend/fake", "internal/backend/backendtest"}, imp)
		return adapter && imp != "internal/backend/all" || imp == "internal/backend/all"
	}
	return false
}

type externalRule struct {
	path  string
	allow []string
}

func externalRules() []externalRule {
	ui := []string{"internal/ui/**", "internal/tui", "internal/tui/app", "internal/tui/command", "cmd/lazycider"}
	return []externalRule{
		{"github.com/charmbracelet/bubbletea", []string{"internal/svc/**", "internal/ui/keymap", "internal/ui/lineinput", "internal/tui/**", "cmd/lazycider"}},
		{"github.com/charmbracelet/lipgloss", ui},
		{"github.com/charmbracelet/x/ansi", ui},
		{"github.com/muesli/termenv", append(ui, "internal/tui/comp/comptest")},
		{"github.com/mattn/go-runewidth", []string{"internal/tui"}},
		{"github.com/charmbracelet/x/term", []string{"internal/term/**", "cmd/lazycider"}},
		{"github.com/godbus/dbus/v5", []string{"internal/backend/mpris"}},
	}
}

func stdlib(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}

type violation struct {
	rule string
	rel  string
	line int
	msg  string
}

func exemptions() map[string][]string {
	return map[string][]string{
		"internal/artwork/cache.go":              {"fs", "http-literal"},
		"internal/artwork/display.go":            {"fs"},
		"internal/tui/styles.go":                 {"package-var"},
		"internal/tui/cmds.go":                   {"package-var"},
		"internal/term/kitty/inline.go":          {"package-var"},
		"internal/backend/cider/kinds.go":        {"package-var"},
		"internal/backend/fake/fake.go":          {"image-literal"},
		"internal/backend/backendtest/suites.go": {"image-literal"},
		"internal/tui/comp/comptest/kit.go":      {"image-literal", "kitty-medium"},
	}
}

func exempt(v violation) bool {
	for _, r := range exemptions()[v.rel] {
		if r == v.rule {
			return true
		}
	}
	return false
}

func report(t *testing.T, vs []violation) {
	t.Helper()
	sort.Slice(vs, func(i, j int) bool {
		if vs[i].rel != vs[j].rel {
			return vs[i].rel < vs[j].rel
		}
		return vs[i].line < vs[j].line
	})
	for _, v := range vs {
		if !exempt(v) {
			t.Errorf("%s:%d [%s] %s", v.rel, v.line, v.rule, v.msg)
		}
	}
}

func importName(f *ast.File, path string) string {
	for _, imp := range f.Imports {
		p, _ := strconv.Unquote(imp.Path.Value)
		if p != path {
			continue
		}
		if imp.Name != nil {
			return imp.Name.Name
		}
		return p[strings.LastIndex(p, "/")+1:]
	}
	return ""
}

func line(f file, n ast.Node) int { return f.fset.Position(n.Pos()).Line }

func TestREQ01FS_ImportBoundaries(t *testing.T) {
	var vs []violation
	for _, f := range loadFiles(t) {
		for _, imp := range f.ast.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			at := line(f, imp)
			if path == "os/exec" {
				vs = append(vs, violation{"exec", f.rel, at, "os/exec is banned"})
			}
			if f.test {
				continue
			}
			if rel, ok := strings.CutPrefix(path, module); ok {
				r, found := ruleFor(f.pkg)
				if !found {
					vs = append(vs, violation{"import", f.rel, at, "package " + f.pkg + " has no import rule"})
					continue
				}
				if !matchAny(r.allow, rel) || forbiddenInternal(f.pkg, rel) {
					if !(f.pkg == "internal/tui" && rel == "internal/backend/cider") {
						vs = append(vs, violation{"import", f.rel, at, f.pkg + " may not import " + rel})
					}
				}
				if match("internal/tui/comp/**", f.pkg) || f.pkg == "internal/tui/pages" {
					if rel == "internal/persist" {
						vs = append(vs, persistUses(f)...)
					}
				}
				continue
			}
			if stdlib(path) {
				continue
			}
			allowed, known := false, false
			for _, e := range externalRules() {
				if path == e.path || strings.HasPrefix(path, e.path+"/") {
					known = true
					allowed = matchAny(e.allow, f.pkg)
				}
			}
			if !known || !allowed {
				vs = append(vs, violation{"import", f.rel, at, f.pkg + " may not import " + path})
			}
		}
	}
	report(t, vs)
}

func persistUses(f file) []violation {
	name := importName(f.ast, module+"internal/persist")
	var vs []violation
	ast.Inspect(f.ast, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == name && sel.Sel.Name != "UI" {
			vs = append(vs, violation{"import", f.rel, line(f, sel), "components may use only persist.UI, not persist." + sel.Sel.Name})
		}
		return true
	})
	return vs
}

func fsCalls() map[string]bool {
	m := map[string]bool{}
	for _, n := range []string{"Open", "OpenFile", "OpenRoot", "OpenInRoot", "Create", "CreateTemp", "Mkdir", "MkdirAll", "MkdirTemp", "Rename", "Remove", "RemoveAll", "Chmod", "Chown", "Lchown", "Chtimes", "ReadFile", "WriteFile", "ReadDir", "Symlink", "Link", "Truncate", "Lstat", "Stat", "DirFS", "CopyFS"} {
		m[n] = true
	}
	return m
}

func selector(n ast.Node) (pkg, name string, ok bool) {
	sel, isSel := n.(*ast.SelectorExpr)
	if !isSel {
		return "", "", false
	}
	id, isID := sel.X.(*ast.Ident)
	if !isID {
		return "", sel.Sel.Name, true
	}
	return id.Name, sel.Sel.Name, true
}

func TestREQ01FS_FileSystemCallsOnlyInSafefile(t *testing.T) {
	calls := fsCalls()
	var vs []violation
	for _, f := range loadFiles(t) {
		if f.test || match("internal/safefile", f.pkg) || match("internal/term/**", f.pkg) {
			continue
		}
		osName := importName(f.ast, "os")
		if osName == "" {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			if p, name, ok := selector(n); ok && p == osName && calls[name] {
				vs = append(vs, violation{"fs", f.rel, line(f, n), "os." + name + " outside internal/safefile"})
			}
			return true
		})
	}
	report(t, vs)
}

func TestNET06_RevealOnlyInTheAuthFiles(t *testing.T) {
	allowed := []string{"internal/httpx/auth.go", "internal/backend/mpd/auth.go"}
	var vs []violation
	for _, f := range loadFiles(t) {
		if f.test || f.pkg == "internal/secret" || matchAny(allowed, f.rel) {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				if _, name, ok := selector(c.Fun); ok && name == "Reveal" {
					vs = append(vs, violation{"reveal", f.rel, line(f, c), "Reveal() outside the auth files"})
				}
			}
			return true
		})
	}
	report(t, vs)
}

func setsInsecure(n ast.Node) bool {
	insecure := func(e ast.Expr) bool {
		if id, ok := e.(*ast.Ident); ok {
			return id.Name == "InsecureSkipVerify"
		}
		_, name, ok := selector(e)
		return ok && name == "InsecureSkipVerify"
	}
	switch n := n.(type) {
	case *ast.KeyValueExpr:
		return insecure(n.Key)
	case *ast.AssignStmt:
		for _, l := range n.Lhs {
			if insecure(l) {
				return true
			}
		}
	}
	return false
}

func TestHTTPClientsOnlyFromHTTPX(t *testing.T) {
	var vs []violation
	for _, f := range loadFiles(t) {
		name := importName(f.ast, "net/http")
		ast.Inspect(f.ast, func(n ast.Node) bool {
			if setsInsecure(n) {
				vs = append(vs, violation{"insecure", f.rel, line(f, n), "InsecureSkipVerify is banned"})
			}
			if f.test || name == "" || f.pkg == "internal/httpx" {
				return true
			}
			if lit, ok := n.(*ast.CompositeLit); ok {
				if p, typ, ok := selector(lit.Type); ok && p == name && (typ == "Client" || typ == "Transport") {
					vs = append(vs, violation{"http-literal", f.rel, line(f, lit), "http." + typ + "{ outside internal/httpx"})
				}
			}
			return true
		})
	}
	report(t, vs)
}

func TestNoProcessExecution(t *testing.T) {
	var vs []violation
	for _, f := range loadFiles(t) {
		for _, pkg := range []string{"syscall", "golang.org/x/sys/unix"} {
			name := importName(f.ast, pkg)
			if name == "" {
				continue
			}
			ast.Inspect(f.ast, func(n ast.Node) bool {
				if p, fn, ok := selector(n); ok && p == name && (fn == "Exec" || fn == "ForkExec" || fn == "StartProcess") {
					vs = append(vs, violation{"exec", f.rel, line(f, n), pkg + "." + fn + " is banned"})
				}
				return true
			})
		}
		if name := importName(f.ast, "os"); name != "" {
			ast.Inspect(f.ast, func(n ast.Node) bool {
				if p, fn, ok := selector(n); ok && p == name && fn == "StartProcess" {
					vs = append(vs, violation{"exec", f.rel, line(f, n), "os.StartProcess is banned"})
				}
				return true
			})
		}
	}
	report(t, vs)
}

func TestTERM08_BackgroundQueriesOnlyInMain(t *testing.T) {
	var vs []violation
	for _, f := range loadFiles(t) {
		if f.test || f.pkg == "cmd/lazycider" {
			continue
		}
		lip := importName(f.ast, "github.com/charmbracelet/lipgloss")
		tenv := importName(f.ast, "github.com/muesli/termenv")
		if lip == "" && tenv == "" {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			p, name, ok := selector(n)
			if !ok {
				return true
			}
			if (p == lip && name == "AdaptiveColor") || ((lip != "" || tenv != "") && (name == "HasDarkBackground" || name == "BackgroundColor")) {
				vs = append(vs, violation{"background", f.rel, line(f, n), name + " outside cmd/lazycider"})
			}
			return true
		})
	}
	report(t, vs)
}

func kittyMedium() *regexp.Regexp { return regexp.MustCompile(`(^|[,;G])t=[fts]([,;]|$)`) }

func TestREQ07FS_GraphicsLiteralsOnlyInTheImagePackages(t *testing.T) {
	medium := kittyMedium()
	var vs []violation
	for _, f := range loadFiles(t) {
		if f.test {
			continue
		}
		imagePkg := f.pkg == "internal/ui/image" || f.pkg == "internal/term/kitty"
		ast.Inspect(f.ast, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok {
				return true
			}
			switch lit.Kind {
			case token.STRING, token.CHAR:
				v, err := strconv.Unquote(lit.Value)
				if err != nil {
					return true
				}
				if medium.MatchString(v) {
					vs = append(vs, violation{"kitty-medium", f.rel, line(f, lit), "file-based kitty transmission literal"})
				}
				if !imagePkg && (strings.Contains(v, "\x1b_G") || strings.ContainsRune(v, 0x10eeee)) {
					vs = append(vs, violation{"image-literal", f.rel, line(f, lit), "graphics escape literal outside ui/image and term/kitty"})
				}
			case token.INT:
				if n, err := strconv.ParseInt(lit.Value, 0, 64); err == nil && n == 0x10eeee && !imagePkg {
					vs = append(vs, violation{"image-literal", f.rel, line(f, lit), "placeholder rune literal outside ui/image and term/kitty"})
				}
			}
			return true
		})
	}
	report(t, vs)
}

func TestViewMethodsNeverReadTheClock(t *testing.T) {
	var vs []violation
	for _, f := range loadFiles(t) {
		if f.test {
			continue
		}
		name := importName(f.ast, "time")
		if name == "" {
			continue
		}
		for _, d := range f.ast.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Name.Name != "View" || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if p, sel, ok := selector(n); ok && p == name && (sel == "Now" || sel == "Since" || sel == "Until") {
					vs = append(vs, violation{"view-now", f.rel, line(f, n), "time." + sel + " inside View"})
				}
				return true
			})
		}
	}
	report(t, vs)
}

func immutableInit(f *ast.File, e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	if !ok {
		return false
	}
	p, name, ok := selector(call.Fun)
	if !ok {
		return false
	}
	switch {
	case p == importName(f, "errors") && name == "New":
		return true
	case p == importName(f, "fmt") && name == "Errorf":
		return true
	case p == importName(f, "regexp") && name == "MustCompile":
		return true
	}
	return false
}

func TestNoPackageState(t *testing.T) {
	var vs []violation
	for _, f := range loadFiles(t) {
		if f.test {
			continue
		}
		for _, d := range f.ast.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, s := range gd.Specs {
				vs = append(vs, packageVars(f, s.(*ast.ValueSpec))...)
			}
		}
	}
	report(t, vs)
}

func packageVars(f file, vs *ast.ValueSpec) []violation {
	var out []violation
	for i, n := range vs.Names {
		if n.Name == "_" || (f.rel == "internal/artwork/decode.go" && n.Name == "decodeOne") {
			continue
		}
		if i < len(vs.Values) && immutableInit(f.ast, vs.Values[i]) {
			continue
		}
		out = append(out, violation{"package-var", f.rel, line(f, n), "package-level var " + n.Name})
	}
	return out
}

func TestMPDCommandsAreBuiltOnlyInCmdGo(t *testing.T) {
	var vs []violation
	for _, f := range loadFiles(t) {
		if f.test || f.pkg != "internal/backend/mpd" || filepath.Base(f.rel) == "cmd.go" {
			continue
		}
		name := importName(f.ast, "fmt")
		if name == "" {
			continue
		}
		ast.Inspect(f.ast, func(n ast.Node) bool {
			if p, fn, ok := selector(n); ok && p == name && (strings.HasPrefix(fn, "Sprint") || strings.HasPrefix(fn, "Fprint") || strings.HasPrefix(fn, "Append")) {
				vs = append(vs, violation{"mpd-fmt", f.rel, line(f, n), "fmt." + fn + " outside cmd.go"})
			}
			return true
		})
	}
	report(t, vs)
}

func TestExemptionsAreExactPaths(t *testing.T) {
	rules := map[string]bool{"fs": true, "http-literal": true, "package-var": true, "image-literal": true, "kitty-medium": true}
	clean := regexp.MustCompile(`^internal/[a-z0-9_/]+\.go$`)
	for rel, rs := range exemptions() {
		if !clean.MatchString(rel) || strings.Contains(rel, "..") || strings.HasSuffix(rel, "_test.go") {
			t.Errorf("exemption %q is not one exact source file", rel)
		}
		for _, r := range rs {
			if !rules[r] {
				t.Errorf("%s: rule %q cannot be exempted", rel, r)
			}
		}
	}
}

func TestEveryPackageHasAnImportRule(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range loadFiles(t) {
		if seen[f.pkg] {
			continue
		}
		seen[f.pkg] = true
		if _, ok := ruleFor(f.pkg); !ok {
			t.Errorf("package %s has no import rule", f.pkg)
		}
	}
}

func TestRulesMatchTheirExamples(t *testing.T) {
	cases := []struct {
		pkg, imp string
		ok       bool
	}{
		{"internal/ui/text", "internal/text", true},
		{"internal/ui/layout", "internal/backend", false},
		{"internal/tui/comp/sidebar", "internal/svc/library", false},
		{"internal/tui/comp/settings", "internal/config", true},
		{"internal/tui/comp/home", "internal/config", false},
		{"internal/tui/pages", "internal/tui/comp/home", true},
		{"internal/tui/pages", "internal/svc/library", false},
		{"internal/backend/cider", "internal/backend/mpd", false},
		{"internal/backend/all", "internal/backend/cider", true},
		{"internal/svc/playback", "internal/ui/text", false},
		{"internal/tui/app", "internal/backend/cider", false},
		{"internal/tui/app", "internal/svc/playback", true},
		{"internal/music", "internal/caps", false},
		{"internal/httpx", "internal/secret", true},
	}
	for _, c := range cases {
		r, found := ruleFor(c.pkg)
		got := found && matchAny(r.allow, c.imp) && !forbiddenInternal(c.pkg, c.imp)
		if got != c.ok {
			t.Errorf("%s importing %s: allowed=%v, want %v", c.pkg, c.imp, got, c.ok)
		}
	}
}
