// Package ghq is a source "ghq" for goda-cmp.vim that completes the names of
// the repositories managed by ghq: each part of the path of a repository
// (github.com/owner/name gives github.com, owner and name) and the path from
// each part to the end (owner/name, github.com/owner/name).
//
// The list is read with `ghq list -p` in the background when the source is
// made, as the editor starts, and read again in the background when it is
// older than Params.RefreshInterval. A repository under the primary root of
// ghq is named by its path under the root. One under another root (ghq.root
// can name several) is named by the URL of its remote "origin", read from
// its .git/config: no git command is run.
//
// The source runs in the process of goda-cmp, so none of this stops the
// editor. A source written in Lua runs the commands from the editor, and on
// macOS starting a process stops the main loop of Neovim for a few
// milliseconds each time.
package ghq

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Shougo/goda-cmp.vim/cmp"
	"github.com/Shougo/goda.vim/sdk"
)

// Params configures the source.
type Params struct {
	// Command is the command of ghq. Default "ghq".
	Command string
	// RefreshInterval is how long the list is used before it is read again
	// in the background. Default one minute.
	RefreshInterval time.Duration
	// Timeout bounds a run of ghq. Default ten seconds.
	Timeout time.Duration
}

// Data is the UserData of a candidate.
type Data struct {
	// Path is the path of the repository.
	Path string
	// Name is the name of the repository the candidate is a part of, such
	// as github.com/owner/name.
	Name string
}

type source struct {
	p Params

	mu sync.Mutex
	// items are the candidates of the last list read, and at when it was
	// read. loading is closed when the read in progress ends, nil when none
	// is in progress.
	items   []cmp.Item
	at      time.Time
	loaded  bool
	loading chan struct{}
}

// New returns the source "ghq". It starts reading the list in the
// background.
func New(p Params) cmp.Source {
	if p.Command == "" {
		p.Command = "ghq"
	}
	if p.RefreshInterval <= 0 {
		p.RefreshInterval = time.Minute
	}
	if p.Timeout <= 0 {
		p.Timeout = 10 * time.Second
	}
	s := &source{p: p}
	s.mu.Lock()
	s.startLoad()
	s.mu.Unlock()
	return s
}

func (*source) Name() string { return "ghq" }

var wordBefore = regexp.MustCompile(`[A-Za-z0-9_-]*$`)

// prefixStart returns the byte offset in input where the word before the
// cursor starts: ASCII letters, digits, _ and -, as blink.cmp takes a
// keyword.
func prefixStart(input string) int {
	return wordBefore.FindStringIndex(input)[0]
}

// CompletePosition is where the word before the cursor starts.
func (*source) CompletePosition(_ context.Context, _ sdk.Host, c *cmp.Context) int {
	return prefixStart(c.Input)
}

// Gather returns the candidates of the list read last. The first Gather waits
// for the first read; a list older than RefreshInterval is read again in the
// background, and used until the new one is read.
func (s *source) Gather(ctx context.Context, _ sdk.Host, c *cmp.Context) (cmp.Gathered, error) {
	g := cmp.Gathered{Start: prefixStart(c.Input)}
	s.mu.Lock()
	if !s.loaded {
		ch := s.loading
		if ch == nil {
			ch = s.startLoad()
		}
		s.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			return g, context.Cause(ctx)
		}
		s.mu.Lock()
	} else if s.loading == nil && time.Since(s.at) > s.p.RefreshInterval {
		s.startLoad()
	}
	g.Items = slices.Clone(s.items)
	s.mu.Unlock()
	return g, nil
}

// startLoad reads the list in the background. s.mu must be held.
func (s *source) startLoad() chan struct{} {
	ch := make(chan struct{})
	s.loading = ch
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), s.p.Timeout)
		defer cancel()
		items, err := s.load(ctx)
		s.mu.Lock()
		if err == nil {
			s.items, s.at, s.loaded = items, time.Now(), true
		}
		s.loading = nil
		s.mu.Unlock()
		close(ch)
	}()
	return ch
}

// load reads the list of the repositories and makes the candidates.
func (s *source) load(ctx context.Context) ([]cmp.Item, error) {
	root, err := s.run(ctx, "root")
	if err != nil {
		return nil, err
	}
	root = strings.TrimSpace(root)
	list, err := s.run(ctx, "list", "-p")
	if err != nil {
		return nil, err
	}
	var items []cmp.Item
	seen := map[string]bool{}
	for path := range strings.Lines(list) {
		path = strings.TrimRight(path, "\r\n")
		if path == "" {
			continue
		}
		name := nameOf(root, path)
		if name == "" {
			continue
		}
		for _, w := range candidates(name) {
			if seen[w] {
				continue
			}
			seen[w] = true
			items = append(items, cmp.Item{
				Word:     w,
				Kind:     "Folder",
				Info:     name,
				UserData: Data{Path: path, Name: name},
			})
		}
	}
	return items, nil
}

func (s *source) run(ctx context.Context, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, s.p.Command, args...).Output()
	return string(out), err
}

// nameOf returns the name of the repository at path: the path under root, or
// the URL of its remote "origin" for a repository under another root. It is
// empty when there is neither.
func nameOf(root, path string) string {
	if rel, err := filepath.Rel(root, path); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
		return filepath.ToSlash(rel)
	}
	return normalizeURL(originURL(path))
}

// candidates returns the parts of name longer than two bytes, and the path
// from each part to the end, as cmp-ghq does.
func candidates(name string) []string {
	parts := strings.Split(name, "/")
	var ws []string
	for i, part := range parts {
		if len(part) > 2 {
			ws = append(ws, part)
		}
		if i < len(parts)-1 {
			ws = append(ws, strings.Join(parts[i:], "/"))
		}
	}
	return ws
}

// gitDir returns the directory whose config has the remotes of the
// repository at path: .git, or for a worktree, whose .git is a file naming
// its directory, the common directory of the repository.
func gitDir(path string) string {
	dir := filepath.Join(path, ".git")
	fi, err := os.Stat(dir)
	if err != nil {
		return ""
	}
	if fi.IsDir() {
		return dir
	}
	b, err := os.ReadFile(dir)
	if err != nil {
		return ""
	}
	gd, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:")
	if !ok {
		return ""
	}
	gd = strings.TrimSpace(gd)
	if !filepath.IsAbs(gd) {
		gd = filepath.Join(path, gd)
	}
	if c, err := os.ReadFile(filepath.Join(gd, "commondir")); err == nil {
		cd := strings.TrimSpace(string(c))
		if !filepath.IsAbs(cd) {
			cd = filepath.Join(gd, cd)
		}
		return filepath.Clean(cd)
	}
	return gd
}

// originURL returns the URL of the remote "origin" of the repository at
// path, read from its config, or "".
func originURL(path string) string {
	dir := gitDir(path)
	if dir == "" {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(dir, "config"))
	if err != nil {
		return ""
	}
	return parseOrigin(b)
}

var sectionRe = regexp.MustCompile(`^\[\s*remote\s+"origin"\s*\]`)

// parseOrigin returns the url of [remote "origin"] in the text of a git
// config.
func parseOrigin(b []byte) string {
	in := false
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			in = sectionRe.MatchString(line)
			continue
		}
		if !in {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if ok && strings.EqualFold(strings.TrimSpace(k), "url") {
			return strings.Trim(strings.TrimSpace(v), `"`)
		}
	}
	return ""
}

var (
	schemeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)
	userRe   = regexp.MustCompile(`^[^@/]+@`)
	scpRe    = regexp.MustCompile(`^([^/:]+):(.+)$`)
)

// normalizeURL turns the URL of a remote into host/owner/name, as ghq names
// the directories: https://github.com/owner/name.git, ssh://git@host/owner/name
// and git@github.com:owner/name all give host/owner/name.
func normalizeURL(u string) string {
	if u == "" {
		return ""
	}
	u = schemeRe.ReplaceAllString(u, "")
	u = userRe.ReplaceAllString(u, "")
	u = scpRe.ReplaceAllString(u, "$1/$2")
	u = strings.TrimSuffix(strings.TrimSuffix(u, "/"), ".git")
	return u
}

var (
	_ cmp.Source             = (*source)(nil)
	_ cmp.CompletePositioner = (*source)(nil)
)
