# goda-cmp-ext-ghq.vim

[English](README.md)

> [!NOTE]
> goda-cmp.vim 自体が開発の途中のため、それに合わせてこのプラグインの API も変わることがあります。

[goda-cmp.vim](https://github.com/Shougo/goda-cmp.vim) 用のソース。[ghq](https://github.com/x-motemen/ghq) で管理しているリポジトリの名前を補完する。

`github.com/owner/name` なら、パスの各部分のうち 3 文字以上のもの (`github.com`・`owner`・`name`) と、各部分から末尾までのパス (`owner/name`・`github.com/owner/name`) が候補になる。[cmp-ghq](https://github.com/delphinus/cmp-ghq) と同じ。

- ソースが作られた時点 (エディタの起動時) に、裏で `ghq list -p` を読む。`RefreshInterval` より古くなったら裏で読み直し、そのあいだは古い一覧を使う。
- ghq の主の root の下にあるリポジトリは、root からのパスを名前にする。ほかの root (`ghq.root` は複数書ける) の下にあるものは、`.git/config` (worktree なら本体のディレクトリ) から読んだリモート `origin` の URL を名前にする。git のコマンドは起動しない。
- どれも goda-cmp のプロセスの中で動くので、エディタは止まらない。Lua で書いたソースはこれらのコマンドを Neovim から起動する。macOS では、プロセスを起動するたびに Neovim のメインループが数ミリ秒止まるので、ほかの root に数百のリポジトリがあると、エディタで最初に補完するときに 1 秒ほど止まることがあった。

## インストール

プラグインマネージャで goda-cmp.vim と一緒に入れる。`g:goda#workspace` があれば (goda-pm.vim が設定する)、`goda#build()` は入れたプラグインで設定をビルドする。そうでなければ、設定の Go のモジュールに足す:

```sh
go get github.com/delphinus/goda-cmp-ext-ghq.vim
```

`ghq` が `$PATH` にあること (または `Command` を設定する)。

## 設定

設定の `main.go` で:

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

| フィールド | 既定値 | 説明 |
|---|---|---|
| `Command` | `"ghq"` | ghq のコマンド。 |
| `RefreshInterval` | 1 分 | 一覧を読み直すまで使い続ける時間。過ぎたら裏で読み直す。 |
| `Timeout` | 10 秒 | ghq を 1 回動かすときの上限。 |

候補の kind は `Folder` で、info にはリポジトリの名前が入る。各候補の UserData の `ghq.Data` に、リポジトリのパスと名前がある。

## ライセンス

MIT。LICENSE を参照。
