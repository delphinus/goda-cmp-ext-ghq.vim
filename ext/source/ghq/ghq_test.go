package ghq

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/Shougo/goda-cmp.vim/cmp"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCandidates(t *testing.T) {
	got := candidates("github.com/delphinus/cmp-pane")
	want := []string{"github.com", "github.com/delphinus/cmp-pane", "delphinus", "delphinus/cmp-pane", "cmp-pane"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	// A part of two bytes or less is left out, but not the paths.
	got = candidates("x.io/ab/name")
	want = []string{"x.io", "x.io/ab/name", "ab/name", "name"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestNormalizeURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/owner/name.git":    "github.com/owner/name",
		"https://github.com/owner/name":        "github.com/owner/name",
		"ssh://git@ghe.example.com/owner/name": "ghe.example.com/owner/name",
		"git@github.com:owner/name.git":        "github.com/owner/name",
		"https://user@example.com/a/b/c.git/":  "example.com/a/b/c",
		"":                                     "",
	} {
		if got := normalizeURL(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestParseOrigin(t *testing.T) {
	config := `[core]
	url = not-this
[remote "upstream"]
	url = https://example.com/up/stream.git
[remote "origin"]
	fetch = +refs/heads/*:refs/remotes/origin/*
	url = git@github.com:owner/name.git
[branch "main"]
	remote = origin
`
	if got := parseOrigin([]byte(config)); got != "git@github.com:owner/name.git" {
		t.Errorf("got %q", got)
	}
	if got := parseOrigin([]byte("[core]\n\tbare = false\n")); got != "" {
		t.Errorf("no origin: got %q", got)
	}
}

func TestNameOf(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "root")
	if got := nameOf(root, filepath.Join(root, "github.com", "o", "n")); got != "github.com/o/n" {
		t.Errorf("under the root: got %q", got)
	}
	// A repository under another root is named by its origin.
	other := filepath.Join(dir, "other", "plugin")
	write(t, filepath.Join(other, ".git", "config"), "[remote \"origin\"]\n\turl = https://github.com/o/plugin.git\n")
	if got := nameOf(root, other); got != "github.com/o/plugin" {
		t.Errorf("another root: got %q", got)
	}
	// A worktree: .git is a file naming the directory, whose commondir has
	// the config.
	wt := filepath.Join(dir, "other", "worktree")
	gd := filepath.Join(other, ".git", "worktrees", "wt")
	write(t, filepath.Join(wt, ".git"), "gitdir: "+gd+"\n")
	write(t, filepath.Join(gd, "commondir"), "../..\n")
	if got := nameOf(root, wt); got != "github.com/o/plugin" {
		t.Errorf("worktree: got %q", got)
	}
	// No origin: no name.
	bare := filepath.Join(dir, "other", "none")
	write(t, filepath.Join(bare, ".git", "config"), "[core]\n")
	if got := nameOf(root, bare); got != "" {
		t.Errorf("no origin: got %q", got)
	}
}

// fakeGhq writes a command that answers `ghq root` with root and `ghq list
// -p` with the content of the file list, and counts its runs in the file
// count.
func fakeGhq(t *testing.T, root string) (command, list, count string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs sh")
	}
	dir := t.TempDir()
	command = filepath.Join(dir, "ghq")
	list = filepath.Join(dir, "list")
	count = filepath.Join(dir, "count")
	write(t, command, `#!/bin/sh
echo run >> '`+count+`'
case "$1" in
root) echo '`+root+`' ;;
list) cat '`+list+`' ;;
esac
`)
	if err := os.Chmod(command, 0o755); err != nil {
		t.Fatal(err)
	}
	return command, list, count
}

func words(g cmp.Gathered) []string {
	var ws []string
	for _, it := range g.Items {
		ws = append(ws, it.Word)
	}
	return ws
}

func TestGather(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	command, list, count := fakeGhq(t, root)
	write(t, list, filepath.Join(root, "github.com", "a", "one")+"\n"+filepath.Join(root, "github.com", "a", "two")+"\n")
	s := New(Params{Command: command, RefreshInterval: time.Hour})
	g, err := s.Gather(context.Background(), nil, &cmp.Context{Input: "see tw"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"github.com", "github.com/a/one", "a/one", "one", "github.com/a/two", "a/two", "two"}
	if !slices.Equal(words(g), want) || g.Start != len("see ") {
		t.Fatalf("got %q, start %d", words(g), g.Start)
	}
	it := g.Items[slices.Index(words(g), "two")]
	if it.Kind != "Folder" || it.Info != "github.com/a/two" || it.UserData.(Data).Path != filepath.Join(root, "github.com", "a", "two") {
		t.Errorf("got %+v", it)
	}
	// The list is read once (root and list), and used until it is old.
	s.Gather(context.Background(), nil, &cmp.Context{Input: "x"})
	if b, _ := os.ReadFile(count); len(b) != len("run\nrun\n") {
		t.Errorf("ghq ran %q", b)
	}
}

func TestRefresh(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	command, list, _ := fakeGhq(t, root)
	write(t, list, filepath.Join(root, "h", "o", "old")+"\n")
	s := New(Params{Command: command, RefreshInterval: time.Millisecond})
	g, _ := s.Gather(context.Background(), nil, &cmp.Context{Input: "x"})
	if !slices.Contains(words(g), "old") {
		t.Fatalf("got %q", words(g))
	}
	write(t, list, filepath.Join(root, "h", "o", "new")+"\n")
	time.Sleep(5 * time.Millisecond)
	// The old list is used while the new one is read in the background.
	g, _ = s.Gather(context.Background(), nil, &cmp.Context{Input: "x"})
	if !slices.Contains(words(g), "old") {
		t.Fatalf("got %q", words(g))
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		g, _ = s.Gather(context.Background(), nil, &cmp.Context{Input: "x"})
		if slices.Contains(words(g), "new") {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Errorf("the new list was not read: %q", words(g))
}

func TestGatherCanceled(t *testing.T) {
	dir := t.TempDir()
	command := filepath.Join(dir, "ghq")
	write(t, command, "#!/bin/sh\nsleep 5\n")
	os.Chmod(command, 0o755)
	s := New(Params{Command: command})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.Gather(ctx, nil, &cmp.Context{Input: "x"}); err == nil {
		t.Error("want an error")
	}
}

func TestPrefixStart(t *testing.T) {
	for in, want := range map[string]int{"see go-cmp": 4, "設定ab": len("設定"), "a/b": 2, "x ": 2, "": 0} {
		if got := prefixStart(in); got != want {
			t.Errorf("%q: got %d, want %d", in, got, want)
		}
	}
}
