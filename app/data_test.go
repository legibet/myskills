package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/legibet/myskills/internal/core"
	"github.com/legibet/myskills/internal/source"
)

func BenchmarkAppRead20Skills10Projects(b *testing.B) {
	tmp, err := filepath.EvalSymlinks(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	home := filepath.Join(tmp, "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		b.Fatal(err)
	}
	b.Setenv("HOME", home)
	b.Setenv("USERPROFILE", home)
	b.Setenv("MYSKILLS_HOME", filepath.Join(home, ".myskills"))
	b.Setenv("CLAUDE_CONFIG_DIR", "")
	b.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	b.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	b.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(home, ".gitconfig"))
	b.Setenv("GIT_AUTHOR_NAME", "Bench")
	b.Setenv("GIT_AUTHOR_EMAIL", "bench@example.com")
	b.Setenv("GIT_COMMITTER_NAME", "Bench")
	b.Setenv("GIT_COMMITTER_EMAIL", "bench@example.com")

	svc, err := core.Open()
	if err != nil {
		b.Fatal(err)
	}

	repoDir := filepath.Join(tmp, "pack")
	if err := os.MkdirAll(repoDir, 0o755); err != nil {
		b.Fatal(err)
	}
	benchGit(b, repoDir, "init", "-q", "-b", "main")
	body := strings.Repeat("Detailed skill documentation paragraph.\n\n", 100)
	extra := strings.Repeat("Reference data line for hashing.\n", 200)
	for i := range 20 {
		name := fmt.Sprintf("skill-%02d", i)
		dir := filepath.Join(repoDir, "skills", name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			b.Fatal(err)
		}
		md := fmt.Sprintf("---\nname: %s\ndescription: Skill %02d description.\nlicense: MIT\n---\n# %s\n\n%s", name, i, name, body)
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(md), 0o644); err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "reference.txt"), []byte(extra), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	benchGit(b, repoDir, "add", "-A")
	benchGit(b, repoDir, "commit", "-q", "-m", "init")

	spec, err := source.Parse((&url.URL{Scheme: "file", Path: filepath.ToSlash(repoDir)}).String())
	if err != nil {
		b.Fatal(err)
	}
	f, err := svc.Fetch(context.Background(), spec)
	if err != nil {
		b.Fatal(err)
	}
	for _, r := range svc.Install(context.Background(), f, f.Candidates) {
		if r.Err != nil {
			b.Fatalf("install %s: %v", r.Candidate.Name, r.Err)
		}
	}
	_ = f.Close()

	lib, err := svc.Library()
	if err != nil {
		b.Fatal(err)
	}
	for i := range 10 {
		projDir := filepath.Join(tmp, fmt.Sprintf("proj-%02d", i))
		if err := os.MkdirAll(projDir, 0o755); err != nil {
			b.Fatal(err)
		}
		sc, err := svc.ProjectScope(projDir)
		if err != nil {
			b.Fatal(err)
		}
		for _, sk := range lib {
			if _, err := svc.Enable(sc, sk, core.EnableOptions{Mode: core.Copy}); err != nil {
				b.Fatalf("enable %s in %s: %v", sk.Path, sc.Root, err)
			}
		}
	}

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		d, err := read(svc)
		if err != nil {
			b.Fatal(err)
		}
		if len(d.lib) != 20 || len(d.places) != 11 {
			b.Fatalf("got %d skills, %d places", len(d.lib), len(d.places))
		}
	}
}

func benchGit(b *testing.B, dir string, args ...string) {
	b.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		b.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}
