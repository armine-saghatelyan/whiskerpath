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

### D3. Estimate step time from depth and the stack tiers table

- **When:** day 1
- **Area:** data
- **Context:** skills.json has no hours, but every step needs an estimate and the path needs a total.
- **Options considered:** a flat number per skill; a hand-written hours table; derive it from the graph plus STACK_TIERS.md.
- **Choice:** base 40 h for a root skill and 20 h for a skill that builds on a prerequisite. A language is multiplied by its tier from the developer's home stack (close ×1, medium ×1.5, far ×2, unrated ×1.25). The home stack is the profile language with the most years. STACK_TIERS.md is parsed at runtime.
- **Why:** it uses only the provided files, stays deterministic, and makes the estimate personal (a Python dev pays more for Go than a Java dev). Trade-off: the base hours are a guess, documented in the README.
- **Agent's role:** the agent proposed using STACK_TIERS.md for estimates, since nothing else gives distance; I kept the base numbers simple.
- **Commits:** filled in below as work lands
- **Looking back:** I'd let the profile's level and years shrink the estimate for nearby skills.

### D4. Read target skills out of the goal text, with persisted add/remove

- **When:** day 1
- **Area:** data
- **Context:** the goal is free text, but the gap has to start from skills.json.
- **Options considered:** ask the LLM to map the goal to skills; a separate `--target` flag; match skill names (and a few aliases like "Go", "k8s") in the goal.
- **Choice:** match skill names in the goal, case-insensitive with word boundaries, longest first. Missing = each target not known, plus its unknown prerequisites. `gap --add/--remove` are stored in profile.json. A removed skill that is still a prerequisite stays on the list with a note.
- **Why:** offline, deterministic and testable; the LLM stays optional. Keeping a needed prerequisite means the path can always respect the graph. Trade-off: a goal that names no skill gives an empty gap until the user adds some.
- **Agent's role:** the agent proposed text matching and the "removed but still needed" rule; I asked for the adjustments to persist.
- **Commits:** filled in below as work lands
- **Looking back:** same; I'd add fuzzy suggestions for misspelled `--add` names.

### D5. Step IDs are skill IDs; order chains depth first

- **When:** day 1
- **Area:** architecture
- **Context:** `progress done STEP_ID` needs stable IDs, and the path order must respect prerequisites while reading as one trail.
- **Options considered:** IDs as slugs of names, or as position numbers; order breadth first by depth, or depth first along each chain.
- **Choice:** a step's ID is its skill's numeric ID from skills.json (names are also accepted). Order: walk each missing chain depth first, roots and siblings by name. A step's prerequisite is its nearest missing ancestor.
- **Why:** skill IDs never collide (slugs do: `C#` and `C++`), and they survive re-plans, unlike positions. Depth first keeps related skills together, which also keeps the cat's trail short. `Reorder` checks any proposed order against the same prerequisites.
- **Agent's role:** the agent spotted the slug collisions in skills.json and suggested numeric IDs; I agreed.
- **Commits:** filled in below as work lands
- **Looking back:** same.

### D6. Re-plan diff via longest common subsequence

- **When:** day 1
- **Area:** architecture
- **Context:** after a change to the goal, gap or skills (or an accepted guide order), the app must say which steps were kept, dropped, added or reordered.
- **Options considered:** compare positions index by index; LCS over the shared steps.
- **Choice:** shared steps in the LCS are "kept", other shared steps are "reordered", and the rest are added or dropped.
- **Why:** comparing by index marks every step after an insertion as moved; LCS reports the smallest honest set of moves. Trade-off: O(n·m), which is fine for paths of tens of steps.
- **Agent's role:** the agent chose LCS and wrote the table tests; I checked the "everything at once" case by hand.
- **Commits:** filled in below as work lands
- **Looking back:** same.
