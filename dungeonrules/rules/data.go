package rules

// Static game data. Values follow the original rule booklet where it gives
// numbers; where the booklet defers to cards or the Information Screen the
// classic values are used. Everything is plain data so it can later be loaded
// from JSON/YAML without touching engine code.

// ClassDef describes a hero archetype.
type ClassDef struct {
	Name        string
	Body, Mind  int
	Weapon      string
	SpellGroups int  // number of elemental groups chosen at setup
	Disarm      bool // innate trap disarming (Dwarf)
	NoArmour    bool // cannot wear armour / large weapons (Wizard)
	StoneDice   int  // dice rolled to force a stone doorway (0 = cannot)
}

// Classes are the four original heroes.
var Classes = map[string]ClassDef{
	"Barbarian": {Name: "Barbarian", Body: 8, Mind: 2, Weapon: "broadsword", StoneDice: 3},
	"Dwarf":     {Name: "Dwarf", Body: 7, Mind: 3, Weapon: "shortsword", Disarm: true, StoneDice: 2},
	"Elf":       {Name: "Elf", Body: 6, Mind: 4, Weapon: "shortsword", SpellGroups: 1, StoneDice: 2},
	"Wizard":    {Name: "Wizard", Body: 4, Mind: 6, Weapon: "dagger", SpellGroups: 3, NoArmour: true},
}

// HeroOrder is the default seating / turn order.
var HeroOrder = []string{"Barbarian", "Dwarf", "Elf", "Wizard"}

// MonsterDef holds Monster Chart values. Move is the maximum movement;
// MinMove is the revised-rules minimum movement. Designer decision: 0 for
// every monster (a monster may always stay put, e.g. to guard a place).
type MonsterDef struct {
	Name                             string
	Move, Attack, Defend, Body, Mind int
	Undead                           bool
	MinMove                          int
}

// MonsterDefs is the Monster Chart (classic values).
var MonsterDefs = map[string]MonsterDef{
	"Goblin":        {"Goblin", 10, 2, 1, 1, 1, false, 0},
	"Orc":           {"Orc", 8, 3, 2, 1, 2, false, 0},
	"Fimir":         {"Fimir", 6, 3, 3, 2, 3, false, 0},
	"Skeleton":      {"Skeleton", 6, 2, 2, 1, 0, true, 0},
	"Zombie":        {"Zombie", 5, 2, 3, 1, 0, true, 0},
	"Mummy":         {"Mummy", 4, 3, 4, 2, 0, true, 0},
	"Chaos Warrior": {"Chaos Warrior", 7, 3, 4, 3, 3, false, 0},
	"Gargoyle":      {"Gargoyle", 6, 4, 5, 3, 4, false, 0},
}

// Revised-rules constants.
const (
	BaseAttack   = 1  // dice without a weapon; weapons add Bonus
	BaseMovement = 2  // squares added to every movement roll
	MaxMovement  = 12 // movement cap
)

// WeaponDef describes an Armory weapon (revised table: attack dice =
// BaseAttack + Bonus, which gives the classic values for the four heroes).
type WeaponDef struct {
	Name       string
	Bonus      int
	Diagonal   bool
	Ranged     bool
	TwoHanded  bool
	NoShield   bool // bow
	Concussion bool // battle axe: all skulls => target loses 1 Mind
	WizardOK   bool
	MinBody    int
	Cost       int
}

var Weapons = map[string]WeaponDef{
	"dagger":     {Name: "dagger", Bonus: 0, WizardOK: true, Cost: 25},
	"staff":      {Name: "staff", Bonus: 0, Diagonal: true, TwoHanded: true, WizardOK: true, Cost: 100},
	"shortsword": {Name: "shortsword", Bonus: 1, MinBody: 4, Cost: 150},
	"broadsword": {Name: "broadsword", Bonus: 2, MinBody: 5, Cost: 250},
	"longsword":  {Name: "longsword", Bonus: 2, Diagonal: true, TwoHanded: true, MinBody: 5, Cost: 350},
	"battleaxe":  {Name: "battleaxe", Bonus: 3, TwoHanded: true, Concussion: true, MinBody: 7, Cost: 450},
	"bow":        {Name: "bow", Bonus: 1, Ranged: true, TwoHanded: true, NoShield: true, Cost: 200},
	"crossbow":   {Name: "crossbow", Bonus: 1, Ranged: true, Cost: 350},
}

// ArmourDef describes wearable protection (revised table).
type ArmourDef struct {
	Name        string
	Defend      int
	Shield      bool
	MovePenalty int // plate mail: -2 to every movement roll
	MinBody     int
	Cost        int
}

var Armour = map[string]ArmourDef{
	"helmet":    {Name: "helmet", Defend: 1, MinBody: 5, Cost: 125},
	"shield":    {Name: "shield", Defend: 1, Shield: true, MinBody: 5, Cost: 150},
	"chainmail": {Name: "chainmail", Defend: 1, MinBody: 5, Cost: 500},
	"platemail": {Name: "platemail", Defend: 2, MovePenalty: 2, MinBody: 6, Cost: 850},
}

// ItemCosts lists other buyable items.
var ItemCosts = map[string]int{
	"toolkit":        250,
	"potion_healing": 75,
}

// Spell targets.
const (
	TargetSelfOrAlly = "ally"
	TargetEnemy      = "enemy"
)

// SpellDef describes a hero spell card. Effects are implemented in spells.go.
type SpellDef struct {
	ID     string
	Name   string
	Group  string
	Target string
}

// SpellGroups lists the four elemental groups (3 cards each). The Wizard
// chooses three groups, the Elf one.
var SpellGroups = map[string][]string{
	"earth": {"rock_skin", "heal_body", "pass_through_rock"},
	"fire":  {"fire_of_wrath", "courage", "ball_of_flame"},
	"air":   {"swift_wind", "tempest", "genie"},
	"water": {"water_of_healing", "veil_of_mist", "sleep"},
}

// GroupOrder is the canonical iteration order of spell groups.
var GroupOrder = []string{"earth", "fire", "air", "water"}

var Spells = map[string]SpellDef{
	"rock_skin":         {"rock_skin", "Rock Skin", "earth", TargetSelfOrAlly},
	"heal_body":         {"heal_body", "Heal Body", "earth", TargetSelfOrAlly},
	"pass_through_rock": {"pass_through_rock", "Pass Through Rock", "earth", TargetSelfOrAlly},
	"fire_of_wrath":     {"fire_of_wrath", "Fire of Wrath", "fire", TargetEnemy},
	"courage":           {"courage", "Courage", "fire", TargetSelfOrAlly},
	"ball_of_flame":     {"ball_of_flame", "Ball of Flame", "fire", TargetEnemy},
	"swift_wind":        {"swift_wind", "Swift Wind", "air", TargetSelfOrAlly},
	"tempest":           {"tempest", "Tempest", "air", TargetEnemy},
	"genie":             {"genie", "Genie", "air", TargetEnemy},
	"water_of_healing":  {"water_of_healing", "Water of Healing", "water", TargetSelfOrAlly},
	"veil_of_mist":      {"veil_of_mist", "Veil of Mist", "water", TargetSelfOrAlly},
	"sleep":             {"sleep", "Sleep", "water", TargetEnemy},
}

// Card kinds in the treasure deck.
const (
	CardGold      = "gold"
	CardPotion    = "potion"
	CardWandering = "wandering_monster"
	CardHazard    = "hazard"
	CardPoison    = "poison"
	CardMagicTrap = "magical_trap"
	CardNothing   = "nothing"
)

// Card is one treasure card. "Valuable" cards (gold, potions) are removed
// from the deck until the next quest; the others are returned.
type Card struct {
	Kind   string
	Amount int
	Item   string
}

// Valuable reports whether the card leaves the deck when drawn.
func (c Card) Valuable() bool { return c.Kind == CardGold || c.Kind == CardPotion }

// TreasureDeck is the 24 card deck (index = card id).
var TreasureDeck = []Card{
	{CardGold, 25, ""}, {CardGold, 25, ""}, {CardGold, 25, ""},
	{CardGold, 50, ""}, {CardGold, 50, ""}, {CardGold, 100, ""}, {CardGold, 60, ""},
	{CardPotion, 0, "potion_healing"}, {CardPotion, 0, "potion_healing"},
	{CardPotion, 0, "potion_strength"}, {CardPotion, 0, "potion_defense"},
	{CardWandering, 0, ""}, {CardWandering, 0, ""}, {CardWandering, 0, ""},
	{CardWandering, 0, ""}, {CardWandering, 0, ""}, {CardWandering, 0, ""},
	{CardHazard, 1, ""}, {CardHazard, 1, ""},
	{CardPoison, 1, ""}, {CardPoison, 1, ""},
	{CardMagicTrap, 3, ""},
	{CardNothing, 0, ""}, {CardNothing, 0, ""},
}
