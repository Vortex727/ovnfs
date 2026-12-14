package checkout

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stencil-hq/ovnfs/api"
)

func TestExplainTrailingSlashAndMixedChildren(t *testing.T) {
	isolateGit(t)
	f := newFixture(t)
	dir := folder(t, map[string]string{
		".gitignore":              "build/cache_sub/\n",
		"build/tracked.txt":       "keep\n",
		"build/cache_sub/obj.o":   "bin\n",
	})
	ctx := context.Background()

	// Missing directory with IsDir=false falls back to name-only classification.
	rName, err := f.reg.Explain(ctx, api.ExplainArgs{Dir: dir, Path: "node_modules"})
	if err != nil {
		t.Fatalf("explain node_modules: %v", err)
	}
	if rName.Exists || rName.Class != "source" {
		t.Fatalf("explain node_modules (name-only) = %+v, want missing source", rName)
	}

	// Missing directory with IsDir=true (from trailing "/") matches builtin cache dir rule.
	rDir, err := f.reg.Explain(ctx, api.ExplainArgs{Dir: dir, Path: "node_modules", IsDir: true})
	if err != nil {
		t.Fatalf("explain node_modules/: %v", err)
	}
	if rDir.Exists || rDir.Class != "cache" {
		t.Fatalf("explain node_modules/ (IsDir) = %+v, want missing cache", rDir)
	}

	// Existing mixed parent dir resolves to source and annotates its cache child class.
	rMixed, err := f.reg.Explain(ctx, api.ExplainArgs{Dir: dir, Path: "build"})
	if err != nil {
		t.Fatalf("explain build: %v", err)
	}
	if !rMixed.Exists || rMixed.Class != "source" {
		t.Fatalf("explain build = %+v, want existing source", rMixed)
	}
	if !slices.Contains(rMixed.MixedChildren, "cache") {
		t.Fatalf("explain build MixedChildren = %v, want to include cache", rMixed.MixedChildren)
	}
}

func TestProtectRefusesApplyUntilAllowed(t *testing.T) {
	isolateGit(t)
	f := newFixture(t)
	dir := folder(t, map[string]string{
		".o2/ovnfs.yml":       "protect:\n  - docs/not-to-do.md\n  - .omp/skills/\n",
		"docs/not-to-do.md":   "original ledger\n",
		".omp/skills/SKILL.md": "original skill\n",
		"src.txt":             "v1\n",
	})
	ctx := context.Background()
	f.newCheckout(dir, "agent1")

	// Agent modifies both a normal file and two protected paths.
	f.put("agent1", "src.txt", "v2\n")
	f.put("agent1", "docs/not-to-do.md", "tampered ledger\n")
	f.put("agent1", ".omp/skills/SKILL.md", "tampered skill\n")

	// Apply must refuse cleanly before touching ANY file in dir.
	if _, err := f.reg.Apply(ctx, api.ApplyArgs{Checkout: "agent1"}); err == nil {
		t.Fatalf("expected protected apply to fail")
	} else if !strings.Contains(err.Error(), "docs/not-to-do.md") || !strings.Contains(err.Error(), ".omp/skills/SKILL.md") {
		t.Fatalf("unexpected error: %v", err)
	}
	gotSrc, err := os.ReadFile(filepath.Join(dir, "src.txt"))
	if err != nil || string(gotSrc) != "v1\n" {
		t.Fatalf("protected refusal wrote src.txt: %q err=%v", gotSrc, err)
	}

	// Explicit AllowProtected=true permits the apply.
	rep, err := f.reg.Apply(ctx, api.ApplyArgs{Checkout: "agent1", AllowProtected: true})
	if err != nil {
		t.Fatalf("apply --allow-protected: %v", err)
	}
	if len(rep.Applied) != 3 {
		t.Fatalf("applied = %+v, want 3 changes", rep.Applied)
	}
	gotLedger, _ := os.ReadFile(filepath.Join(dir, "docs", "not-to-do.md"))
	if string(gotLedger) != "tampered ledger\n" {
		t.Fatalf("ledger after --allow-protected = %q", gotLedger)
	}
}
