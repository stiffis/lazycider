package archtest

import (
	"bufio"
	"bytes"
	"os"
	"path/filepath"
	"runtime"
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
