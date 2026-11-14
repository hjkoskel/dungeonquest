package rules

import (
	"errors"
	"fmt"

	"dungeonrules/dungeon"
)

// ActionType names an action. Hero actions are valid in PhaseHeroes for the
// active hero, monster actions in PhaseZargon.
type ActionType string

const (
	// Free actions (any number per turn).
	ActRollMove ActionType = "roll_move" // roll red dice, starts movement
	ActMove     ActionType = "move"      // walk Path (a prefix of the roll)
	ActOpenDoor ActionType = "open_door" // Target = door id
	ActDrink    ActionType = "drink"     // Item
	ActPassItem ActionType = "pass_item" // Target = hero id, Item
	ActLeave    ActionType = "leave"     // leave via the open exit door, or retreat up the stairway
	ActPickUp   ActionType = "pick_up"   // take loot on/next to the hero
	ActEndTurn  ActionType = "end_turn"

	// The one action per turn.
	ActAttack         ActionType = "attack"          // Target = monster id
	ActCast           ActionType = "cast"            // Spell, Target, TargetHero
	ActSearchTreasure ActionType = "search_treasure" //
	ActSearchSecret   ActionType = "search_secret"   //
	ActSearchTraps    ActionType = "search_traps"    //
	ActDisarm         ActionType = "disarm"          // Target = trap id (or chest id with Chest)
	ActRest           ActionType = "rest"            // revised: recover Body/Mind when no enemy is near
	ActDefend         ActionType = "defend"          // revised: +1 defend die until next turn

	// Zargon.
	ActMonsterMove   ActionType = "monster_move"   // Actor = monster id, Path
	ActMonsterAttack ActionType = "monster_attack" // Actor = monster id, Target = hero id
	ActEndZargonTurn ActionType = "end_zargon_turn"
	ActEndRest       ActionType = "end_rest" // human Zargon closes the rest window
)

// Action is a player (or Zargon) command. It is plain data so it can be sent
// over the network, stored and replayed.
type Action struct {
	Type       ActionType    `json:"type"`
	Actor      int           `json:"actor"` // hero id / monster id
	Target     int           `json:"target,omitempty"`
	TargetHero bool          `json:"target_hero,omitempty"`
	Chest      bool          `json:"chest,omitempty"`
	Path       []dungeon.Pos `json:"path,omitempty"`
	Spell      string        `json:"spell,omitempty"`
	Item       string        `json:"item,omitempty"`
}

// Errors returned by Apply.
var (
	ErrGameOver    = errors.New("game is over")
	ErrWrongPhase  = errors.New("not allowed in this phase")
	ErrNotYourTurn = errors.New("not this hero's turn")
	ErrTurnEnded   = errors.New("turn has ended, only end_turn or drink allowed")
	ErrActionUsed  = errors.New("action already used this turn")
)

// Apply validates and executes an action, returning the new log events.
func (g *Game) Apply(a Action) ([]Event, error) {
	if g.Phase == PhaseOver {
		return nil, ErrGameOver
	}
	start := len(g.Log)
	var err error
	switch a.Type {
	case ActRollMove, ActMove, ActOpenDoor, ActDrink, ActPassItem, ActLeave, ActEndTurn, ActPickUp,
		ActAttack, ActCast, ActSearchTreasure, ActSearchSecret, ActSearchTraps, ActDisarm, ActRest, ActDefend:
		err = g.applyHero(a)
	case ActMonsterMove, ActMonsterAttack, ActEndZargonTurn, ActEndRest:
		err = g.applyZargon(a)
	default:
		err = fmt.Errorf("unknown action %q", a.Type)
	}
	if err != nil {
		return nil, err
	}
	g.History = append(g.History, a)
	g.checkOutcome()
	return g.Log[start:], nil
}

func (g *Game) applyHero(a Action) error {
	if g.Phase != PhaseHeroes {
		return ErrWrongPhase
	}
	h := g.CurrentHero()
	if h == nil || h.ID != a.Actor {
		return ErrNotYourTurn
	}
	t := &g.Turn
	if t.Ended && a.Type != ActEndTurn && a.Type != ActDrink {
		return ErrTurnEnded
	}
	switch a.Type {
	case ActEndTurn:
		g.log("end_turn", h.Name, "", "%s ends the turn", h.Name)
		g.nextHero()
		return nil
	case ActRollMove:
		return g.rollMove(h)
	case ActMove:
		return g.moveHero(h, a.Path)
	case ActOpenDoor:
		return g.openDoor(h, a.Target)
	case ActDrink:
		return g.drink(h, a.Item)
	case ActPassItem:
		return g.passItem(h, a.Target, a.Item)
	case ActLeave:
		return g.leave(h)
	case ActPickUp:
		return g.pickUp(h)
	}

	// Remaining types consume the turn's single action.
	if t.ActionDone {
		return ErrActionUsed
	}
	var err error
	switch a.Type {
	case ActAttack:
		err = g.heroAttack(h, a.Target)
	case ActCast:
		err = g.castSpell(h, a.Spell, a.Target, a.TargetHero)
	case ActSearchTreasure:
		err = g.searchTreasure(h)
	case ActSearchSecret:
		err = g.searchSecret(h)
	case ActSearchTraps:
		err = g.searchTraps(h)
	case ActDisarm:
		err = g.disarm(h, a.Target, a.Chest)
	case ActRest:
		err = g.rest(h)
	case ActDefend:
		err = g.brace(h)
	}
	return err
}

// useAction marks the action as spent. Moving after an action is allowed only
// if movement had not started yet.
func (g *Game) useAction() {
	g.Turn.ActionDone = true
	if g.Turn.Move == MoveInProgress {
		g.endMovement()
	}
}

// endTurnNow implements "this ends your turn" (pits, traps...).
func (g *Game) endTurnNow() {
	g.Turn.Ended = true
	g.Turn.ActionDone = true
	g.endMovement()
}

func (g *Game) endMovement() {
	g.Turn.Move = MoveDone
	g.Turn.MoveLeft = 0
	if h := g.CurrentHero(); h != nil {
		h.Effects.VeilOfMist = false
		if h.Effects.PassRock {
			h.Effects.PassRock = false
			if h.OnBoard() && g.Dungeon.At(h.Pos).Kind == dungeon.Solid {
				g.killHero(h, h.Name+" is trapped forever in solid rock")
			}
		}
	}
}
