# dotfiles

My config.

## Layout

- **`.bashrc`/`.zshrc`, `.tmux.conf`** - shell and TMUX config.
- **`nvim/`** - Neovim config (`init.lua` + `lua/` for plugins and options).
- **`bin/`** - scripts I use day-to-day. `tms` for TMUX worktree sessions, `claudes` for Claude Code session picking, and `codexes` for Codex pane picking.
- **`claude/`** - Claude Code settings, hooks, and statusline.
- **`macOS/`** - Mac-specific bits: Ghostty (terminal), Aerospace (window manager), and a few Library files.

## Install

Link the scripts onto `PATH` (`~/.local/bin` is on it via `.zshrc`, and tmux popups inherit it) and install the Claude hook that `claudes` uses for pending detection:

```sh
for f in bin/*; do ln -sfn "$PWD/$f" ~/.local/bin/; done
mkdir -p ~/.claude/hooks && ln -sfn "$PWD/claude/hooks/state-track.sh" ~/.claude/hooks/
ln -sfn "$PWD/claude/statusline-command.sh" ~/.claude/
cp claude/settings.json ~/.claude/settings.json
brew install fzf jq go node
ln -sfn "$PWD/nvim" ~/.config/nvim
nvim --headless +qa                     # first launch installs plugins (at latest, rewriting the lockfile)
git checkout nvim/lazy-lock.json        # put the pinned versions back
nvim --headless "+Lazy! restore" "+MasonToolsInstallSync" +qa
```

The lockfile reset matters: latest `nvim-treesitter` drops the `configs` module that `treesitter.lua` uses.

`~/.claude/settings.json` is a copy rather than a symlink so Claude Code can write to it freely; copy changes you want to keep back into `claude/settings.json`.

## Workflow

One TMUX session per git worktree. Each session has the same windows:

1. **`nvim`** - code.
2. **`term`** - terminal stuff (git, builds, etc.).
3. **`claude`** - Claude Code.
4. **`...`** - free-for-all.

Navigate between windows using Aerospace (`Opt+<key>` to switch window/workspace).

### tms

Branch-per-worktree workflow. Main checkouts live in `~/projects/<repo>`; feature worktrees live in `~/worktrees/<repo>/<branch>`. `tms` (bound to `Ctrl+Space`) is an fzf picker over every worktree across every repo - pick one to attach, or type `<repo>/<branch>` into the prompt to spin up a new worktree and session on the fly.

```
● projects  example-project-1
○ projects  dotfiles
○ worktrees example-project-1/feature-a
◌ worktrees example-project-1/feature-b
```

`●` attached, `○` detached, `◌` no session yet.

### claudes

Same idea but for Claude Code instances. `claudes` (bound to `Opt+/`) lists every running `claude` process across all tmux panes, sorted by who's waiting on me. Pick one and you're switched to its pane.

```
? dotfiles                      pending  claude
▶ example-project-1             running  claude
✓ example-project-1/feature-a   idle     claude
```

`?` blocked on me, `▶` running, `✓` idle.

### codexes

To use `codexes` with `Opt+/`, change `claudes` to `codexes` in the popup binding in `.tmux.conf`. `codexes` lists tmux panes whose foreground command is `codex`. Pick one and you're switched to its pane. The picker refreshes every second, previews the pane's scrollback, and supports Tab completion of project/worktree names. Separate columns show the state, tmux session, window number, pane number within that window, and Codex session name (as shown in `/resume`), or `—` when unavailable.

```
STATE       TMUX SESSION                  WINDOW  PANE  SESSION NAME
? question  dotfiles                           3     1  Review picker layout
▶ running   example-project-1                  3     1  Fix startup error
✓ idle      example-project-1/feature-a        3     1  Add search filters
```

States come from the existing local Codex app-server daemon: `? question` or `? approval` when waiting for input, `▶ running`, `✓ idle`, and `! error`. Waiting panes sort first, followed by errors, running panes, idle panes, and `~ unknown`.

The picker matches loaded threads using a thread ID in the pane title when available, otherwise a unique thread name and working directory. It falls back to the directory only when exactly one Codex pane and one loaded thread use it. Ambiguous matches and unavailable daemons show `unknown`. State tracking requires threads loaded in the shared daemon; it cannot query a separate `--no-daemon` instance. It never starts or resumes threads and does not include Codex instances outside tmux.

Go 1.25+ is required for the first run, which builds the state helper and downloads its WebSocket dependency. The executable is cached under `${XDG_CACHE_HOME:-~/.cache}/codexes/` and rebuilt automatically when its source changes. No Codex hooks or configuration changes are needed.
