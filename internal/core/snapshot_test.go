package core

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/legibet/myskills/internal/agent"
)

func TestSnapshotMatchesIndividualReads(t *testing.T) {
	e := setup(t)
	if err := e.svc.AddAgent(agent.Agent{ID: "twin", Name: "Twin", Project: ".agents/skills"}); err != nil {
		t.Fatal(err)
	}

	p1 := e.project("proj-a", true)
	p2 := e.project("proj-b", false)
	// Share .claude/skills with .agents/skills in p2 via a parent symlink.
	mkdirAll(t, filepath.Join(p2.Root, ".agents"))
	symlink(t, ".agents", filepath.Join(p2.Root, ".claude"))

	// Global: link + broken link + unmanaged entry.
	e.enable(Global, "alpha", EnableOptions{Mode: Link})
	brokenTarget := filepath.Join(e.svc.paths.Skills, "gone")
	symlink(t, brokenTarget, filepath.Join(e.home, ".agents", "skills", "gone"))
	writeFile(t, filepath.Join(e.home, ".agents", "skills", "unmanaged", "SKILL.md"), "other")

	// p1: outdated copy (after editing library) and modified copy.
	e.enable(p1, "alpha", EnableOptions{Mode: Copy})
	e.enable(p1, "beta", EnableOptions{Mode: Copy})
	// p2: copies of alpha and beta in shared agent dir.
	e.enable(p2, "alpha", EnableOptions{Mode: Copy})
	e.enable(p2, "beta", EnableOptions{Mode: Link})

	// Modify p1's beta copy in place.
	p1StatusBefore := e.status(p1)
	for _, en := range p1StatusBefore.Enablements {
		if en.Skill == "beta" {
			writeFile(t, filepath.Join(en.Placements[0].Path, "local.txt"), "edited")
		}
	}
	// Edit alpha in the library so copies of alpha in both p1 and p2 are outdated.
	writeFile(t, filepath.Join(e.libDir("alpha"), "extra.md"), "updated in library")

	snap, err := e.svc.Snapshot()
	if err != nil {
		t.Fatal(err)
	}

	wantLib, err := e.svc.Library()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(snap.Library, wantLib) {
		t.Errorf("Snapshot.Library mismatch:\ngot  %+v\nwant %+v", snap.Library, wantLib)
	}

	wantAgents, err := e.svc.Agents()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(snap.Agents, wantAgents) {
		t.Errorf("Snapshot.Agents mismatch:\ngot  %+v\nwant %+v", snap.Agents, wantAgents)
	}

	cfg, err := e.svc.Config()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(snap.Defaults, cfg.DefaultAgents()) {
		t.Errorf("Snapshot.Defaults = %v, want %v", snap.Defaults, cfg.DefaultAgents())
	}

	wantScopes, err := e.svc.Scopes()
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Scopes) != len(wantScopes) {
		t.Fatalf("len(Snapshot.Scopes) = %d, want %d", len(snap.Scopes), len(wantScopes))
	}

	var sawOutdated, sawModified, sawBroken, sawOther bool
	for i, sc := range wantScopes {
		got := snap.Scopes[i]
		if got.Scope != sc {
			t.Errorf("scope[%d] = %v, want %v", i, got.Scope, sc)
		}
		if got.Err != nil {
			t.Fatalf("scope %v unexpected error: %v", sc, got.Err)
		}
		wantStatus, err := e.svc.Status(sc)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(clearFileInfo(got.Status), clearFileInfo(wantStatus)) {
			t.Errorf("scope %v status mismatch:\ngot  %+v\nwant %+v", sc, got.Status, wantStatus)
		}
		wantDirs, err := e.svc.AgentDirs(sc)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got.Dirs, wantDirs) {
			t.Errorf("scope %v dirs mismatch:\ngot  %+v\nwant %+v", sc, got.Dirs, wantDirs)
		}
		if len(got.Status.Broken) > 0 {
			sawBroken = true
		}
		if len(got.Status.Others) > 0 {
			sawOther = true
		}
		for _, en := range got.Status.Enablements {
			if en.Outdated() {
				sawOutdated = true
			}
			if en.Modified() {
				sawModified = true
			}
		}
	}
	if !sawOutdated || !sawModified || !sawBroken || !sawOther {
		t.Errorf("coverage flags: outdated=%v modified=%v broken=%v other=%v", sawOutdated, sawModified, sawBroken, sawOther)
	}
}

func TestAgentDirsReadsOnlyConfig(t *testing.T) {
	e := newEnv(t)
	// Corrupt lock.json so any call that loads lock.json would fail.
	writeFile(t, e.svc.paths.Lock, "{not valid json")
	dirs, err := e.svc.AgentDirs(Global)
	if err != nil {
		t.Fatalf("AgentDirs failed with corrupt lock.json: %v", err)
	}
	if len(dirs) == 0 {
		t.Fatal("AgentDirs returned no directories")
	}
	// Verify Snapshot still surfaces the corrupt lock.json error.
	if _, err := e.svc.Snapshot(); err == nil {
		t.Error("Snapshot succeeded despite corrupt lock.json")
	}
	_ = os.Remove(e.svc.paths.Lock)
}

func TestCopyHashCacheSingleflight(t *testing.T) {
	var cache copyHashCache
	var calls atomic.Int32
	start := make(chan struct{})
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			<-start
			h, err := cache.get("alpha", func() (string, error) {
				calls.Add(1)
				return "v1:abc", nil
			})
			if err != nil || h != "v1:abc" {
				t.Errorf("got (%q, %v), want (v1:abc, nil)", h, err)
			}
		})
	}
	close(start)
	wg.Wait()
	if got := calls.Load(); got != 1 {
		t.Errorf("compute called %d times for same key, want 1", got)
	}

	wantErr := errors.New("boom")
	var errCalls atomic.Int32
	for range 4 {
		_, err := cache.get("broken", func() (string, error) {
			errCalls.Add(1)
			return "", wantErr
		})
		if !errors.Is(err, wantErr) {
			t.Errorf("got err %v, want %v", err, wantErr)
		}
	}
	if got := errCalls.Load(); got != 1 {
		t.Errorf("error compute called %d times, want 1", got)
	}
}

func clearFileInfo(st Status) Status {
	clearPlacements := func(ps []Placement) []Placement {
		if ps == nil {
			return nil
		}
		out := make([]Placement, len(ps))
		for i, p := range ps {
			p.info = nil
			out[i] = p
		}
		return out
	}
	st.Broken = clearPlacements(st.Broken)
	st.Others = clearPlacements(st.Others)
	if st.Enablements != nil {
		en := make([]Enablement, len(st.Enablements))
		for i, e := range st.Enablements {
			e.Placements = clearPlacements(e.Placements)
			en[i] = e
		}
		st.Enablements = en
	}
	return st
}
