// Package rules is the Dungeon Quest rule engine.
//
// The engine is a deterministic state machine: a Game is created from a
// GameConfig (seed + options) and advanced only through Apply(Action). All
// dice come from one seeded RNG stored in the Game, so
//
//	NewGame(cfg) + the same sequence of Actions  =>  identical Game and log.
//
// An Action is validated completely before any state changes; a rejected
// action returns an error and leaves the Game untouched.
package rules

import (
	"dungeonrules/dice"
	"dungeonrules/dungeon"
	"dungeonrules/rng"
)

// Pos is re-exported for convenience.
type Pos = dungeon.Pos

// Phase of the round.
type Phase string

const (
	PhaseHeroes Phase = "heroes"
	PhaseZargon Phase = "zargon"
	// PhaseRest: a hero is resting and a human Zargon moves the monsters
	// that hear the party (see Game.Rest). Ends with end_rest.
	PhaseRest Phase = "rest"
	PhaseOver Phase = "over"
)

// Outcome of a finished quest.
type Outcome string

const (
	OutcomeNone    Outcome = ""
	OutcomeVictory Outcome = "victory" // goal done and survivors back on the stairs
	OutcomeRetreat Outcome = "retreat" // survivors left without completing the goal
	OutcomeDefeat  Outcome = "defeat"  // all heroes dead
	OutcomeTimeout Outcome = "timeout" // RuleSet.MaxRounds exceeded
)

// HeroEffects are temporary spell / potion effects.
type HeroEffects struct {
	AttackBonusNext int  `json:"attack_bonus_next,omitempty"` // Courage, Potion of Strength
	DefendBonusNext int  `json:"defend_bonus_next,omitempty"` // Potion of Defense
	RockSkin        bool `json:"rock_skin,omitempty"`         // +1 defend until wounded
	SwiftWind       bool `json:"swift_wind,omitempty"`        // double movement dice next move
	VeilOfMist      bool `json:"veil_of_mist,omitempty"`      // pass through monsters next move
	PassRock        bool `json:"pass_rock,omitempty"`         // move through walls next move
	Brace           bool `json:"brace,omitempty"`             // +1 defend die until own next turn
}

// Hero is a player character. Heroes persist between quests (campaign).
type Hero struct {
	ID          int            `json:"id"`
	Name        string         `json:"name"`
	Class       string         `json:"class"`
	Pos         Pos            `json:"pos"`
	Body        int            `json:"body"`
	MaxBody     int            `json:"max_body"`
	Mind        int            `json:"mind"`
	MaxMind     int            `json:"max_mind"`
	Weapon      string         `json:"weapon"`
	Armour      []string       `json:"armour,omitempty"`
	Items       map[string]int `json:"items,omitempty"`
	Gold        int            `json:"gold"`
	SpellGroups []string       `json:"spell_groups,omitempty"`
	Spells      []string       `json:"spells,omitempty"` // still castable this quest
	Dead        bool           `json:"dead,omitempty"`
	Escaped     bool           `json:"escaped,omitempty"`
	InPit       bool           `json:"in_pit,omitempty"`
	Effects     HeroEffects    `json:"effects"`
	Searched    []int          `json:"searched_rooms,omitempty"` // rooms searched for treasure
	Artifacts   []string       `json:"artifacts,omitempty"`
	LeftBy      string         `json:"left_by,omitempty"` // "exit" or "stairs" once escaped
	QuestsDone  int            `json:"quests_done"`
}

// HasArtifact reports whether the hero carries the named artifact.
func (h *Hero) HasArtifact(name string) bool { return indexOf(h.Artifacts, name) >= 0 }

// OnBoard reports whether the hero is a living figure on the board.
func (h *Hero) OnBoard() bool { return !h.Dead && !h.Escaped }

// Shocked heroes have zero Mind points.
func (h *Hero) Shocked() bool { return h.Mind <= 0 }

// HasSpell reports whether the spell can still be cast this quest.
func (h *Hero) HasSpell(id string) bool { return indexOf(h.Spells, id) >= 0 }

// MonsterEffects are temporary conditions on monsters.
type MonsterEffects struct {
	Asleep    bool `json:"asleep,omitempty"`
	SkipTurns int  `json:"skip_turns,omitempty"`
}

// Monster is a Zargon-controlled figure.
type Monster struct {
	ID       int            `json:"id"`
	Type     string         `json:"type"`
	Pos      Pos            `json:"pos"`
	Body     int            `json:"body"`
	MaxBody  int            `json:"max_body"`
	Mind     int            `json:"mind"`
	Attack   int            `json:"attack"`
	Defend   int            `json:"defend"`
	Move     int            `json:"move"`
	MinMove  int            `json:"min_move"`
	MoveLeft int            `json:"move_left"` // squares available this Zargon turn
	Undead   bool           `json:"undead,omitempty"`
	Boss     bool           `json:"boss,omitempty"`
	Dead     bool           `json:"dead,omitempty"`
	Revealed bool           `json:"revealed,omitempty"` // placed on the board (seen by heroes)
	Effects  MonsterEffects `json:"effects"`

	// Per Zargon turn bookkeeping.
	Moved    bool `json:"moved,omitempty"`
	Acted    bool `json:"acted,omitempty"`
	Disabled bool `json:"disabled,omitempty"` // asleep / tempest this turn
}

// Alive reports whether the monster is on the board.
func (m *Monster) Alive() bool { return !m.Dead }

// DoorState is the dynamic state of a dungeon door.
type DoorState struct {
	Open       bool `json:"open,omitempty"`
	Discovered bool `json:"discovered,omitempty"` // secret doors only
}

// TrapState is the dynamic state of a floor trap.
type TrapState struct {
	Discovered bool `json:"discovered,omitempty"`
	Sprung     bool `json:"sprung,omitempty"`
	Disarmed   bool `json:"disarmed,omitempty"`
}

// ChestState is the dynamic state of a chest.
type ChestState struct {
	TrapDiscovered bool `json:"trap_discovered,omitempty"`
	TrapGone       bool `json:"trap_gone,omitempty"`
	Looted         bool `json:"looted,omitempty"`
}

// Loot is everything a dead hero carried, left where he fell. Any hero on or
// next to the square can pick it all up (free action). Weapons and armour
// become spare items of the finder (equip them between quests).
type Loot struct {
	Pos       Pos            `json:"pos"`
	Owner     string         `json:"owner"`
	Artifacts []string       `json:"artifacts,omitempty"`
	Gold      int            `json:"gold,omitempty"`
	Items     map[string]int `json:"items,omitempty"` // potions, tool kit, weapons and armour
}

// RestState is an open rest window: the resting group and the monsters that
// hear it (only those may move/attack until end_rest).
type RestState struct {
	Hero      int   `json:"hero"`
	Group     []int `json:"group"`     // hero ids resting
	Listeners []int `json:"listeners"` // monster ids that may act
	Surprised bool  `json:"surprised"`
}

// MoveState tracks the "move then act, or act then move" rule.
type MoveState int

const (
	MoveNotStarted MoveState = iota
	MoveInProgress           // dice rolled, squares may be spent
	MoveDone                 // no more movement this turn
)

// TurnState is the bookkeeping of the active hero's turn.
type TurnState struct {
	Hero       int       `json:"hero"` // index into Game.Heroes
	Move       MoveState `json:"move"`
	MoveRoll   []int     `json:"move_roll,omitempty"`
	MoveLeft   int       `json:"move_left"`
	ActionDone bool      `json:"action_done,omitempty"`
	Ended      bool      `json:"ended,omitempty"` // e.g. fell into a pit: only end_turn/drink allowed
}

// Event is one entry of the game log. Msg is human readable; the other fields
// are structured data for UIs.
type Event struct {
	Round  int          `json:"round"`
	Kind   string       `json:"kind"`
	Actor  string       `json:"actor,omitempty"`
	Target string       `json:"target,omitempty"`
	Combat []dice.Face  `json:"combat,omitempty"`
	Defend []dice.Face  `json:"defend,omitempty"`
	Red    []int        `json:"red,omitempty"`
	Amount int          `json:"amount,omitempty"`
	Pos    *dungeon.Pos `json:"pos,omitempty"`
	Msg    string       `json:"msg"`
}

// RuleSet holds rule variants. The project baseline (DefaultRules) is the
// original booklet rules, replaced by the Revised System Rules wherever the
// two conflict. Each Revised* flag can be switched off to get the original
// behaviour back. Revised rules that need attributes the classic heroes do
// not have (Magic points, levels, skills) are not part of the baseline yet.
type RuleSet struct {
	// AutoDrinkHealing makes a hero at 0 Body drink a healing potion
	// automatically (the booklet lets the player do it "immediately").
	AutoDrinkHealing bool `json:"auto_drink_healing"`
	// RevisedFallingBlock: red die decides forward (even) / back (odd).
	RevisedFallingBlock bool `json:"revised_falling_block"`
	// RevisedMovement: roll + BaseMovement (2), capped at 12; plate mail
	// gives -2 instead of "one red die only".
	RevisedMovement bool `json:"revised_movement"`
	// RevisedMonsterMovement: monsters roll 2 red dice each turn, clamped to
	// [MinMove, Move], instead of always having their full Move.
	RevisedMonsterMovement bool `json:"revised_monster_movement"`
	// RevisedComatose: at 0 Mind a hero cannot roll defend dice (instead of
	// defending with 2) and recovers 1 Mind when no enemy is in sight.
	RevisedComatose bool `json:"revised_comatose"`
	// RevisedSpells: lowest-level revised values (Water of Healing 2,
	// Ball of Flame 3 damage with each 6 saving) instead of original values.
	RevisedSpells bool `json:"revised_spells"`
	// Rest enables the revised Rest action; Brace enables sacrificing the
	// action for one extra defend die until the hero's next turn.
	Rest  bool `json:"rest"`
	Brace bool `json:"brace"`
	// RestHearing: monsters within this many squares (walking distance,
	// closed doors block) move toward a resting party and may surprise it.
	// 0 disables monster movement during rest.
	RestHearing int `json:"rest_hearing"`
	// MaxRounds ends the game with OutcomeTimeout (0 = unlimited).
	MaxRounds int `json:"max_rounds"`
}

// DefaultRules returns the project baseline: original rules with revised
// replacements on conflicts.
func DefaultRules() RuleSet {
	return RuleSet{
		AutoDrinkHealing: true, RevisedFallingBlock: true, RevisedMovement: true,
		RevisedMonsterMovement: true, RevisedComatose: true, RevisedSpells: true,
		Rest: true, Brace: true, RestHearing: 12,
	}
}

// OriginalRules returns the booklet's original rules only.
func OriginalRules() RuleSet { return RuleSet{AutoDrinkHealing: true} }

// HeroSetup creates a new hero.
type HeroSetup struct {
	Class       string   `json:"class"`
	Name        string   `json:"name"`
	SpellGroups []string `json:"spell_groups,omitempty"`
}

// GameConfig fully determines a new game.
type GameConfig struct {
	Seed    uint64         `json:"seed,string"`
	Dungeon dungeon.Config `json:"dungeon"`
	Rules   RuleSet        `json:"rules"`
	// HumanZargon: Zargon's turn is played by a person through monster
	// actions. Default (false) is the built-in AI (see Game.RunAI).
	HumanZargon bool `json:"human_zargon,omitempty"`
	// Either Heroes (fresh characters) or Party (campaign heroes) is used.
	Heroes []HeroSetup `json:"heroes,omitempty"`
	Party  []*Hero     `json:"party,omitempty"`
}

// Game is the complete, serialisable state of a quest in progress.
type Game struct {
	Config  GameConfig       `json:"config"`
	Dungeon *dungeon.Dungeon `json:"dungeon"`
	RNG     *rng.Rand        `json:"rng"`

	Phase   Phase     `json:"phase"`
	Outcome Outcome   `json:"outcome"`
	Round   int       `json:"round"`
	Turn    TurnState `json:"turn"`

	Heroes   []*Hero      `json:"heroes"`
	Monsters []*Monster   `json:"monsters"`
	Doors    []DoorState  `json:"doors"`
	Traps    []TrapState  `json:"traps"`
	Chests   []ChestState `json:"chests"`
	Revealed []bool       `json:"revealed"` // squares seen by the heroes
	Fallen   []bool       `json:"fallen"`   // squares blocked by sprung falling blocks

	Deck      []int `json:"deck"`      // treasure card ids still in the deck
	Removed   []int `json:"removed"`   // valuable cards drawn this quest
	Fireburst []int `json:"fireburst"` // rooms with a pending fireburst

	// Quest progress.
	GoalDone      bool   `json:"goal_done"` // objectives achieved, head for the exit
	BossKilled    bool   `json:"boss_killed"`
	ArtifactFound bool   `json:"artifact_found"`
	ArtifactOut   bool   `json:"artifact_out"`  // carried out through the exit door
	ArtifactLost  bool   `json:"artifact_lost"` // claimed by monsters
	ExitOpen      bool   `json:"exit_open"`
	Loot          []Loot `json:"loot,omitempty"` // items dropped by dead heroes

	Rest *RestState `json:"rest,omitempty"` // open rest window (human Zargon)

	History []Action `json:"history"` // every accepted action, for replay
	Log     []Event  `json:"log"`
}

func indexOf(xs []string, s string) int {
	for i, x := range xs {
		if x == s {
			return i
		}
	}
	return -1
}

func containsInt(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}
