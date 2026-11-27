package archtest

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

const canonicalModule = "github.com/stiffis/lazycider"

func goModLines(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	var lines []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		lines = append(lines, strings.TrimSpace(sc.Text()))
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("scan go.mod: %v", err)
	}
	return lines
}

func TestSC07_CanonicalModulePath(t *testing.T) {
	lines := goModLines(t)
	if len(lines) == 0 || lines[0] != "module "+canonicalModule {
		t.Fatalf("go.mod must declare module %s, got %q", canonicalModule, lines)
	}
	pc, _, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	name := runtime.FuncForPC(pc).Name()
	if !strings.HasPrefix(name, canonicalModule+"/internal/archtest.") {
		t.Fatalf("test package path %q is not under %s", name, canonicalModule)
	}
}

func moduleMinor(t *testing.T, lines []string, path string) int {
	t.Helper()
	for _, l := range lines {
		f := strings.Fields(strings.TrimPrefix(l, "require "))
		if len(f) < 2 || f[0] != path {
			continue
		}
		parts := strings.SplitN(strings.TrimPrefix(f[1], "v"), ".", 3)
		if len(parts) != 3 || parts[0] != "0" {
			t.Fatalf("%s has unexpected version %q", path, f[1])
		}
		minor, err := strconv.Atoi(parts[1])
		if err != nil {
			t.Fatalf("%s has unexpected version %q", path, f[1])
		}
		return minor
	}
	t.Fatalf("%s not found in go.mod", path)
	return 0
}

func TestSC04_XSysAtLeastPatchedRelease(t *testing.T) {
	if minor := moduleMinor(t, goModLines(t), "golang.org/x/sys"); minor < 44 {
		t.Fatalf("golang.org/x/sys must be at least v0.44.0, got v0.%d", minor)
	}
}
