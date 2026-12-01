package integration

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

const fixtureVault = "testdata/vault"

type summaryJSON struct {
	Notes int `json:"notes"`
	Links int `json:"links"`
	Tags  int `json:"tags"`
}

type rankedJSON struct {
	Path    string    `json:"path"`
	Inbound int       `json:"inbound"`
	ModTime time.Time `json:"modTime"`
}

type deadEndJSON struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Target string `json:"target"`
}

type reportJSON struct {
	Summary       summaryJSON   `json:"summary"`
	Orphans       []string      `json:"orphans"`
	Stubs         []rankedJSON  `json:"stubs"`
	DeadEnds      []deadEndJSON `json:"deadEnds"`
	Stale         []rankedJSON  `json:"stale"`
	SingletonTags []string      `json:"singletonTags"`
}

func buildGardener(t *testing.T) string {
	t.Helper()
	exe := "gardener"
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	bin := filepath.Join(t.TempDir(), exe)
	build := exec.Command("go", "build", "-o", bin, "./cmd/gardener")
	build.Dir = ".."
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build gardener: %v\n%s", err, out)
	}
	return bin
}

func copyVault(t *testing.T) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "vault")
	now := time.Now()
	staleTimes := map[string]time.Time{
		"stale.md":      time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		"stale-high.md": time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC),
	}
	err := filepath.WalkDir(fixtureVault, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(fixtureVault, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return err
		}
		modTime := now
		if fixed, ok := staleTimes[rel]; ok {
			modTime = fixed
		}
		return os.Chtimes(target, modTime, modTime)
	})
	if err != nil {
		t.Fatalf("copy fixture vault: %v", err)
	}
	return dst
}

func runSuccess(t *testing.T, bin string, args ...string) string {
	t.Helper()
	cmd := exec.Command(bin, args...)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("gardener %s: %v\nstderr:\n%s", strings.Join(args, " "), err, stderr.String())
	}
	if stderr.Len() > 0 {
		t.Errorf("gardener %s wrote to stderr: %s", strings.Join(args, " "), stderr.String())
	}
	return stdout.String()
}

func TestGardenerScansFixtureVault(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test skipped in short mode")
	}
	bin := buildGardener(t)
	vault := copyVault(t)

	var got reportJSON
	out := runSuccess(t, bin, "--json", "--stale-months", "6", "--top", "20", vault)
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("parse JSON output: %v\n%s", err, out)
	}

	if want := (summaryJSON{Notes: 12, Links: 27, Tags: 4}); got.Summary != want {
		t.Errorf("summary = %+v, want %+v", got.Summary, want)
	}
	if want := []string{"orphan.md"}; !reflect.DeepEqual(got.Orphans, want) {
		t.Errorf("orphans = %v, want %v", got.Orphans, want)
	}
	wantStubs := []rankedJSON{{Path: "stub.md", Inbound: 1}}
	if !reflect.DeepEqual(got.Stubs, wantStubs) {
		t.Errorf("stubs = %+v, want %+v", got.Stubs, wantStubs)
	}
	if len(got.Stubs) == 1 && !got.Stubs[0].ModTime.IsZero() {
		t.Errorf("stub modTime = %v, want omitted", got.Stubs[0].ModTime)
	}
	wantDeadEnds := []deadEndJSON{
		{File: "alpha.md", Line: 7, Target: "does-not-exist"},
		{File: "delta.md", Line: 2, Target: "does-not-exist#missing-heading"},
		{File: "epsilon.md", Line: 2, Target: "missing.md"},
	}
	if !reflect.DeepEqual(got.DeadEnds, wantDeadEnds) {
		t.Errorf("deadEnds = %+v, want %+v", got.DeadEnds, wantDeadEnds)
	}
	wantStale := []rankedJSON{
		{Path: "stale-high.md", Inbound: 2, ModTime: time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)},
		{Path: "stale.md", Inbound: 1, ModTime: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)},
	}
	if len(got.Stale) != len(wantStale) {
		t.Fatalf("stale = %+v, want %+v", got.Stale, wantStale)
	}
	for i := range wantStale {
		if got.Stale[i].Path != wantStale[i].Path || got.Stale[i].Inbound != wantStale[i].Inbound {
			t.Errorf("stale[%d] = %+v, want %+v", i, got.Stale[i], wantStale[i])
		}
		if !got.Stale[i].ModTime.Equal(wantStale[i].ModTime) {
			t.Errorf("stale[%d] modTime = %v, want %v", i, got.Stale[i].ModTime, wantStale[i].ModTime)
		}
	}
	if want := []string{"hub", "onlyonce", "visibletag"}; !reflect.DeepEqual(got.SingletonTags, want) {
		t.Errorf("singletonTags = %v, want %v", got.SingletonTags, want)
	}
}

func TestGardenerTopCapsLists(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test skipped in short mode")
	}
	bin := buildGardener(t)
	vault := copyVault(t)

	var got reportJSON
	out := runSuccess(t, bin, "--json", "--top", "1", vault)
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("parse JSON output: %v\n%s", err, out)
	}
	if len(got.Stubs) != 1 || got.Stubs[0].Path != "stub.md" {
		t.Errorf("stubs with --top 1 = %+v, want single stub.md", got.Stubs)
	}
	if len(got.Stale) != 1 || got.Stale[0].Path != "stale-high.md" {
		t.Errorf("stale with --top 1 = %+v, want single stale-high.md first", got.Stale)
	}
}

func TestGardenerPlainOutputHasNoANSI(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test skipped in short mode")
	}
	bin := buildGardener(t)
	vault := copyVault(t)

	out := runSuccess(t, bin, vault)
	if !strings.Contains(out, "Garden Health") {
		t.Errorf("plain output missing report heading:\n%s", out)
	}
	if strings.Contains(out, "\x1b[") {
		t.Errorf("plain (non-TTY) output contains ANSI escape sequences")
	}
}

func TestGardenerFailsOnMissingVault(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test skipped in short mode")
	}
	bin := buildGardener(t)
	missing := filepath.Join(t.TempDir(), "does-not-exist")

	cmd := exec.Command(bin, "--json", missing)
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err == nil {
		t.Fatalf("gardener on missing vault exited 0, want failure")
	}
	if stderr.Len() == 0 {
		t.Errorf("gardener on missing vault wrote nothing to stderr")
	}
}
