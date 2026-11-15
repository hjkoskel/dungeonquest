# dungeonrules

Deterministic Go rule engine for the computerized Dungeon Quest, with seeded
Wave Function Collapse dungeon generation. The full design is in
[`../DUNGEONGUESTspecification.md`](../DUNGEONGUESTspecification.md).

## Graphical game (raylib)

```sh
go run ./cmd/dqicons                   # once: write the placeholder tile PNGs to assets/tiles/
go run ./cmd/dqgui                     # main menu: campaign or quick quest
go run ./cmd/dqgui -quick -seed 42     # skip the menu, one quest
go run ./cmd/dqgui -human-zargon       # new campaigns/quick quests with a human Zargon (hot seat)
go run ./cmd/dqsim -seed 7 -video quest7.mp4   # bot quest rendered as a video, one frame per turn
```

Needs cgo, OpenGL/X11 development libraries (raylib-go builds raylib itself)
and, for video, `ffmpeg` in PATH (without it the PNG frames are kept).

**Screens**
- *Main menu*: continue campaign (also resumes a quest in progress), new campaign, quick quest, quit.
- *New campaign*: seed (same seed = same campaign), length 3 / 7 / 14 quests, Zargon AI or human.
- *Camp* (between quests): select a hero; tabs **Equipment** (equip/unequip weapon and armour,
  sell, backpack), **Armory** (weapons, armour, tool kit), **Alchemist** (healing potions),
  **Recruit** (replace fallen heroes, one per class), **Chronicle** (quest history, hall of the
  fallen); "Next: quest N" opens the briefing; "Save & main menu".
- *Briefing*: the quest goal, reward, difficulty and party; Begin quest / Back to camp.
- *Quest*: the board (below). "Save & menu" saves the quest in progress; when the quest is over,
  "Continue" opens the debrief.
- *Debrief*: VICTORY / RETREAT / DEFEAT, rounds, monsters slain, reward, gold per hero, fallen.
- *Campaign complete*: champions, hall of the fallen.

The campaign is saved automatically (default `dungeonquest_campaign.json`, flag `-save`) after
every purchase, at the start and end of each quest, and when the window is closed.

**Controls**
- Left click on the map does the obvious thing: attack an attackable monster,
  open the door between the hero and the clicked square, otherwise move there
  (the move dice are rolled automatically; the path is previewed on hover,
  reachable squares are tinted blue). On the exit square, clicking the hero
  opens the exit door.
- Buttons on the right: roll, attack, one button per spell, searches, disarm,
  rest, defend, open door, pick up, potions, leave, **Auto** (the bot plays
  the current hero), end turn, and the view toggle (heroes' fog of war /
  Zargon's full view). Spells, attack and disarm switch to a target mode: click
  the target on the map (Esc cancels).
- Human Zargon: click a monster to select it, click a square to move it, click
  a hero to attack. "Let AI finish turn" hands the rest of the turn to the AI.
  During a hero's rest only the listed monsters may act; press "End rest window".
- Mouse wheel zooms, right-drag pans, F fits the board.
- Keys: R roll, E end turn, A auto, V view. Tab/Enter focuses the command box;
  type `help` for the text commands (`move X Y`, `attack ID`, `cast SPELL ID`,
  `save FILE`, `load FILE`, `new SEED`, ...).

**Tiles.** `cmd/dqicons` draws every icon from coloured shapes (`tiles/`) and
writes `assets/tiles/<name>.png` (32×32 px; doors 32×8 / 8×32). The game and
the video renderer only load these files, so they can be replaced with real
artwork using the same names and sizes. Smoke test without clicking:
`go run ./cmd/dqgui -quick -exec "auto;auto;roll" -shot screen.png`, menus:
`go run ./cmd/dqgui -save /tmp/t.json -press "new_campaign;start_campaign;tab:armory" -shot camp.png`.

**Fonts.** `assets/fonts/` holds two free fonts (SIL Open Font License, licence
texts next to them): **Cinzel Bold** (carved Roman capitals) for titles,
headers and buttons, and **Alegreya Medium** (calligraphic book serif) for
all other text. Both are static instances made from the Google Fonts
variable fonts; Alegreya has lining numerals frozen in so stats like `0`
and `4/4` read clearly. The GUI rasterises each size it uses separately and
draws at whole pixels, so text is never scaled. `dqsim` videos use Alegreya
too (anti-aliased). Swap fonts by replacing the files (keep the names) or
with `dqgui -fonts DIR` / `dqsim -font FILE`; per-face size tweaks are in
`cmd/dqgui/font.go` (`sizeBoost`). Missing files fall back to the built-in
fonts.

## Isometric game (raylib, textured)

```sh
go run ./cmd/isometricgame                     # main menu (same menus/campaign as dqgui)
go run ./cmd/isometricgame -quick -seed 42     # one quest
go run ./cmd/isometricgame -regen              # rewrite all placeholder textures
go run ./cmd/isometricgame -quick -exec "auto;auto;roll" -rot 1 -zargon-view -shot iso.png   # smoke test
```

Same rule engine, controller (`ctrl`) and screens (`ui`) as `dqgui`; only the board is drawn
isometrically: textured floors, wall slabs, rock blocks and doors, upright figures with health
bars, torch light carried by every hero (blocked by walls and closed doors, smooth per-corner
shading), walls in front of the heroes / mouse turn see-through, figures walk square by square.

Extra keys: **Q/W** turn the view 90°, **H** low (cut-away) walls, **L** lighting on/off,
**C/F** centre on the active hero; right- or middle-drag pans, wheel zooms. Clicking a figure's
sprite targets its square. Everything else is as in `dqgui`.

**Textures** live in `assets/iso/` (flag `-assets`). Missing files are generated as placeholders
at start, existing files are kept, so any of them can be replaced by real artwork with the same
name (sizes are free): surfaces (`floor_*` span 2×2 squares, `wall_*`, `rock_*`, door leaves)
are mapped onto the iso geometry and repeat; decals (`stairs`, `trap_*`, `rubble`, `exit_mark`,
`shadow`, `ring`, `hl_*`) are mapped onto one floor diamond; sprites (`hero_*`, `monster_*`,
`chest*`, `loot`, `boss_crown`, `artifact`) stand upright at 1:1 pixel size with their bottom
centre on the square. The code is in `cmd/isometricgame`: `iso.go` projection/rotation,
`scene.go` game state → sorted textured quads (pure data, unit tested), `draw.go` rlgl quads,
`light.go`, `anim.go`, `assets.go` placeholder generator, `hud.go`/`menu.go` panels.

## Command line tools

```sh
go test ./...                          # all tests
go run ./cmd/dqgen -seed 42            # ASCII map of seed 42 (same seed = same map, always)
go run ./cmd/dqgen -seed 42 -json      # full dungeon as JSON
go run ./cmd/dqgen -seed 1 -count 500  # generator statistics
go run ./cmd/dqsim -seed 7 -v          # play one quest with bot heroes vs Zargon AI, print the log
go run ./cmd/dqsim -seed 1 -n 200      # outcome statistics (use this after tuning)
```

## Packages

| Package | Content |
|---|---|
| `rng` | own PRNG (xoshiro256**), seed stream derivation |
| `dice` | combat dice (3 skulls, 2 white shields, 1 black shield) and red d6 |
| `wfc` | generic Wave Function Collapse solver |
| `dungeon` | board model, WFC modules, generator, content placement, ASCII render |
| `rules` | game state, actions, turn flow, combat, traps, spells, Zargon AI, campaign |
| `bot` | simple hero AI used by simulations and tests |
| `tiles` | placeholder icon generator and PNG loader |
| `render` | game state → Scene (sprites, walls, texts); pure-Go compositor and video recorder |
| `ctrl` | GUI logic without graphics: clicks, buttons, text commands, highlights, save/load |
| `campaign` | campaign state: party, quest progression, recruiting, save/load |
| `ui` | menu screens as data (labels/buttons in columns) and the screen flow |
| `cmd/dqgui` | raylib front end (draws `render` scenes and `ui` views, forwards input) |
| `cmd/isometricgame` | textured isometric raylib front end (own scene builder, same `ctrl`/`ui`) |

## Tuning: where values are adjusted

All game numbers are plain Go data. After changing any of them, run
`go test ./...` and `go run ./cmd/dqsim -seed 1 -n 200` to see the effect.

| What | File | Symbol |
|---|---|---|
| **Monster stats incl. minimum movement (`MinMove`)** — currently 0 for all monsters (designer decision: a monster may always stay put); adjust per monster here | `rules/data.go` | `MonsterDefs` (last field of each entry is `MinMove`) |
| Rest hearing range (12 squares) | `rules/types.go` | `RestHearing` in `DefaultRules()` |
| Hero classes (Body, Mind, starting weapon, spell groups) | `rules/data.go` | `Classes` |
| Base attack, base (minimum) movement, movement cap | `rules/data.go` | `BaseAttack`, `BaseMovement`, `MaxMovement` |
| Weapons, armour, item prices | `rules/data.go` | `Weapons`, `Armour`, `ItemCosts` |
| Spells and spell groups | `rules/data.go` (definitions), `rules/spells.go` (effects/values) | `Spells`, `SpellGroups` |
| Treasure deck | `rules/data.go` | `TreasureDeck` |
| Rule variants (revised vs original), rest hearing range | `rules/types.go` | `RuleSet`, `DefaultRules()` |
| Dungeon size, rooms, traps, chests, secret doors, goal mix | `dungeon/generate.go` | `Config`, `DefaultConfig()` |
| WFC look (room sizes, corridor shapes, door frequency) | `dungeon/generate.go` | `Weights` in `DefaultConfig()` |
| Monster pools, bosses, wandering monster per difficulty | `dungeon/content.go` | `monsterPools`, `bossByDifficulty`, `wanderingByDifficulty` |
| Trap mix, quest artifacts | `dungeon/content.go` | `trapKinds`, `questArtifacts` |
| Placeholder icon shapes/colours, tile size, wall thickness | `tiles/tiles.go` | `specs()`, `Size`, `WallThick` |
| Campaign length, difficulty curve | `campaign/campaign.go` | `DefaultQuests`, `Difficulty()` |
| Items sold in the Armory / Alchemist | `ui/app.go` | `armoryItems()`, alchemist list in `campView` |

**Note:** changing anything in `dungeon/` (config defaults, weights, pools)
changes the dungeon produced by every seed. The golden test
`dungeon/golden_test.go` will fail on purpose; update the fingerprints only if
the change is intended (and, after the first release, bump the generator
version so old seeds keep their maps). Changing `rules/` data does not change
maps, only play.
