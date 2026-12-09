package obotravel_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// repoFiles returns every file of the repository but the .git folder.
func repoFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if !d.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestRequiredFiles(t *testing.T) {
	for _, name := range []string{"README.md", "LICENSE", "SECURITY.md", "CHANGELOG.md", ".gitignore", "go.mod", ".github/workflows/tests.yml"} {
		if _, err := os.Stat(name); err != nil {
			t.Errorf("missing %s", name)
		}
	}
	license := readFile(t, "LICENSE")
	if !strings.HasPrefix(license, "MIT License") || !strings.Contains(license, "Copyright (c) 2026 OneBookingOnline.com") {
		t.Error("LICENSE is not the MIT text of One Booking Online")
	}
}

var emoji = regexp.MustCompile(`[\x{1F000}-\x{1FAFF}\x{2600}-\x{27BF}\x{FE0F}]`)

func TestNoLongDashesOrEmoji(t *testing.T) {
	for _, f := range repoFiles(t) {
		text := readFile(t, f)
		if strings.ContainsRune(text, '\u2013') || strings.ContainsRune(text, '\u2014') {
			t.Errorf("%s contains an en or em dash", f)
		}
		if emoji.MatchString(text) {
			t.Errorf("%s contains an emoji", f)
		}
	}
}

func TestNoSleepOrRetryLoopInCode(t *testing.T) {
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`time\.Sleep`),
		regexp.MustCompile(`time\.(After|Tick|NewTicker)\(`),
		regexp.MustCompile(`\bfor\s*\{`),
		regexp.MustCompile(`(?i)\b(maxRetries|retryCount|backoff|attempts?)\b`),
		regexp.MustCompile(`goto\s`),
	}
	checked := 0
	for _, f := range repoFiles(t) {
		if !strings.HasSuffix(f, ".go") || strings.HasSuffix(f, "_test.go") {
			continue
		}
		checked++
		text := readFile(t, f)
		for _, p := range patterns {
			if p.MatchString(text) {
				t.Errorf("%s matches %s", f, p)
			}
		}
	}
	if checked < 5 {
		t.Errorf("only %d code files checked", checked)
	}
}

func TestGoModHasNoRequire(t *testing.T) {
	mod := readFile(t, "go.mod")
	if strings.Contains(mod, "require") {
		t.Error("go.mod has a require line: this module uses the standard library only")
	}
	if !strings.Contains(mod, "module github.com/obo-travel/obo-travel-go") {
		t.Error("module path")
	}
	if _, err := os.Stat("go.sum"); err == nil {
		t.Error("go.sum exists")
	}
}

func TestReadmeLinks(t *testing.T) {
	readme := readFile(t, "README.md")
	if n := strings.Count(readme, "onebookingonline.com"); n > 3 {
		t.Errorf("README names the site %d times, at most 3", n)
	}
}

func TestWorkflowHasNoSchedule(t *testing.T) {
	wf := readFile(t, ".github/workflows/tests.yml")
	if strings.Contains(wf, "schedule") || strings.Contains(wf, "cron") {
		t.Error("the workflow must run on push and pull_request only")
	}
	for _, want := range []string{"push:", "pull_request:", "contents: read", "actions/checkout@v5", "container: golang:", `"1.24"`, `"1.25"`} {
		if !strings.Contains(wf, want) {
			t.Errorf("workflow misses %q", want)
		}
	}
}
