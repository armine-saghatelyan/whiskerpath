# Decisions

Format follows the template in `.worklog/README.md`. Each decision has an ID,
and every commit that carries it out ends with a `Decision: Dn` trailer.

## About your build

| | |
|---|---|
| Stack you built in | Go 1.27 (standard library, Bubble Tea, Lip Gloss) |
| Interface (API, CLI, UI, other) | CLI with an interactive terminal map (TUI) |
| Coding agent(s) and model(s) | Claude Code, Claude Opus 5.5 |
| LLM used in the agent feature | Claude Opus 5.5 (`claude-opus-5-5`) via the Anthropic Messages API |
| Extensions built, if any | None |

## Decisions

### D1. Download a pinned Go toolchain into the repo folder, ignored by git

- **When:** day 1
- **Area:** tooling
- **Context:** the machine had no Go install and no Homebrew; nothing could be built or tested.
- **Options considered:** ask for a system-wide install (needs sudo); a package manager; download the official tarball into the project.
- **Choice:** the official go1.27.5 darwin-arm64 tarball, checksum-verified against go.dev, extracted to `.toolchain/` with `GOPATH` and `GOCACHE` under it. `.toolchain/` is in `.gitignore`.
- **Why:** no sudo, nothing outside the folder, and reproducible. Trade-off: about 250 MB on disk per clone, and other machines need their own Go.
- **Agent's role:** I asked the agent to download Go locally and keep it out of git; it picked the version from go.dev's release feed and verified the SHA-256.
- **Commits:** filled in below as work lands
- **Looking back:** same choice for a sandboxed laptop; on a team I'd pin it with a `toolchain` line in `go.mod` instead.

### D2. Treat skills.json as a forest and lay it out by depth, then chain

- **When:** day 1
- **Area:** data
- **Context:** skills.json gives each skill at most one `parent_id`, which is its prerequisite. The map needs the same positions every run.
- **Options considered:** a general DAG with layered (Sugiyama-style) layout; a forest with rows by depth and a fixed sort inside each row.
- **Choice:** validate the file as a forest (no duplicates, no unknown parents, no cycles). Row = prerequisite depth; inside a row, sort by root ID then names down the chain, and spread evenly across the widest row.
- **Why:** it matches the data exactly and is a pure function of the graph and the set of skills shown, so it can't drift. Trade-off: a child isn't always directly under its parent.
- **Agent's role:** the agent read skills.json, noticed it was single-parent, and proposed the simpler forest model; I required that positions be deterministic.
- **Commits:** filled in below as work lands
- **Looking back:** same. A crossing-minimizing pass would make larger maps tidier.
