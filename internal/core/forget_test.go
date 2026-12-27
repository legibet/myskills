package core

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestForgetProject(t *testing.T) {
	e := setup(t)
	p1 := e.project("one", true)
	p2 := e.project("two", true)
	e.enable(p1, "alpha", EnableOptions{})
	e.enable(p2, "alpha", EnableOptions{})

	userFile := filepath.Join(p1.Root, "keep.txt")
	writeFile(t, userFile, "important\n")

	if err := e.svc.ForgetProject(p1); err != nil {
		t.Fatalf("ForgetProject(p1): %v", err)
	}
	if got := e.lock().Projects; !slices.Equal(got, []string{p2.Root}) {
		t.Fatalf("lock.Projects = %v, want [%s]", got, p2.Root)
	}
	if _, err := os.Stat(userFile); err != nil {
		t.Fatalf("user file in forgotten project was touched: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(p1.Root, ".agents", "skills", "alpha")); err != nil {
		t.Fatalf("placement in forgotten project was touched: %v", err)
	}

	// Idempotent for an already-forgotten project and a no-op for Global.
	if err := e.svc.ForgetProject(p1); err != nil {
		t.Fatalf("second ForgetProject(p1): %v", err)
	}
	if err := e.svc.ForgetProject(Global); err != nil {
		t.Fatalf("ForgetProject(Global): %v", err)
	}
	if got := e.lock().Projects; !slices.Equal(got, []string{p2.Root}) {
		t.Fatalf("lock.Projects = %v, want [%s]", got, p2.Root)
	}
}
