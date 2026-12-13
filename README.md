# Whiskerpath

A terminal app that shows a developer's learning path as a trail map, with a
small ASCII cat walking along it.

```
 /\_/\
( o.o )      :: Docker        ? Redis        ? Golang         :: SQL
 > ^ <
[start]  o o o o o o o o o o o o o o o o o o o o o o o o o o o o
                                |---------------|
                     .-------.
                     | \ | / |  Goal:
                     | - O - |  Backend developer shipping Golang ...
                     '-------'
```

## Stack

- **Go** 1.27, standard library for everything except the terminal UI
- [Bubble Tea](https://github.com/charmbracelet/bubbletea) and
  [Lip Gloss](https://github.com/charmbracelet/lipgloss) for the interactive map
- The Anthropic Messages API, called with `net/http` (no SDK)

## Build and run locally

You need Go 1.27 or newer. From the repository root:

```bash
go build -o whiskerpath ./cmd/whiskerpath
```

```bash
./whiskerpath profile show
```

Run it from the folder that holds `skills.json` and `STACK_TIERS.md`, or
point at them with `-skills FILE` and `-tiers FILE`. State is kept in `./data`
(change it with `-data DIR`).

If Go isn't installed system-wide, the toolchain can live in the ignored
`.toolchain/` folder, as on the machine this was built on:

```bash
export PATH="$PWD/.toolchain/go/bin:$PATH" GOPATH="$PWD/.toolchain/gopath" GOCACHE="$PWD/.toolchain/cache"
```

Run the checks:

```bash
gofmt -l . && go vet ./... && go test ./...
```

A sample profile for a made-up developer is in `data/profile.json`, so
`./whiskerpath path` and `./whiskerpath map` work straight away.

## Commands

| Command | What it does |
|---|---|
| `profile set --name N --goal "G" --skill "Name:level:years"` | Create or update the profile. `--skill` repeats; a skill with the same name is replaced. Levels: `beginner`, `intermediate`, `advanced`, `expert`. |
| `profile show` | Print the stored profile. |
| `gap [--add SKILL] [--remove SKILL]` | List the skills missing for the goal. `--add` and `--remove` repeat and are saved in the profile. |
| `path` | Print the ordered path with an estimate per step and a total. |
| `progress done STEP_ID` | Mark a step done (its prerequisite must be done first). `STEP_ID` is the skill id shown by `path`; the skill name works too. |
| `progress status` | Show what is done (with dates), what is next, and whether the cat is asleep. |
| `map [--plain]` | Open the interactive trail map. |
| `guide` | Ask the guide (Claude) for a trail name, purr notes and a better order. |

Every command that reads the path re-plans when the goal, gaps, skills or
accepted guide order changed, and reports which steps were **kept**,
**dropped**, **added** or **reordered**.

### How the path is built

- **Skill graph.** `skills.json` is a list of skills where `parent_id` is the
  one prerequisite. The file is validated on load: no duplicate ids or names,
  no unknown parents, no cycles.
- **Gap.** Target skills are the skill names found in the goal text (case
  does not matter, whole words only, longer names first; a few aliases such
  as "Go" and "k8s" work), plus `gap --add`. Each target you don't know is
  missing, with every prerequisite above it you don't know either. A
  `--remove`d skill stays on the list, with a note, if a remaining step still
  needs it.
- **Order.** Each prerequisite chain is walked depth first, with roots and
  siblings in name order, so a prerequisite always comes before the steps
  that need it.
- **Estimates.** 40 h for a skill with no prerequisite, 20 h for one that
  builds on another. Languages are scaled by `STACK_TIERS.md` from your home
  stack (the profile language with the most years): close ×1, medium ×1.5,
  far ×2, not rated ×1.25.

### The map

- Known skills are cozy spots with paw prints (`∴ Name`, or `:: Name` in
  plain mode). Missing skills are faint `? Name` spots. The trail runs from
  `[start]` through each step to the goal, drawn as a sunny window.
- The cat stands at your last completed step. Press `d` on a step to mark it
  done: the cat walks the trail to it and curls up.
- If your last completion was 3 or more days (72 h) ago, the cat sleeps
  (`z z z`) and the paw prints behind it fade.
- After a re-plan, added or moved spots show `!` for a few seconds.
- Keys: arrows (or `h j k l`) select a spot, `enter` shows its details
  (prerequisites, estimate, purr note), `d` marks it done, `q` quits.
- Without colour support (`--plain`, `NO_COLOR`, `TERM=dumb`, or an ASCII
  terminal) the map uses plain ASCII and no styles.

## The network call to the Anthropic API

`whiskerpath guide` is the only command that uses the network, and it makes
one request:

- **Where:** `POST https://api.anthropic.com/v1/messages`, model
  `claude-opus-5-5`, low effort, with a 10 second timeout on the whole call
  (`context.WithTimeout`).
- **What is sent:** your goal text, the names of the skills you know, and the
  path steps (skill id, name, prerequisite id, hour estimate), plus
  instructions asking for JSON that matches a schema (`output_config.format`).
  Your name is never sent. The request also opts into server-side fallbacks
  (`fallbacks: "default"`), so a declined request can be retried on another
  model by the API.
- **What comes back:** a short playful trail name and, for every step in the
  recommended order, a one-sentence purr note explaining why it comes next.
- **The key:** read only from the `ANTHROPIC_API_KEY` environment variable
  and placed only in the `x-api-key` request header. It is never written to
  disk, printed, logged or committed.
- **Validation:** the proposed order must contain every step exactly once,
  only known step ids, and keep every prerequisite before the steps that need
  it. The trail name and notes must be non-empty and short.
- **When it fails:** if the key is missing, the call times out, the API
  returns an HTTP error or declines, or the reply is malformed or fails
  validation, Whiskerpath uses the deterministic path with plain step labels
  and prints

  ```
  Guide is napping: using the plain route (reason)
  ```

  The map shows the same notice, and the cat has a sleeping face.
- **Caching:** the result is saved to `data/guide.json` together with the set
  of steps it was made for. `path`, `progress` and `map` reuse it (no network)
  while the set of steps is unchanged, and fall back to the plain route when
  it isn't.

```bash
export ANTHROPIC_API_KEY=...   # in your shell only; never in a file in this repo
./whiskerpath guide
```

## Files

| Path | Contents |
|---|---|
| `skills.json` | the skill graph (input) |
| `STACK_TIERS.md` | language distance table (input) |
| `data/profile.json` | name, goal, skills, gap adjustments |
| `data/progress.json` | last planned path, completions with dates, last re-plan (ignored by git) |
| `data/guide.json` | last guide answer (ignored by git) |
| `DECISIONS.md` | design decisions, linked to commits |

## Layout

```
cmd/whiskerpath     entry point
internal/graph      skills.json loading, validation, deterministic layout
internal/tiers      STACK_TIERS.md parsing and multipliers
internal/profile    profile storage and JSON helpers
internal/gap        gap analysis
internal/plan       path ordering, estimates, reorder validation, re-plan diff
internal/progress   completions and re-planning
internal/guide      Anthropic API client, validation, fallback, cache
internal/cat        sprites and sleeping/fading rules
internal/mapview    Bubble Tea map
internal/app        subcommands
```
