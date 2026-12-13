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
- **Commits:** `2e5bcfb`
- **Looking back:** same choice for a sandboxed laptop; on a team I'd pin it with a `toolchain` line in `go.mod` instead.

### D2. Treat skills.json as a forest and lay it out by depth, then chain

- **When:** day 1
- **Area:** data
- **Context:** skills.json gives each skill at most one `parent_id`, which is its prerequisite. The map needs the same positions every run.
- **Options considered:** a general DAG with layered (Sugiyama-style) layout; a forest with rows by depth and a fixed sort inside each row.
- **Choice:** validate the file as a forest (no duplicates, no unknown parents, no cycles). Row = prerequisite depth; inside a row, sort by root ID then names down the chain, and spread evenly across the widest row.
- **Why:** it matches the data exactly and is a pure function of the graph and the set of skills shown, so it can't drift. Trade-off: a child isn't always directly under its parent.
- **Agent's role:** the agent read skills.json, noticed it was single-parent, and proposed the simpler forest model; I required that positions be deterministic.
- **Commits:** `58fd7a2`
- **Looking back:** same. A crossing-minimizing pass would make larger maps tidier.

### D3. Estimate step time from depth and the stack tiers table

- **When:** day 1
- **Area:** data
- **Context:** skills.json has no hours, but every step needs an estimate and the path needs a total.
- **Options considered:** a flat number per skill; a hand-written hours table; derive it from the graph plus STACK_TIERS.md.
- **Choice:** base 40 h for a root skill and 20 h for a skill that builds on a prerequisite. A language is multiplied by its tier from the developer's home stack (close ×1, medium ×1.5, far ×2, unrated ×1.25). The home stack is the profile language with the most years. STACK_TIERS.md is parsed at runtime.
- **Why:** it uses only the provided files, stays deterministic, and makes the estimate personal (a Python dev pays more for Go than a Java dev). Trade-off: the base hours are a guess, documented in the README.
- **Agent's role:** the agent proposed using STACK_TIERS.md for estimates, since nothing else gives distance; I kept the base numbers simple.
- **Commits:** `3d128ec`, `0cfa553`
- **Looking back:** I'd let the profile's level and years shrink the estimate for nearby skills.

### D4. Read target skills out of the goal text, with persisted add/remove

- **When:** day 1
- **Area:** data
- **Context:** the goal is free text, but the gap has to start from skills.json.
- **Options considered:** ask the LLM to map the goal to skills; a separate `--target` flag; match skill names (and a few aliases like "Go", "k8s") in the goal.
- **Choice:** match skill names in the goal, case-insensitive with word boundaries, longest first. Missing = each target not known, plus its unknown prerequisites. `gap --add/--remove` are stored in profile.json. A removed skill that is still a prerequisite stays on the list with a note.
- **Why:** offline, deterministic and testable; the LLM stays optional. Keeping a needed prerequisite means the path can always respect the graph. Trade-off: a goal that names no skill gives an empty gap until the user adds some.
- **Agent's role:** the agent proposed text matching and the "removed but still needed" rule; I asked for the adjustments to persist.
- **Commits:** `ee2b69f`
- **Looking back:** same; I'd add fuzzy suggestions for misspelled `--add` names.

### D5. Step IDs are skill IDs; order chains depth first

- **When:** day 1
- **Area:** architecture
- **Context:** `progress done STEP_ID` needs stable IDs, and the path order must respect prerequisites while reading as one trail.
- **Options considered:** IDs as slugs of names, or as position numbers; order breadth first by depth, or depth first along each chain.
- **Choice:** a step's ID is its skill's numeric ID from skills.json (names are also accepted). Order: walk each missing chain depth first, roots and siblings by name. A step's prerequisite is its nearest missing ancestor.
- **Why:** skill IDs never collide (slugs do: `C#` and `C++`), and they survive re-plans, unlike positions. Depth first keeps related skills together, which also keeps the cat's trail short. `Reorder` checks any proposed order against the same prerequisites.
- **Agent's role:** the agent spotted the slug collisions in skills.json and suggested numeric IDs; I agreed.
- **Commits:** `0cfa553`
- **Looking back:** same.

### D6. Re-plan diff via longest common subsequence

- **When:** day 1
- **Area:** architecture
- **Context:** after a change to the goal, gap or skills (or an accepted guide order), the app must say which steps were kept, dropped, added or reordered.
- **Options considered:** compare positions index by index; LCS over the shared steps.
- **Choice:** shared steps in the LCS are "kept", other shared steps are "reordered", and the rest are added or dropped.
- **Why:** comparing by index marks every step after an insertion as moved; LCS reports the smallest honest set of moves. Trade-off: O(n·m), which is fine for paths of tens of steps.
- **Agent's role:** the agent chose LCS and wrote the table tests; I checked the "everything at once" case by hand.
- **Commits:** `0cfa553`, `407a904`, `098e6d4`
- **Looking back:** same.

### D7. Guide: one stdlib HTTP call, strict validation, cached answer, always a fallback

- **When:** day 1
- **Area:** agent setup
- **Context:** `guide` asks Claude for a trail name, purr notes and a better order. Model output can't be trusted to respect prerequisites, and the app must work offline.
- **Options considered:** the official Go SDK; raw `net/http`. Free-text replies parsed loosely; structured JSON (`output_config.format` with a JSON schema) plus our own checks.
- **Choice:** `net/http` with a 10 s context timeout, model `claude-opus-5-5` at low effort, a JSON schema for the reply, and `fallbacks: "default"` so a declined request is retried server-side. The reply must name every step once, use only known IDs, and pass `plan.Reorder`'s prerequisite check. Any failure (no key, timeout, HTTP error, refusal, bad JSON, invalid order) gives the plain route and a "Guide is napping" notice. A good answer is cached in `data/guide.json` for the same set of steps, so `map` and `path` don't call the network.
- **Why:** the brief asked for the standard library. Validating in our code means a bad answer can never reach the trail. Trade-off: the API version header and request fields are maintained by hand.
- **Agent's role:** the agent wrote the client and the httptest table (success, timeout, 500, malformed, prerequisite-violating, unknown/duplicate, refusal); I set the 10 s budget and the fallback wording.
- **Commits:** `77ec95f`, `098e6d4`
- **Looking back:** same; I'd add one retry on 429/529 if the timeout budget allows.

### D8. The cat sleeps at exactly 72 hours, based on the latest completion of any step

- **When:** day 1
- **Area:** interface
- **Context:** "3 or more days" since the last completion can be read as calendar days or elapsed time, and before the first step there is no date at all.
- **Options considered:** calendar days in local time; elapsed time; the last completion on the current path only.
- **Choice:** elapsed time, `now - last >= 72h`, over every recorded completion (even of dropped steps). No completion means the cat is awake at the start. A future date counts as now. Paw prints fade under the same rule.
- **Why:** no timezone edge cases and easy to test at the boundary; a re-plan shouldn't wake or tire the cat. Sprites are plain ASCII so they render anywhere.
- **Agent's role:** the agent proposed the rule and the boundary tests; I accepted elapsed time.
- **Commits:** `7982d98`, `e1ac3d1`
- **Looking back:** a "local midnight" rule might feel friendlier; easy to swap behind `MoodAt`.

### D9. Draw the map on a character canvas and walk the cat along the trail's cells

- **When:** day 1
- **Area:** interface
- **Context:** the map needs spots, a drawn trail, a sunny window, a multi-line cat that walks between steps, fading paw prints, "!" flags, and a plain ASCII mode.
- **Options considered:** compose rows with Lip Gloss layout helpers; a 2-D grid of runes with a style per cell, cropped to the terminal.
- **Choice:** a canvas of single-width runes. The trail is a list of cells, one step apart (down to a lane, across, then to the next spot), and the cat's position is an index into it. Walking moves the index each tick, so the animation follows the drawn trail exactly. Plain mode (`--plain`, `NO_COLOR`, `TERM=dumb`, or an ASCII colour profile) swaps glyphs for ASCII and drops styles. `!` flags show once per re-plan for 4 s.
- **Why:** exact control over overlap and z-order (trail, then window, then labels, then cat), and testable without a terminal by inspecting the canvas. Trade-off: only single-width characters, so no emoji.
- **Agent's role:** the agent built the canvas and rendered previews in tests; after seeing overlapping trails in a preview, it moved consecutive segments onto separate lanes.
- **Commits:** `e1ac3d1`, `a4e99bd`
- **Looking back:** the trail can still cross labels on wide graphs; routing around spots would be the next step.

## Anything else

- **Worklog location:** the template in `.worklog/README.md` says to log decisions in that file. The brief asked for `DECISIONS.md`, so the log lives here and the template is unchanged. `git log --grep="Decision: Dn"` works the same way.
- **Commit trailers:** commits end with `Decision: Dn` only. No co-author line, because the brief said never to write emails anywhere.
- **Not verified against the live API:** no key was available while building, so `guide` was tested only with an httptest server (success, timeout, 500, malformed JSON, invalid orders, refusal) and the real missing-key path.
- **Map input in pseudo-terminals:** under `expect`, keys pressed in the first second or so were lost while the terminal colour query was pending. Real terminals answer that query right away.
- **Next:** route the trail around labels on wide maps; fuzzy suggestions for misspelled skills; one retry on rate limits.
