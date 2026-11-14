# Dungeon Quest — Computerized Rule Engine Specification

Status: **v0.2 (Milestone 1 + designer decisions implemented)** — 2026-11-13
Source rules: `tabletop/tabletopdungeonquest.md` (Master Instruction Booklet + Revised System Rules v2.0)
Implementation: Go module `dungeonrules/` (this directory's subfolder)

---

## 1. Goals

1. Turn the tabletop game into a **deterministic rule engine** written in Go that any front end
   (terminal, web, desktop, network server) can drive.
2. Replace the hand-made Quest Book maps with **procedurally generated dungeons** built with
   **Wave Function Collapse (WFC)**.
3. **Same seed ⇒ same dungeon, always.** The same seed plus the same sequence of player actions
   must also reproduce the same game (dice included), on every platform and Go version.
4. Keep the rules data-driven and the optional "Revised Rules" switchable, so the original game
   and the revised variant can both be played.

Non-goals for now: graphics, sound, networking, the hand-written story quests (Quest Book text).

### 1.1 Designer decisions (2026-11-13)

| Topic | Decision | Where |
|---|---|---|
| Rule baseline | Original rules; **Revised System Rules replace them wherever the two conflict** | `rules.DefaultRules()`, §6.11 |
| Hero stats | Classic values confirmed (Barbarian 8/2, Dwarf 7/3, Elf 6/4, Wizard 4/6) | §7 |
| Treasure deck / Monster Chart | Classic defaults | §7 |
| Zargon | Built-in AI by default; optional human Zargon (`GameConfig.HumanZargon`) | §6.9 |
| Map look | 35×25 squares, 5×5 WFC cells — kept | §5 |
| Quest goal | Recover an artifact, or kill the boss, or both (chosen per seed) | §5.5, §6.10 |
| Quest end | Every quest has a **wooden exit door**; the quest is completed only by leaving through it. The exit is never locked: leaving before the objectives are done is giving up (retreat) | §5.5, §6.10 |
| Base movement | Guaranteed **minimum** (not added to the roll) | §6.2 |
| Monster minimum movement | **0** for every monster (it may stay put or guard a place); tunable later (see `dungeonrules/README.md`) | §6.9, §7 |
| Rest | Kept as is, **plus**: monsters within hearing range 12 move while the party rests and can surprise it; a human Zargon makes those moves himself | §6.2, §6.9 |
| Dead hero | **Everything is dropped** where the hero fell, for anyone to pick up | §6.5 |

---

## 2. Architecture

```
dungeonrules/
  rng/        deterministic PRNG (xoshiro256** + SplitMix64), stream derivation
  dice/       combat dice (skull / white shield / black shield) and red d6
  wfc/        generic "simple tiled model" Wave Function Collapse solver
  dungeon/    board model, WFC modules, generator, content placement, ASCII renderer
  rules/      game state, actions, turn flow, movement, LOS, combat, traps, search,
              spells, Zargon AI, campaign (between quests)
  bot/        simple deterministic hero AI (tests, simulations, reference client)
  tiles/      placeholder icon generator (shapes & colours) and PNG loader
  render/     game state -> Scene; pure-Go compositor; video recorder (ffmpeg)
  ctrl/       GUI logic without graphics: clicks, buttons, text commands, save/load
  campaign/   campaign: party, quest progression, recruiting, save/load
  ui/         menu screens as data and the screen flow (main menu ... end screen)
  cmd/dqgen/  CLI: generate & print a dungeon for a seed
  cmd/dqsim/  CLI: play whole quests bot-vs-Zargon, print log / statistics, render video
  cmd/dqicons/ CLI: write the tile PNGs (assets/tiles)
  cmd/dqgui/  raylib graphical game
```

Dependency direction: `rng ← dice ← wfc ← dungeon ← rules ← bot ← ctrl`, `tiles ← render ← ctrl`,
with raylib used only in `cmd/dqgui`. Everything except `cmd/dqgui` is pure Go and testable
without a display. The dungeon package knows
nothing about rules; it only produces a static map and spawn lists. All dynamic state lives in
`rules.Game`.

---

## 3. Determinism contract

This is the most important cross-cutting requirement.

| Rule | Why / how |
|---|---|
| Own PRNG (`rng` package): xoshiro256** seeded through SplitMix64, Lemire unbiased `IntN`. | `math/rand` output of helpers (`IntN`, `Shuffle`) is not guaranteed stable between Go releases. |
| **Golden tests** freeze the first outputs of the PRNG (`rng/golden_test.go`) and SHA-256 fingerprints of generated dungeons (`dungeon/golden_test.go`). | Any accidental change to generation fails CI. Intentional changes require a new generator version (see §3.1). |
| **Independent random streams** derived with `rng.DeriveSeed(seed, label)`: `layout/<attempt>`, `content`, `game`. | Adding a monster or a dice roll never changes the room layout; a WFC retry never shifts content randomness. |
| **Integer arithmetic only** in generation and rules (WFC entropy = number of remaining options, weights are ints, LOS uses an integer grid walk). | Go may fuse multiply-add (FMA) on some CPUs, so floats can differ between platforms. |
| **No map iteration** in any code path that affects results; slices are iterated in index order; BFS explores N, E, S, W. | Go map iteration order is randomized. |
| All state is plain data and JSON-serializable, including the RNG state (`rng.Rand` marshals as hex words). | Save/load, network sync, replays. |
| The engine records every accepted action in `Game.History`. | `NewGame(cfg)` + replay of `History` reproduces the exact game (tested). |

### 3.1 Versioning
`GameConfig`/`dungeon.Config` fully describe generation. When generation logic must change in a way
that alters output, add a `GeneratorVersion` field (planned, M2) and keep the old code path so
saved seeds keep producing their original dungeon.

v0.2 changed generator output on purpose (exit door + goal kind are now placed); the golden
fingerprints were updated once. Nothing had been released, so no version field was added yet —
from the first public release on, output changes require the version field.

---

## 4. Board model (`dungeon` package)

- Grid of squares, `Pos{X,Y}`, Y grows southwards. Default size 35×25 (7×5 WFC cells of 5×5).
- `Square{Kind, Region}`: `Solid` (rock, region −1), `Corridor` (region 0), `RoomFloor` (region = room id 1..N).
- **Walls are thin**, as on the tabletop board: an edge between two walkable squares of different
  regions is a wall unless a **door** sits on it. `Dungeon.Edge(a,b)` → `Blocked | Wall | Open | Door`.
- `Door{A, B, Kind}` lies on the edge between adjacent squares A and B; kinds: `normal`, `secret`.
- Static content: `Rooms`, `StartRoom`, 2×2 `Stairs`, `Traps`, `Chests`, `Monsters` (spawn list),
  `Goal` (kill the boss; reward gold), `Wandering` monster type.

---

## 5. Dungeon generation with Wave Function Collapse

### 5.1 Modules (tiles) and sockets
Each WFC cell becomes a 5×5 block of squares. A **module** has a kind and one **socket** per side
(N, E, S, W):

| Module kind | Possible sockets per side | Expansion into squares |
|---|---|---|
| Rock | all `Rock` | all solid |
| Corridor | `Rock`, `Corr`, `CorrDoor` (≥1 non-rock side) | 1-wide corridor from cell centre to each non-rock side |
| Room | `RoomIn`, `RoomWall`, `RoomDoor` | whole cell is room floor; `RoomIn` sides merge with the neighbour into the same room |

Socket compatibility (symmetric):
`Rock`/`RoomWall` ↔ `Rock`/`RoomWall`, `Corr` ↔ `Corr`, `CorrDoor` ↔ `RoomDoor`, `RoomIn` ↔ `RoomIn`.
So a door is always a corridor end meeting a room wall in the middle of the shared cell edge, and
corridors never run into walls. All 3⁴ variants of corridor and room modules are enumerated
programmatically in a fixed order (≈160 modules).

Map border: cells on the edge may only expose `Rock` or `RoomWall` outward (WFC constraint).

### 5.2 Weights (tuning knobs, `dungeon.Weights`)
Integer weights: rock; corridor dead-end / straight / corner / T / cross; a multiplier by number of
corridor door sides; room weight by number of `RoomIn` sides (controls room size: 1 cell, 2 cells,
L/2×2…); multiplier by number of room doors. A one-cell room without doors has weight 0.

### 5.3 Solver (`wfc` package)
Classic simple-tiled WFC:
1. Every cell starts with all modules allowed (filtered by constraints), as a bitset.
2. Arc-consistency propagation (queue) removes modules without a compatible neighbour.
3. **Observe**: choose among undecided cells with the fewest options (ties broken by RNG),
   **collapse** to one module by weighted choice, propagate.
4. Contradiction ⇒ the attempt fails; the generator retries with stream `layout/<attempt+1>`.

### 5.4 Post-processing and validation
1. **Expand** modules into squares, union `RoomIn` cells into rooms, create doors.
2. **Prune**: keep only the largest connected component (most rooms, then most squares);
   everything else becomes rock. Rooms are renumbered in row-major order.
3. **Validate**: at least `MinRooms` rooms (default 6), no room larger than `MaxRoomCells` cells
   (default 4). Otherwise retry (max `MaxAttempts` = 200). Measured: 300/300 seeds succeed,
   average 1.5 attempts, average 8 rooms.

### 5.5 Content placement (stream `content`)
In this fixed order:
1. Random start room; 2×2 stairway at a random position inside it (entrance; leaving here = retreat).
2. Goal room = room farthest (BFS) from the stairs; boss (by difficulty: Chaos Warrior, Gargoyle)
   on the square nearest the room centre. The boss is always present as the goal room's guardian.
3. **Goal kind** by `GoalWeights` (default 1:1:1): `kill_boss`, `artifact`, `both`. Artifact goals pick
   an artifact name from the booklet's artifact list (Talisman of Lore, Spirit Blade, Borin's Armor,
   …); it is the special treasure of the goal room. Reward = 50 × (2 + difficulty) gold.
4. **Wooden exit door** on the outer map wall of a border room (not the start room), choosing the
   room farthest from the stairs and preferring a room other than the goal room (so the party
   travels start → goal → exit). The square is kept free of chests, traps and monsters. A layout
   without such a room is rejected and the next WFC attempt is used.
5. Chests (blocking furniture) in `ChestChance`% of rooms, never next to a door or the exit, never
   cutting connectivity; some carry a poison-needle trap.
6. `TrapCount` floor traps (pit 5, spear 4, falling block 2, wandering-monster 1 by weight), not in
   the start room or within 3 steps of the stairs. A falling block is only placed where it does not
   disconnect the map (otherwise it becomes a pit).
7. Monsters: 0..`MaxMonstersPerRoom` per room (goal room ≥ 1 guard), plus `CorridorMonsters`, from a
   difficulty-dependent weighted pool.
8. Secret doors: each door not touching the start room becomes secret with `SecretDoorChance`%.

Invariant tests (300 seeds): every floor square reachable from the stairs, exit door on a reachable
border square outside the start room, nothing placed on rock or on the exit, no two objects share a
square, doors separate different regions, goal monster is the boss, each goal kind occurs ≥ 50 times.

### 5.6 Planned generator improvements
- Variable room interiors (inset walls, non-5×5 rooms), 2-wide corridors, blocked-square tiles.
- Doors between adjacent rooms (`RoomDoor`↔`RoomDoor` socket).
- Furniture set (tables, bookcases, throne, tomb…) and named room tiles from Appendix B.
- Overlapping-model WFC trained on hand-drawn sample maps as an alternative generator.
- More quest templates (rescue a prisoner, escort, timed escape).
- Iron entrance door on the map edge as an alternative to the stairway start.

---

## 6. Rule engine (`rules` package)

### 6.1 API
```go
g, err := rules.NewGame(rules.GameConfig{Seed: 42, Dungeon: dungeon.DefaultConfig(), Rules: rules.DefaultRules()})
events, err := g.Apply(rules.Action{Type: rules.ActRollMove, Actor: heroID})
ran, err := g.RunAI()             // plays Zargon's turn if Zargon is the AI
err = g.PlayZargonTurn()          // built-in Zargon AI (also usable as "auto" by a human Zargon)
party, err := rules.EndQuest(g)   // campaign: carry heroes to the next quest
```
- `Apply` **validates fully before mutating**; a rejected action returns an error and leaves the
  state byte-for-byte unchanged (tested).
- Every change produces `Event`s (`kind`, actor, target, dice faces, red dice, amount, position,
  human-readable `msg`) — the UI renders events, the log is the game transcript.

### 6.2 Actions
| Type | Who | Cost | Notes |
|---|---|---|---|
| `roll_move` | hero | free | 2 red dice (1 in shock; ×2 with Swift Wind), −2 plate mail; **base movement 2 is a guaranteed minimum**; max 12 |
| `move` | hero | squares | path of orthogonal steps; may be split into several `move`s |
| `open_door` | hero | free | must stand on either side; `Target: ExitDoor (-1)` opens the exit door from its square |
| `drink` | hero | free | also allowed after the turn "ended" |
| `pass_item` | hero | free | adjacent heroes, no monster adjacent |
| `pick_up` | hero | free | take everything a fallen hero dropped, on or next to the hero |
| `leave` | hero | ends turn | through the **open exit door** (completes the quest), or up the stairway (retreat) |
| `end_turn` | hero | — | next hero, after the last hero Zargon's turn begins |
| `attack`, `cast`, `search_treasure`, `search_secret`, `search_traps`, `disarm` | hero | **the** action | one per turn |
| `rest` | hero | the action | no enemy in sight. (1) **Noise:** every monster (seen or not) within `RestHearing` (12) walking squares moves up to its full Move toward the resting group; closed doors stop it, so resting behind a shut door is safer. Monsters ending next to a hero make a **surprise attack** and the rest fails. (2) Otherwise the resting hero + heroes he sees roll 1 die each: no black shield ⇒ all fully recover Body & Mind; else one wandering monster per black shield ambushes. With a human Zargon the game pauses in `PhaseRest` and Zargon makes the noise step himself (§6.9). |
| `defend` | hero | the action | revised: +1 defend die until the hero's next turn |
| `monster_move`, `monster_attack`, `end_zargon_turn` | Zargon | — | |

### 6.3 Turn structure
- Round: heroes in seat order (Barbarian, Dwarf, Elf, Wizard; dead/escaped skipped), then Zargon.
- **Move then act, or act then move** — never move, act, continue: performing the action while
  movement is in progress ends movement; movement is possible after acting only if not yet started.
- "This ends your turn" effects set `Turn.Ended` (only `end_turn`/`drink` accepted afterwards).
- Zargon turn start: pending firebursts explode; sleeping monsters try to wake (red die per Mind,
  a 6 wakes); Tempest makes a monster skip the turn; **every revealed monster rolls 2 red dice for
  movement, clamped to [MinMove, Move]** (revised; MinMove is 0, so a monster may always stay put;
  logged so a human Zargon sees the allowance).
- Hero turn start: Brace ends; a comatose hero recovers 1 Mind if no enemy is in sight (revised).

### 6.4 Movement, doors, line of sight
- Orthogonal steps only; heroes may pass over heroes but not monsters (unless Veil of Mist);
  may not end on another hero except on the stairs (or in an open pit). Pass Through Rock lets
  the hero cross walls/rock; ending the move inside rock kills him (booklet rule).
- Doors start closed and never close again. Secret doors act as walls until discovered.
- **Line of sight**: straight line between square centres, computed with an integer grid walk;
  blocked by walls, closed doors, rock, fallen blocks and figures; passing exactly through a corner
  is visible if either side is open ("even if the line just touches a corner").
- **Fog of war**: `Game.Revealed[]` squares and `Monster.Revealed`. Entering a room or opening its
  door reveals the whole room (Zargon "places" its contents); corridors reveal by LOS (radius 16).
  A move is cut short when it runs into a not-yet-revealed monster.

### 6.5 Combat
- Combat die: 3 skulls, 2 white shields, 1 black shield.
- Hero attack dice = base Attack 1 + weapon bonus (revised table; identical to the classic numbers for
  the four heroes); 1 in shock; +bonuses (Courage, Potion of Strength); −1 in a pit (minimum 1).
  Diagonal weapons (staff, longsword) and ranged (bow, crossbow) use LOS. Battle axe: if every die is
  a skull the monster also loses 1 Mind (concussion).
- Defender rolls only if hit. Heroes block with white shields (2 dice + armour; Rock Skin +1; Brace +1;
  Potion of Defense +2), monsters block with black shields.
- **0 Mind (revised "comatose")**: the hero cannot roll defend dice at all (original: 2 dice); he still
  moves with 1 red die and attacks with 1 die (original shock rules, no conflict).
- Body 0: auto-drink healing potion if `AutoDrinkHealing`, otherwise death. **Everything** the dead
  hero carried — gold, potions, tool kit, weapon, armour, artifacts — is dropped as `Loot` on the
  square where he fell, whether or not companions are near (designer decision, replaces the
  booklet's "monsters claim it"). Any hero on or next to it takes it all with `pick_up`; weapons and
  armour become spare items, equipped between quests with `rules.Equip` or sold. Only a hero who
  dies inside rock (Pass Through Rock) loses his possessions (`ArtifactLost` if the quest artifact).
- Monster attacks are orthogonal (through open edges only).

### 6.6 Traps
| Trap | When sprung |
|---|---|
| Pit | 1 Body, hero in pit (−1 attack/defend die), turn ends; stays as an open pit that can be jumped |
| Spear | 1 combat die, skull = 1 Body and turn ends; otherwise continue; trap gone |
| Falling block | 3 combat dice of damage, square permanently blocked; hero pushed forward/back (revised rule: red die even = forward) and turn ends |
| Wandering monster | not detectable; wandering monster appears adjacent and attacks; movement ends |
| Chest (poison needle) | sprung by searching for treasure before searching for traps |

- **Search for traps** (no visible monsters): whole room, or corridor squares in LOS. Found traps are
  "known"; you cannot end a move on one, moving over it is a **jump** (needs the square beyond in
  the same path; anything but a skull succeeds, a skull springs it).
- **Disarm**: Dwarf (fails on black shield) or tool kit (fails on skull); hero steps onto the square.

### 6.7 Searching
- **Treasure**: rooms only, room free of monsters, once per hero per room. Chest gold first; otherwise
  a random card from the 24-card deck (drawing uniformly = "shuffle before every draw"). Gold and
  potions leave the deck for the quest; wandering monster, hazard, poison and magical-trap
  (fireburst, explodes at Zargon's turn for 3 dice on everyone in the room) cards stay.
- **Secret doors**: no visible monsters; room or corridor-in-LOS scope.

### 6.8 Spells (Milestone 1 set)
Four elemental groups, 3 cards each, once per quest. Wizard picks 3 groups, Elf 1 (booklet
suggestion is the default: Elf earth; Wizard fire, air, water). Duplicate groups are rejected.
Revised spells scale with level; until levels exist the lowest-level revised value is used.
Genie keeps its original 5 dice (the revised version needs Magic points).

| Group | Spells (effect implemented) |
|---|---|
| Earth | Rock Skin (+1 defend until wounded), Heal Body (+4 Body), Pass Through Rock |
| Fire | Fire of Wrath (1 dmg, 5–6 on red die saves), Courage (+2 dice next attack), Ball of Flame (revised: 3 dmg, each 6 saves 1; original: 2 dmg, each 5–6 saves 1) |
| Air | Swift Wind (double movement dice), Tempest (target skips a turn), Genie (5-dice attack) |
| Water | Water of Healing (+2 Body revised / +4 original), Veil of Mist (pass monsters next move), Sleep (not undead) |

### 6.9 Zargon: AI (default) or human
`GameConfig.HumanZargon` (default `false`).
- **AI**: a client loop calls `g.RunAI()` after hero actions; it plays the whole Zargon turn when it
  is Zargon's turn. Monsters act in id order. A revealed, non-disabled monster that sees a hero
  attacks the weakest adjacent hero, otherwise BFS-moves (up to its rolled movement, may pass
  monsters, never heroes, cannot open doors, avoids open pits) toward the nearest square adjacent to
  a visible hero, then attacks. Unrevealed monsters wait. Monsters never spring traps.
- **Guarding**: monsters have no forced movement (MinMove 0). The AI keeps a monster at its post —
  staying in its room or corridor spot — until it sees a hero; then it moves in and attacks. A
  monster that loses sight of the heroes stays where it is. Noise from a resting party is the other
  thing that moves monsters (§6.2).
- **Human**: `RunAI()` does nothing; the Zargon player sends `monster_move`, `monster_attack` and
  `end_zargon_turn`. **During a hero's rest** the game enters `PhaseRest`; `Game.Rest` lists the
  resting heroes and the monsters that hear them (within `RestHearing` walking squares). Zargon may
  move each listener once (up to its full Move) and make surprise attacks on resting heroes, then
  sends `end_rest`. Any surprise attack ruins the rest; otherwise the rest dice are rolled. Rest
  movement does not use up the monsters' next Zargon turn. Heroes cannot act until `end_rest`. The same validation applies to both. A human Zargon may call
  `PlayZargonTurn()` to let the AI finish a turn. A human Zargon sees the full state (the hero view
  that hides information is M2).
- Both go through `Apply`, so the turn is part of the replayable history.

### 6.10 Quest goals, exit door and end of quest
- Objectives: `kill_boss` (boss dead), `artifact` (the goal-room artifact, given to the first hero
  who searches the goal room for treasure — the room must be clear of monsters), or `both`.
  `Game.GoalDone` turns true when the objectives are achieved (artifact in a living hero's hands);
  the log then says "find the wooden exit door".
- The **exit door** is seen when its square is revealed, opened (`open_door`, `Target: ExitDoor`)
  by a hero standing on its square, and used with `leave`.
- Outcome when no hero is left on the board:
  - **victory**: boss killed (if required), artifact carried out **through the exit door** (if required),
    and at least one hero left through the exit door;
  - **retreat**: survivors left without meeting that condition (e.g. up the stairway);
  - **defeat**: all heroes dead; **timeout**: `RuleSet.MaxRounds` exceeded (simulations).
- `EndQuest`: on victory survivors split the reward; Body/Mind restored, spells returned, effects
  cleared, artifacts kept. Armory `Buy`/`Sell` (half price, rounded down) with revised minimum Body
  requirements, Wizard restrictions (no armour, only dagger/staff), no shield with two-handed weapons
  or a bow. Party carries over via `GameConfig.Party`.

### 6.11 Rule variants (`RuleSet`)
`DefaultRules()` = original rules with revised replacements on conflict (project baseline).
`OriginalRules()` = booklet only. Each flag switches one replacement:

| Flag | Revised (default on) | Original (flag off) |
|---|---|---|
| `RevisedMovement` | 2d6 (−2 plate mail), at least base movement 2, max 12 | 2d6; plate mail = 1 die |
| `RevisedMonsterMovement` | monsters roll 2d6, clamp to [MinMove (0), Move] | always full Move |
| `RevisedComatose` | 0 Mind: no defend dice, recover 1 Mind after combat | shock: defend with 2 dice |
| `RevisedFallingBlock` | red die: even forward, odd back | player chooses (engine: forward if free, else back) |
| `RevisedSpells` | Water of Healing 2; Ball of Flame 3, 6 saves | 4; 2, 5–6 saves |
| `Rest`, `Brace` | revised actions available | not available |
| `RestHearing` | 12: monsters within 12 walking squares move toward a resting party | 0: no movement during rest |
| `AutoDrinkHealing` | (convenience) healing potion drunk automatically at 0 Body | |

Revised rules that agree with the original (pits, spear traps, jumping, disarm as an action, tool
kit) need no flag. Revised weapon/armour tables are always used (they reproduce the classic hero
numbers; crossbow becomes 2 dice). Not yet implemented because they need revised attributes the
classic heroes lack: Magic points / spell memorising, levels & experience, skills, races/classes,
revised turn-order rolling, combat-encounter escape rules (roadmap M3).

---

## 7. Data tables (`rules/data.go`)
Heroes, Monster Chart, weapons, armour, spells, treasure deck are plain Go data, designed to move to
JSON/YAML files later. Values come from the booklet where it states them; elsewhere the classic
board-game values were used (see open questions §10).

| Monster | Move | Att | Def | Body | Mind |
|---|---|---|---|---|---|
| Goblin | 10 | 2 | 1 | 1 | 1 |
| Orc | 8 | 3 | 2 | 1 | 2 |
| Fimir | 6 | 3 | 3 | 2 | 3 |
| Skeleton (undead) | 6 | 2 | 2 | 1 | 0 |
| Zombie (undead) | 5 | 2 | 3 | 1 | 0 |
| Mummy (undead) | 4 | 3 | 4 | 2 | 0 |
| Chaos Warrior | 7 | 3 | 4 | 3 | 3 |
| Gargoyle | 6 | 4 | 5 | 3 | 4 |

Revised minimum movement (`MinMove`) is **0 for every monster** (designer decision): a monster may
stay put or guard a place. It can be tuned per monster later in `rules/data.go` → `MonsterDefs` (see
the tuning table in `dungeonrules/README.md`).

Heroes (confirmed): Barbarian Body 8 / Mind 2 / broadsword; Dwarf 7 / 3 / shortsword, disarms;
Elf 6 / 4 / shortsword, 1 spell group; Wizard 4 / 6 / dagger, 3 spell groups, no armour.

| Weapon | Dice (1 + bonus) | Notes | Min Body | Cost |
|---|---|---|---|---|
| Dagger | 1 | | – | 25 |
| Staff | 1 | diagonal, two-handed | – | 100 |
| Short sword | 2 | | 4 | 150 |
| Broadsword | 3 | | 5 | 250 |
| Longsword | 3 | diagonal, two-handed | 5 | 350 |
| Battle axe | 4 | two-handed, concussion | 7 | 450 |
| Bow | 2 | ranged, two-handed, no shield | – | 200 |
| Crossbow | 2 | ranged | – | 350 |

Armour: helmet +1 (min Body 5, 125), shield +1 (5, 150), chain mail +1 (5, 500),
plate mail +2 and −2 movement (6, 850). Tool kit 250, healing potion 75.

---

## 8. Testing strategy (all implemented, `go test ./...`)
- **Golden**: PRNG sequence, dungeon fingerprints for seeds 1 and 42.
- **Determinism**: same seed ⇒ identical dungeon JSON; full bot-played games identical across runs;
  replaying `History` reproduces the final state; JSON save/load continues identically.
- **Invariants** over 300 seeds (connectivity, placement, doors, goal).
- **WFC**: adjacency respected, constraints, contradiction detection.
- **Rules**: rejected actions don't mutate state; move/act ordering; pit ends turn and costs dice;
  can't stop on a known trap; closed doors block LOS; attack damage equals dice result; revised vs
  original movement roll; monster movement within [MinMove, Move]; brace and comatose defend dice;
  rest heals, ambushes or is surprised; a nearby monster surprises a resting party; human Zargon
  rest window (move, surprise attack, end_rest, no healing); MinMove is 0; stairs ⇒ retreat,
  exit door with objectives ⇒ victory; all possessions dropped and picked up, equip a found weapon;
  human Zargon is not auto-played.
- **Simulation**: bots must win ≥ 15/30 quests (regression guard). Current (200 seeds, all three goal
  kinds): 176 victories, 7 defeats, 17 timeouts (bot limits, e.g. exit room behind an unfound
  secret door). Rest is strong (defeats fell from 19 to 3 when it was added); monster noise during
  rest brought defeats back up to 7.

---

## 9. Roadmap

| Milestone | Content |
|---|---|
| **M1 (done)** | PRNG, dice, WFC solver, generator + content, original core rules, 12 spells, treasure deck, traps, Zargon AI, hero bot, campaign basics, CLIs, tests |
| **M1.1 (done)** | Designer decisions: revised-over-original baseline, exit door, artifact/boss/both goals, loot & lost artifacts, rest/brace, revised movement for heroes and monsters, comatose, revised weapon/armour tables, human Zargon option |
| M2 | **Hero view**: `g.View(heroSide)` that hides unrevealed monsters, undiscovered traps/secret doors, deck order and RNG state (needed for any client/multiplayer). `GeneratorVersion`. Data tables in JSON. |
| M3 | Revised System Rules behind flags: attributes (Attack/Defend/Body/Mind/Magic/Movement), races & classes (Barbarian, Warrior, Rogue, Wizard, Rogue Mage), skills, experience & levels, magic points, Rest action, revised movement (base movement, monster min/max), revised combat (defend-die sacrifice, combat encounters, escaping). |
| M4 | Content breadth: Chaos spells and spell-casting monsters, Elf spells, artifacts, potions shop, mercenaries, more monsters (Ogres, Ice Gremlin, Yeti, Polar Warbear, Giant Wolf, elves), werewolf curse, large/giant monsters, portcullis & stone doorways, magical traps (hurricane, teleport), swinging blade, long pits, pits of darkness, room tiles from Appendix B. |
| M5 | Quest templates & difficulty curve for a 14-quest campaign; smarter Zargon AI (spell use, ambush, guarding the goal); optional human Zargon. |
| **M6a (done)** | Graphical client with raylib and placeholder PNG tiles; mouse/button control, command box, save/load, human or AI Zargon; dqsim video (one frame per turn) |
| **M6c (done)** | Campaign: main menu, new campaign options, camp (equipment, armory, alchemist, recruit, chronicle), briefing, debrief, campaign-complete screen, autosave |
| M6b | Real artwork, animations between frames, sound; network/web client over a JSON API (actions in, events out) |

---

## 10. Open questions

All design questions so far are resolved (§1.1). Values to tune after play-testing (locations in
`dungeonrules/README.md`):

1. Per-monster `MinMove` (0 now).
2. `RestHearing` (12 squares, initial try).

## 11. Graphical client and video

**Rendering pipeline.** `render.Build(game, options)` produces a backend-independent `Scene`:
floor/feature sprites, wall rectangles, overlay sprites (doors, figures, markers) and texts, in
pixel coordinates (32 px per square). Two backends draw the same scene:
- `cmd/dqgui` (raylib): textures loaded from the tile PNGs, camera zoom/pan.
- `render.Compose` (pure Go `image/draw`): used by `render.Recorder` for video frames; no window
  or GPU needed.

**Views.** Heroes' view (default): unexplored squares and rock not next to an explored square are
fog, so the layout does not leak; undiscovered traps, secret doors and unrevealed monsters are
hidden. Zargon's view (`ShowAll`): everything, with hidden traps marked. The GUI toggles between
them; videos use Zargon's view by default (`dqsim -view heroes` for fog of war).

**Tiles.** `cmd/dqicons` draws placeholder icons from coloured shapes and a 5×7 pixel font and
writes one PNG per tile (`tiles.Names()`): floors, rock, fog, stairs, chests, rubble, loot, each
trap kind, doors/secret doors/exit door (horizontal and vertical), heroes (coloured disc +
letter), monsters (coloured square + letter), boss crown, artifact gem and highlight markers. The
programs load the PNGs at run time, so artwork can be swapped without code changes. A test checks
that every sprite a scene can use exists.

**Fonts.** `assets/fonts/Cinzel-Bold.ttf` (titles, headers, buttons) and
`assets/fonts/Alegreya-Medium.ttf` (body text, lining numerals), both OFL. dqgui loads each pixel
size with `LoadFontEx` and draws at integer positions; the video compositor uses the same
Alegreya file through `golang.org/x/image/font/opentype` (`render.LoadFont`). Missing files fall
back to raylib's default font / `basicfont`.

**Controls** (`ctrl` package). Contextual left click (attack / open door / move with automatic
move roll and hover path preview), buttons for every action, target modes for spells, attack and
disarm, an "Auto" button where the bot plays the current hero, human Zargon selection/move/attack
and rest window, keyboard shortcuts, and a command box with text commands (`help`). Every input
becomes a normal `rules.Action`, so GUI games are replayable; `save`/`load` write the full game
as JSON.

**Video.** `dqsim -video out.mp4` renders one frame per turn (after every hero turn and every
Zargon turn) with a status strip (round, party, last events), then runs ffmpeg (H.264, `-fps`,
default 4; last frame held 2 s). Status strip 100 px high (frames 1120×900 on the default board).

## 12. Campaign and menus

**How one quest leads to another** (`campaign` package):
- A campaign has a seed and a length (3, 7 or 14 quests; 14 like the original). Quest *q*, attempt
  *a* is generated from `DeriveSeed(campaignSeed, "quest/q/a")`, so a campaign seed fully defines
  every dungeon.
- Difficulty rises over the campaign: 1 for the first third, 2 for the second, 3 for the last
  (monster pool, boss, chest gold and reward scale with it).
- **Victory** → survivors split the reward, Body/Mind and spells are restored, the next quest.
- **Retreat** (left by the stairway, or through the exit without the objectives) → the same quest
  again, in a new dungeon ("Zargon has rebuilt the dungeon"; booklet: unfinished quests are
  modified before replay).
- **Defeat** (all heroes dead) → recruit a new party, then retry the same quest.
- Fallen heroes go to the hall of the fallen; their possessions stay in that dungeon. A new hero of
  the same class can be recruited ("Elf 2"), fresh with starting equipment. One hero per class.
- After the last quest is won the campaign is complete (end screen).
- Everything (party, records, fallen, a quest in progress) is saved as JSON automatically.

**Screens** (`ui` package, drawn by `cmd/dqgui`): main menu → new campaign (seed, length, AI/human
Zargon) → camp → briefing → quest → debrief → camp … → campaign complete. Quick quest from the
main menu plays one quest without a campaign.

**Camp (between quests)** — select a hero, then:
- *Equipment*: equipped weapon and armour (unequip, sell armour), backpack with spare weapons and
  armour picked up from fallen companions (equip, sell), potions and tool kit (sell).
- *Armory*: weapons, armour, tool kit with dice/defence info and price; a purchase is only enabled
  when the hero can afford it and may use it (Body minimum, Wizard restrictions, shield vs.
  two-handed weapon, already owned). Bought weapons replace the equipped one, which goes to the
  backpack.
- *Alchemist*: healing potions.
- *Recruit*: missing classes. *Chronicle*: all quest results and the hall of the fallen.
- Selling gives half the price (rounded down). Gold belongs to each hero (no pooling, as in the booklet).

**Debrief**: VICTORY / RETREAT / DEFEAT banner, goal, rounds, monsters slain, reward and the gold
each hero gained, who fell, then continue to camp (or the end screen).

## 13. Usage

```sh
cd dungeonrules
go test ./...                          # all tests
go run ./cmd/dqgen -seed 42            # ASCII map of seed 42
go run ./cmd/dqgen -seed 42 -json      # full dungeon JSON
go run ./cmd/dqgen -seed 1 -count 500  # generator statistics
go run ./cmd/dqsim -seed 7 -v          # play one quest with bots, print log
go run ./cmd/dqsim -seed 1 -n 200      # outcome statistics
go run ./cmd/dqicons                   # generate tile PNGs (assets/tiles)
go run ./cmd/dqgui                     # graphical game: main menu, campaign, quick quest
go run ./cmd/dqsim -seed 7 -video q7.mp4   # quest video, one frame per turn
```

ASCII legend: `#` rock, `.` corridor, space room floor, `| - +` walls, `D` door, `S` secret door,
`X` wooden exit door, `<` stairs, `$` chest, `^` trap, lower-case letters monsters, `&` boss;
in `dqsim` hero initials.
