package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// These guides use inline Markdown links. Keep the local navigation graph usable offline.
func TestRepositoryGuide(t *testing.T) {
	links := regexp.MustCompile(`\]\(([^)]+)\)`)
	queue := []string{"AGENTS.md"}
	seen := map[string]bool{}
	for len(queue) > 0 {
		file := queue[0]
		queue = queue[1:]
		if seen[file] {
			continue
		}
		seen[file] = true
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("restore the repository guide %s: %v", file, err)
		}
		for _, m := range links.FindAllStringSubmatch(string(b), -1) {
			ref, _, _ := strings.Cut(m[1], "#")
			if ref == "" || strings.HasPrefix(ref, "https://") || strings.HasPrefix(ref, "http://") {
				continue
			}
			target := filepath.Join(filepath.Dir(file), filepath.FromSlash(ref))
			if filepath.IsAbs(ref) || !filepath.IsLocal(target) {
				t.Errorf("%s: keep %q inside the repository", file, m[1])
				continue
			}
			if _, err := os.Stat(target); err != nil {
				t.Errorf("%s: repair link %q: %v", file, m[1], err)
				continue
			}
			if strings.HasSuffix(target, ".md") {
				queue = append(queue, target)
			}
		}
	}
	for _, want := range []string{"README.md", "PLAN.md", "docs/architecture.md", "docs/verification.md"} {
		if !seen[filepath.FromSlash(want)] {
			t.Errorf("link %s from AGENTS.md or a reachable guide", want)
		}
	}
}
