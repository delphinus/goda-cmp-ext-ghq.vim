# goda-cmp-ext-ghq.vim

[日本語](README.ja.md)

> [!NOTE]
> goda-cmp.vim itself is under active development, so the API of this plugin
> may change to follow it.

A source for [goda-cmp.vim](https://github.com/Shougo/goda-cmp.vim) that
completes the names of the repositories managed by
[ghq](https://github.com/x-motemen/ghq).

For `github.com/owner/name`, the candidates are each part of the path
longer than two characters (`github.com`, `owner`, `name`) and the path from
each part to the end (`owner/name`, `github.com/owner/name`), as
[cmp-ghq](https://github.com/delphinus/cmp-ghq) gives.

- The list is read with `ghq list -p` in the background as soon as the
  source is made, when the editor starts, and read again in the background
  when it is older than `RefreshInterval`. The old list is used meanwhile.
- A repository under the primary root of ghq is named by its path under the
  root. One under another root (`ghq.root` can name several) is named by the
  URL of its remote `origin`, read from its `.git/config` (or from the common
  directory of a worktree). No git command is run.
- Everything runs in the process of goda-cmp, so nothing stops the editor. A
  source written in Lua runs these commands from Neovim, and on macOS
  starting a process stops the main loop of Neovim for a few milliseconds
  each time: with a few hundred repositories under other roots, the first
  completion of an editor could stop it for a second.

## Installation

Install it with your plugin manager next to goda-cmp.vim. With
`g:goda#workspace` (goda-pm.vim sets it), `goda#build()` builds your
configuration with the installed plugin. Otherwise, add it to the Go module of
your configuration:

```sh
go get github.com/delphinus/goda-cmp-ext-ghq.vim
```

`ghq` must be in `$PATH` (or set `Command`).

## Configuration

In the `main.go` of your configuration:

```go
import (
	"github.com/Shougo/goda-cmp.vim/cmp"

	"github.com/delphinus/goda-cmp-ext-ghq.vim/ext/source/ghq"
)

func main() {
	b := cmp.New()
	// ...
	b.AddSource(ghq.New(ghq.Params{}))
	b.PatchGlobal(cmp.Config{
		Sources: []string{"around", "buffer", "ghq"},
	})
	b.Main()
}
```

### Params

| Field | Default | Description |
|---|---|---|
| `Command` | `"ghq"` | The command of ghq. |
| `RefreshInterval` | one minute | How long the list is used before it is read again in the background. |
| `Timeout` | ten seconds | Bounds a run of ghq. |

The candidates have the kind `Folder` and the name of the repository as
their info. `ghq.Data` in the UserData of each candidate has the path and the
name of the repository.

## License

MIT, see LICENSE.
