# paddock

Separate Claude accounts for work, personal and clients, switched by folder, in terminal and Claude Desktop.
paddock never touches your credentials and never modifies Claude.

![paddock demo: profiles per folder, statusline usage, Desktop launcher](docs/demo.gif)

## Quickstart

```bash
npm install -g paddockcli                # any platform with Node
# or:  brew install ojuan19/tap/paddock  # macOS / Linux Homebrew
paddock init                             # adopt your existing ~/.claude/ as 'personal'
paddock add work --color amber           # blank profile; you'll log in on first use
cd ~/work && paddock link work           # bind this dir; auto-installs shell hook on first link
paddock desktop work                     # macOS: a "Claude work" launcher for Claude Desktop
```

Now `cd ~/work && claude` uses your work account; `cd` anywhere else falls back to personal. The statusline at the bottom of Claude tells you which is active.

## What you get

- **Auto-switch on `cd`.** A shell hook (bash, zsh, fish; powershell experimental) picks the profile for the current folder.
- **A colored statusline with usage.** Inside Claude Code you see `[work] 5h 42% 7d 18%`, colored by how close you are to the limit, with time to reset once you pass 80%. paddock only reads the JSON that Claude Code already sends to statuslines. No login, no token access, no network calls. Set `PADDOCK_STATUSLINE_USAGE=0` to show just the profile name.
- **Claude Desktop profiles (macOS).** `paddock desktop <name>` creates a launcher app so each account has its own Desktop window and sign-in.

  ![One Claude Desktop launcher per account, running side by side](docs/desktop.png)

- **`--json` for scripts.** `paddock list --json` and `paddock which --json` print stable machine-readable output with no color codes.
- **`paddock doctor`.** Checks the install, profiles, links and Desktop launchers, and repairs safe issues with `--fix`.

## Not an account rotator

paddock is for keeping separate accounts separate: your employer's, your clients', your own. It is not meant for rotating accounts to get around usage limits, which can violate Anthropic's terms.

## Examples

### Set up two accounts

```console
$ paddock init
Imported ~/.claude/ as profile 'personal' (blue, default)

$ paddock add work --from ~/.claude-work --color amber
Created profile 'work' (amber)
Imported config from ~/.claude-work

$ cd ~/work && paddock link work
Linked work
  /Users/you/work
Shell auto-switch not installed. Add to ~/.zshrc? [Y/n] y
Added paddock hook to ~/.zshrc. Run `source ~/.zshrc` or open a new shell to activate.
```

### Switch accounts by cd'ing

```console
$ cd ~/work
$ paddock which
work
  source: .paddock file at /Users/you/work

$ claude       # uses the work account automatically; statusline shows [work]

$ cd ~/personal-project
$ paddock which
personal
  source: default_profile in config.json

$ claude       # uses the personal account automatically; statusline shows [personal]
```

### Use it from scripts

```console
$ paddock which --json
{
  "profile": "work",
  "rule": "dotfile",
  "source": "/Users/you/work",
  "config_dir": "/Users/you/.paddock/profiles/work"
}
```

## Commands

- `paddock init`: first-run setup; imports `~/.claude/` as a profile
- `paddock add <name> [--color X] [--default] [--from <dir>]`: create a profile (optionally import an existing `CLAUDE_CONFIG_DIR`)
- `paddock list [--links] [--json]` (`ls`): list profiles
- `paddock link [<name>] [--yes]`: bind the current dir (prompts to install the shell hook on first link); `paddock unlink` to undo
- `paddock rename <old> <new>`: rename a profile (config, directory, links, `.paddock` files)
- `paddock use <name> [args...]`: launch claude with a specific profile
- `paddock run [args...]`: launch claude with the profile resolved from the current dir
- `paddock which [--quiet] [--json]`: show which profile applies and why
- `paddock desktop [<name>] [--open] [--remove]`: create, list or remove Claude Desktop launchers (macOS)
- `paddock shell-init [bash|zsh|fish|powershell]`: print the shell hook script
- `paddock doctor [--fix] [--yes]`: diagnose the installation; auto-repair safe issues

Also: allowlist-based import (no caches, history or session state carried over), fuzzy "did you mean" on profile typos, and `NO_COLOR` / `FORCE_COLOR` respected.

## How it works

Claude Code respects the `CLAUDE_CONFIG_DIR` environment variable. Pointing it at a different directory gives complete isolation: credentials, settings, history, plugins and MCPs all switch. On macOS, Keychain entries are scoped by the config dir's path, so credentials stay separate per profile.

paddock orchestrates this:
1. You create profiles (`paddock add <name>` or `paddock init`)
2. You link directories to profiles (`paddock link <name>`)
3. A shell hook (`paddock shell-init`) sets `CLAUDE_CONFIG_DIR` whenever you `cd`
4. A statusline command (`paddock statusline`) shows the active profile and your usage *inside* Claude Code

paddock does **not** modify Claude Code, does **not** touch `~/.claude/` (except read-only on `init`), does **not** read or write credentials or tokens, and does **not** handle API keys. Uninstall paddock and Claude Code works exactly as before.

### Claude Desktop

Claude Desktop is an Electron app, and Electron accepts `--user-data-dir`, which gives each launch its own sign-in and session store. macOS `open --env` passes environment variables to the launched app. `paddock desktop <name>` builds a tiny launcher app in `~/Applications` (with `osacompile`, using Claude's icon) that runs:

```
open -n -a Claude --env CLAUDE_CONFIG_DIR=<profile dir> --args --user-data-dir=~/Library/Application\ Support/Claude-<name>
```

paddock does not copy or modify Claude.app. `paddock desktop <name> --remove` deletes only the launcher and keeps the data dir.

Known caveats:
- Pin the launcher to the Dock, not the running Claude window. A pinned running window opens the default Claude, not your profile.
- After a Claude auto-update relaunch, reopen Claude from the launcher.
- Opening the plain Claude app while any profile window is running only focuses that window. Run `paddock desktop` for your default profile too and open everything from launchers. The default profile's launcher reuses Claude Desktop's own data dir, so it keeps your existing sign-in.
- The first launch of each profile needs a sign-in in that window. Quit every other Claude window first (Cmd+Q): the browser hands the "Finish sign-in" link to whichever Claude is already running, so with your default Claude open the login lands in the wrong account. After that the session is stored in the profile's data dir and you can run them side by side.

## Install

```bash
# npm (recommended for JS/TS devs)
npm install -g paddockcli

# Homebrew
brew install ojuan19/tap/paddock

# curl | bash (Linux/macOS)
curl -fsSL https://raw.githubusercontent.com/ojuan19/paddock/main/install.sh | bash
```

### Build from source (contributors)

```bash
git clone https://github.com/ojuan19/paddock.git
cd paddock
go build -o paddock ./cmd/paddock
sudo cp paddock /usr/local/bin/
paddock --version
```

Requires Go 1.21+.

### Shell setup

`paddock link` auto-prompts to install the shell hook on first use, so you usually don't need to do this manually. If you want to install it yourself (or skipped the prompt):

```bash
# zsh
paddock shell-init zsh >> ~/.zshrc

# bash
paddock shell-init bash >> ~/.bashrc

# fish
paddock shell-init fish >> ~/.config/fish/config.fish
```

Then `source` the file or open a new shell.

## Migration from direnv or manual `CLAUDE_CONFIG_DIR` setups

Already DIY'd a second Claude account using direnv + `.envrc`? One command:

```bash
paddock init                                                  # imports ~/.claude/ → 'personal'
paddock add work --color amber --from ~/.claude-work          # imports your second setup → 'work'
cd ~/work-dir && paddock link work
rm ~/work-dir/.envrc                                          # only if direnv was managing the switch
```

`--from` runs the same allowlist-based copy as `init` (skips caches, history, session state).

> Note: blank profiles created with `paddock add` (no `--from`) require `/login` on first use: Claude Code's auth lives in macOS Keychain keyed by config-dir path, so each new profile path starts unauthenticated.

## Prior art

- [direnv](https://direnv.net/): the conceptual ancestor. paddock is direnv specialized for Claude Code, with a visible statusline and a one-command setup.

## Contributing

Issues and PRs are open. If you're running paddock across a team or a fleet of
accounts, [Discussions](https://github.com/ojuan19/paddock/discussions) is the
place for setups and edge cases.

## Who maintains this

Built by [Juan Pablo Osorio](https://juanships.com). I run multiple Claude Code
accounts daily across product and client work; paddock is the tool I wanted to
exist. I also consult on Claude Code adoption at scale (accounts, cost
governance, agent fleets): [juanships.com/work-with-me](https://juanships.com/work-with-me).

## License

MIT, see [LICENSE](LICENSE).
