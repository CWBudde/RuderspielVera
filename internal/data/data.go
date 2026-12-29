// Package data holds the embedded, hand-editable rule data of Ruderspiel (cards, calendar,
// competitions and all tunable numbers) and loads it into validated, typed structs.
//
// The structs use plain strings for enums so this package does not depend on the engine; the
// engine converts them into its contract types.
package data

import (
	"embed"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"sync"
)

//go:embed *.json
var files embed.FS

// StatNames are the stat keys used in stat maps.
var StatNames = []string{"kraft", "ausdauer", "geschwindigkeit", "technik", "motivation"}

// Crew aggregation modes (rules.json crewAggregation): how one stat is aggregated over the
// rowers of a crew. The median of an even count is the mean of the two middle values.
const (
	AggMean       = "mean"       // arithmetic mean
	AggMedian     = "median"     // median
	AggMeanMedian = "meanMedian" // (mean + median) / 2
	AggMedianMax  = "medianMax"  // (median + max) / 2
)

// Race cox modes (competitions.json race "cox").
const (
	CoxRequired = "required" // the boat must row with a cox
	CoxOptional = "optional" // a cox may be added
)

// AggModes are the valid crew aggregation modes.
var AggModes = []string{AggMean, AggMedian, AggMeanMedian, AggMedianMax}

// Rower is one starting rower card.
type Rower struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Age       string         `json:"age"`    // kinder | b | a
	Gender    string         `json:"gender"` // w | m
	Archetype string         `json:"archetype"`
	Rank      int            `json:"rank"` // sum of the five starting stats
	Stats     map[string]int `json:"stats"`
	ArtKey    string         `json:"artKey"`
}

// Boat is a boat card. At the start every player is dealt one random city boat per class and a
// copy of every starter boat (the eight Kraftwerk); the undealt city boats join the draft pool.
// HumanOffer boats never enter the pool: each human player is offered a copy in the last draft
// before the competition that rows them (the eights Pizza-Express and Paintrain before the
// RVB-Endspurt), at the cost of that draft pick.
type Boat struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Class      string `json:"class"` // 1x | 2x | 4x | 8x
	Value      int    `json:"value"`
	Group      string `json:"group"` // city | premium | eight
	City       bool   `json:"city,omitempty"`
	Starter    bool   `json:"starter,omitempty"`    // every player gets a copy at the start
	HumanOffer bool   `json:"humanOffer,omitempty"` // offered to human players only, see above
	ArtKey     string `json:"artKey"`
}

// TrainerEffect applies per seat (or per boat, see Rules.TrainerPerSeat) when weather and context
// match (empty = any). An effect with Ages is an age bonus: it counts once per rower of one of
// these ages in the boat instead of once per seat (per boat: once if any rower matches).
type TrainerEffect struct {
	Weather string   `json:"weather,omitempty"`
	Context string   `json:"context,omitempty"`
	Ages    []string `json:"ages,omitempty"`
	Value   int      `json:"value"`
}

type Trainer struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Gender      string          `json:"gender"`
	Ability     string          `json:"ability"`
	Description string          `json:"description"`
	Effects     []TrainerEffect `json:"effects"`
	ArtKey      string          `json:"artKey"`
}

// EventType is a personal event card type (Regelwerk §12.2 plus PoC additions).
//
// Besides the hard-wired types (phoenix, tausch, …) a card can be fully data-driven: Stats are
// applied once when the card is dealt, Bonus is added to the rower's entry at every competition
// that matches Scope, Context and (if set) one of Weathers.
type EventType struct {
	Type        string `json:"type"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Weight      int    `json:"weight"`
	Stat        string `json:"stat,omitempty"` // stat events only
	Value       int    `json:"value"`
	// Scope says where the card can still matter: "water", "ergo" or "any". A water or ergo card is
	// only dealt while a matching competition (and Context, if set) is still ahead.
	Scope    string         `json:"scope"`
	Stats    map[string]int `json:"stats,omitempty"`    // immediate stat changes
	Bonus    int            `json:"bonus,omitempty"`    // per-rower entry bonus at matching competitions
	Weathers []string       `json:"weathers,omitempty"` // bonus only in one of these weathers
	Context  string         `json:"context,omitempty"`  // bonus only at competitions with this context
	// NotInSeasons lists the seasons (rules.json sectionSeasons) in which the card is never dealt.
	NotInSeasons []string `json:"notInSeasons,omitempty"`
}

// Ereignis is a global modifier card.
type Ereignis struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Weight      int    `json:"weight"`
	Effect      string `json:"effect"`
	// Scope ("water", "ergo", "any") says which competition the card is meant for: a water or ergo
	// card is only drawn when the next competition is of that kind, and its competition modifier
	// is consumed by the next competition of that kind.
	Scope   string             `json:"scope"`
	Weather string             `json:"weather,omitempty"` // force_weather
	Stat    string             `json:"stat,omitempty"`    // all_stat, random_rower_stat
	Weights map[string]float64 `json:"weights,omitempty"` // weight_mod: added to the competition weights
	Value   int                `json:"value"`
	// NotInSeasons lists the seasons (rules.json sectionSeasons) in which the card is never drawn.
	NotInSeasons []string `json:"notInSeasons,omitempty"`
}

// Ereignis effect kinds.
const (
	EffTrainingPoints  = "training_points"
	EffKrebsChance     = "krebs_chance"    // value: Krebs probability in per mille (‰)
	EffMaterialChance  = "material_chance" // value: Materialschaden probability in per mille (‰)
	EffRandomRowerStat = "random_rower_stat"
	EffAllStat         = "all_stat"
	EffWeightMod       = "weight_mod"
	EffGuestMod        = "guest_mod" // value: added to every guest stat level
	EffSponsorPick     = "sponsor_pick"
	EffForceWeather    = "force_weather"
	EffNone            = "none"
	EffCityBoatMod     = "city_boat_mod"
	ScopeWater         = "water"
	ScopeErgo          = "ergo"
	ScopeAny           = "any"
)

var ereignisEffects = map[string]bool{
	EffTrainingPoints: true, EffKrebsChance: true, EffMaterialChance: true, EffRandomRowerStat: true,
	EffAllStat: true, EffWeightMod: true, EffGuestMod: true, EffSponsorPick: true, EffForceWeather: true,
	EffNone: true, EffCityBoatMod: true,
}

// waterOnlyEffects are Ereignis effects that only exist at water regattas (weather, incidents,
// boats); their cards must have scope water.
var waterOnlyEffects = map[string]bool{
	EffKrebsChance: true, EffMaterialChance: true, EffForceWeather: true, EffCityBoatMod: true,
}

// CompetitionEffect reports whether an Ereignis effect is a modifier that the next matching
// competition consumes (as opposed to immediate effects and training / draft modifiers).
func CompetitionEffect(effect string) bool {
	return waterOnlyEffects[effect] || effect == EffWeightMod || effect == EffGuestMod
}

// ImmediateEffect reports whether an Ereignis effect is applied when the card is drawn.
func ImmediateEffect(effect string) bool {
	return effect == EffNone || effect == EffAllStat || effect == EffRandomRowerStat
}

// ScopeMatches reports whether a competition is of the kind a scope names: water regattas (incl.
// JTFO) for "water", Ergo-Cups for "ergo", every competition for "any".
func ScopeMatches(scope string, c *Competition) bool {
	switch scope {
	case ScopeWater:
		return c.Water
	case ScopeErgo:
		return c.Kind == kindErgoCup
	default:
		return true
	}
}

type MissionCondition struct {
	Type        string `json:"type"`                  // medal | starts
	Medal       string `json:"medal,omitempty"`       // gold | any
	Class       string `json:"class,omitempty"`       // boat class filter
	Kind        string `json:"kind,omitempty"`        // competition kind filter (regatta|ergocup|jtfo)
	Competition string `json:"competition,omitempty"` // competition id filter
	BadWeather  bool   `json:"badWeather,omitempty"`  // weather must not be normal
	Count       int    `json:"count,omitempty"`       // starts
	Before      string `json:"before,omitempty"`      // competition id deadline (exclusive)
}

type MissionReward struct {
	Type  string `json:"type"` // stat | points
	Value int    `json:"value"`
}

type Mission struct {
	ID         string           `json:"id"`
	Text       string           `json:"text"` // "{name}" is replaced by the rower's name
	RewardText string           `json:"rewardText"`
	Condition  MissionCondition `json:"condition"`
	Reward     MissionReward    `json:"reward"`
}

// Station is one calendar step.
type Station struct {
	ID          string `json:"id"`
	Section     int    `json:"section"`
	Type        string `json:"type"`
	Name        string `json:"name"`
	Info        string `json:"info"`
	Competition string `json:"competition,omitempty"`
	Selection   string `json:"selection,omitempty"`
	Camp        string `json:"camp,omitempty"` // camp station: key into rules.camps; empty = rules.camp
}

type Race struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Class    string   `json:"class"`
	Ages     []string `json:"ages"`
	Genders  []string `json:"genders"`
	Mixed    bool     `json:"mixed,omitempty"`
	Seats    int      `json:"seats"`
	LoanBoat bool     `json:"loanBoat,omitempty"` // a loan boat is provided when no own boat is given
	// Cox is whether the boat rows with a cox (Steuerperson): CoxRequired, CoxOptional or empty
	// (no cox). The cox is not a seat; see Rules.CoxFactor.
	Cox string `json:"cox,omitempty"`
	// GuestOffset is added to the competition's GuestOffset in this race (ergo fours: the crew
	// needs more than each team's best rowers).
	GuestOffset float64 `json:"guestOffset,omitempty"`
	// Guests are the IDs (guests.json) of the real clubs that start as guest crews in this race
	// when a game plays with guests, at most MaxGuestsPerRace, strongest first.
	Guests []string `json:"guests,omitempty"`
	// TextKey is the catalog key of the race name (see TextEntries). Race IDs repeat across JTFO
	// variants with different names, so the key includes the competition and variant.
	TextKey string `json:"-"`
}

type Competition struct {
	ID       string             `json:"-"`
	Name     string             `json:"name"`
	Kind     string             `json:"kind"` // regatta | ergocup | jtfo
	Context  string             `json:"context,omitempty"`
	Water    bool               `json:"water"`
	Weights  map[string]float64 `json:"weights"`
	Races    []Race             `json:"races,omitempty"`
	Variants map[string][]Race  `json:"variants,omitempty"` // JTFO: variant key -> races
	Notes    []string           `json:"notes,omitempty"`
	// Venue is where the competition takes place (a proper name, not translated), e.g.
	// "Maschsee, Hannover". Distance is the race length in metres; 0 when it varies or is unknown.
	Venue    string `json:"venue,omitempty"`
	Distance int    `json:"distance,omitempty"`
	// GuestOffset is added to the guest crews' stat level at this competition.
	GuestOffset float64 `json:"guestOffset,omitempty"`
	// WeatherTable replaces rules.json weatherTable at this water competition (equally likely
	// entries, repeat a weather to make it likelier).
	WeatherTable []string `json:"weatherTable,omitempty"`
}

type Selection struct {
	Count  int            `json:"count"`
	Effect map[string]int `json:"effect,omitempty"` // fixed effect per picked rower; or a mini game
	Hoops  *MiniGame      `json:"hoops,omitempty"`  // Korbwurf mini game instead of a fixed effect
	Ergo   *MiniGame      `json:"ergo,omitempty"`   // ergometer mini game instead of a fixed effect
	// Volleyball is the team mini game after a camp (never in selections.json data): Tries() is
	// the number of rallies and every team rower gets Motivation by the rallies won.
	Volleyball *MiniGame `json:"-"`
	// Murder is the Mörderspiel all players play together after the selection, on top of Effect.
	Murder *Murder  `json:"murder,omitempty"`
	Label  string   `json:"label"`
	Ages   []string `json:"ages,omitempty"` // allowed age groups; empty = everyone
}

// Mini game kinds of a selection.
const (
	MiniGameHoops      = "hoops"
	MiniGameErgo       = "ergo"
	MiniGameVolleyball = "volleyball"
)

// MiniGame returns the selection's mini game and its kind (MiniGameHoops, MiniGameErgo,
// MiniGameVolleyball), or nil.
func (s Selection) MiniGame() (*MiniGame, string) {
	switch {
	case s.Hoops != nil:
		return s.Hoops, MiniGameHoops
	case s.Ergo != nil:
		return s.Ergo, MiniGameErgo
	case s.Volleyball != nil:
		return s.Volleyball, MiniGameVolleyball
	}

	return nil, ""
}

// MiniGame is a selection mini game: every picked rower makes Tries() tries (Korbwurf throws,
// ergometer strokes) and gets Motivation depending on the successes.
type MiniGame struct {
	Motivation []int `json:"motivation"` // Motivation by number of successes (index 0 = none)
	// Chance is the success chance of a simulated try: base + perStat × the rower's Stat, clamped.
	Chance struct {
		Stat    string `json:"stat"`
		Base    int    `json:"base"`
		PerStat int    `json:"perStat"`
		Min     int    `json:"min"`
		Max     int    `json:"max"`
	} `json:"chance"`
}

// Tries is the number of tries per rower.
func (h *MiniGame) Tries() int { return len(h.Motivation) - 1 }

// SuccessChance is the success chance of one simulated try in percent for a rower whose
// Chance.Stat is stat.
func (h *MiniGame) SuccessChance(stat int) int {
	c := h.Chance

	return max(c.Min, min(c.Max, c.Base+c.PerStat*stat))
}

// ExpectedMotivation is the mean Motivation of a rower whose throws are all simulated.
func (h *MiniGame) ExpectedMotivation(stat int) float64 {
	p := float64(h.SuccessChance(stat)) / 100
	n := h.Tries()
	dist := make([]float64, n+1) // dist[k] = probability of k hits so far
	dist[0] = 1

	for range n {
		for k := n; k > 0; k-- {
			dist[k] = dist[k]*(1-p) + dist[k-1]*p
		}

		dist[0] *= 1 - p
	}

	sum := 0.0
	for k, q := range dist {
		sum += q * float64(h.Motivation[k])
	}

	return sum
}

// Murder is the Mörderspiel of the Wanderfahrt: one of all picked rowers is the murderer. Every
// day the rowers go to Places, every evening the players vote. A rower gets Base Motivation,
// PerEvening for every evening survived and maybe Bonus (murderer never caught, or the player's
// last vote named the murderer).
type Murder struct {
	Days       int      `json:"days"`
	Places     []string `json:"places"` // ids; texts are UI keys "murder.place.<id>"
	Base       int      `json:"base"`
	PerEvening int      `json:"perEvening"`
	Bonus      int      `json:"bonus"`
}

// ExpectedMotivation is a rough mean reward of a rower (halfway between worst and best).
func (m *Murder) ExpectedMotivation() float64 {
	return float64(m.Base) + float64(m.PerEvening*m.Days+m.Bonus)/2
}

// Mord is the stand-alone game "Mord auf der Wanderfahrt": the Mörderspiel without a season, played
// for points. The setup depends on the number of players.
type Mord struct {
	Ages      []string             `json:"ages"` // age groups on the tour
	Points    MordPoints           `json:"points"`
	ByPlayers map[string]MordSetup `json:"byPlayers"`
}

// MordPoints are the points of a player at the end of a Mord game.
type MordPoints struct {
	RowerLeft int `json:"rowerLeft"` // per own rower still in (not for murderers' owners)
	RightVote int `json:"rightVote"` // per evening the player accused a murderer (not for murderers' owners)
	Escaped   int `json:"escaped"`   // own murderer never exposed
}

// MordSetup is the size of a Mord game for one player count.
type MordSetup struct {
	Murderers int `json:"murderers"` // each belongs to a different player
	Rowers    int `json:"rowers"`    // per player
	Days      int `json:"days"`
	Votes     int `json:"votes"`   // votes that expose a rower
	Victims   int `json:"victims"` // rowers a murderer may show the clothes peg to per day
	// VictimPoints are the points of a murderer's owner per victim. A single murderer needs more of them.
	VictimPoints int      `json:"victimPoints"`
	Places       []string `json:"places"`
}

// Camp is a Trainingslager: Points on at least MinRowers (0 = no minimum) and at most MaxRowers
// rowers. With Volleyball the trained rowers then play the volleyball mini game as a team.
type Camp struct {
	Points     int       `json:"points"`
	MinRowers  int       `json:"minRowers,omitempty"`
	MaxRowers  int       `json:"maxRowers"`
	Volleyball *MiniGame `json:"volleyball,omitempty"`
}

type Rules struct {
	TrainingPoints int                  `json:"trainingPoints"`
	Camp           Camp                 `json:"camp"`  // default camp
	Camps          map[string]Camp      `json:"camps"` // camps of stations with a camp key
	Selections     map[string]Selection `json:"selections"`
	Incidents      Incidents            `json:"incidents"`
	KrebsPenalty   int                  `json:"krebsPenalty"`
	WeatherTable   []string             `json:"weatherTable"` // default, equally likely entries
	// SectionSeasons maps a calendar section ("1".."12") to its season of the year
	// (fruehling, sommer, herbst, winter); cards can be excluded by season (notInSeasons).
	SectionSeasons       map[string]string `json:"sectionSeasons"`
	EventCardsPerStation []int             `json:"eventCardsPerStation"`
	// ComebackBoost: at an event station, a player in sole or shared last place (not everyone tied)
	// also gets this much on the weakest trainable stat of every rower dealt a card (Aufholjagd).
	ComebackBoost int `json:"comebackBoost"`
	// Mord holds the rules of the stand-alone game "Mord auf der Wanderfahrt".
	Mord Mord `json:"mord"`
	Deal struct {
		// RowersByPlayers is the number of starting rowers per player and age group, by player count.
		RowersByPlayers map[string]map[string]int `json:"rowersByPlayers"`
		MinPerGender    int                       `json:"minPerGender"`
		Trainers        int                       `json:"trainers"`
	} `json:"deal"`
	Draft struct {
		ExtraOffer          int  `json:"extraOffer"`
		TrainersFromSection int  `json:"trainersFromSection"`
		AtLeastOneBoat      bool `json:"atLeastOneBoat"`
	} `json:"draft"`
	MedalPoints struct {
		Gold   int `json:"gold"`
		Silver int `json:"silver"`
	} `json:"medalPoints"`
	WinMotivation WinMotivation     `json:"winMotivation"`
	LoanBoatValue int               `json:"loanBoatValue"`
	JTFOVariants  map[string]string `json:"jtfoVariants"` // player count -> variant key
	// BoatValuePerSeat: a boat's value counts once per seat (1x ×1, 2x ×2, 4x ×4) instead of once.
	BoatValuePerSeat bool `json:"boatValuePerSeat"`
	// TrainerPerSeat: a trainer effect counts once per seat instead of once per boat.
	TrainerPerSeat bool `json:"trainerPerSeat"`
	// BoatValueFactor and TrainerFactor multiply boat values and trainer effects (0 means 1). They
	// may be fractional; each boat part and trainer part is rounded once (BoatPart, TrainerPart).
	BoatValueFactor float64 `json:"boatValueFactor"`
	TrainerFactor   float64 `json:"trainerFactor"`
	// BaseStatWeight is added to every stat's competition weight (missing weights count as 0), so
	// every stat counts at every competition. Ereignis weight modifiers apply on top.
	BaseStatWeight float64 `json:"baseStatWeight"`
	// CrewAggregation is how each stat is aggregated over a crew's rowers (Agg* constants); the
	// crew score is seats × Σ weight × aggregate.
	CrewAggregation map[string]string `json:"crewAggregation"`
	// CoxFactor scales a cox's part of a crew score: CoxFactor × (w_technik × Technik +
	// w_motivation × Motivation) with the competition weights. Other cox stats do not count.
	CoxFactor   float64     `json:"coxFactor"`
	Guests      Guests      `json:"guests"`
	TrainerMood TrainerMood `json:"trainerMood"`
}

// WinMotivation is the temporary Motivation bonus (Siegesmotivation) of every rower of a crew
// that wins one of Medals. It never stacks: a new win while it is active only resets the
// duration to Competitions. Every scored competition of the calendar (regatta, Ergo-Cup, JTFO)
// counts down one, whether or not the rower started.
type WinMotivation struct {
	Value        int      `json:"value"`
	Competitions int      `json:"competitions"`
	Medals       []string `json:"medals"` // "gold", "silber"
}

// TrainerMood is the bounded random walk of every trainer's mood (Laune). At the start of every
// section from the second on, each trainer (catalog order) draws one step from Steps with the
// weights of its current mood (Weights["-1"] etc.; this is where mean reversion lives), and the
// result is clamped to [Min, Max]. The mood is added to the trainer's per-seat effect.
type TrainerMood struct {
	Start   int              `json:"start"`
	Min     int              `json:"min"`
	Max     int              `json:"max"`
	Steps   []int            `json:"steps"`
	Weights map[string][]int `json:"weights"` // current mood -> weight per step
}

// Incidents are the probabilities of the mutually exclusive water incidents in per mille (‰).
// One d1000 per boat entry: Kentern first, then Materialschaden, then Krebs, else clean.
type Incidents struct {
	// KenternBySeats is the capsize probability by the boat's number of seats (1, 2, 4, 8):
	// bigger crews capsize less often.
	KenternBySeats map[int]int `json:"kenternBySeats"`
	Material       int         `json:"material"`
	Krebs          int         `json:"krebs"`
	// KrebsScaling turns the Krebs base (Krebs or an Ereignis value) into one crew's chance.
	KrebsScaling KrebsScaling `json:"krebsScaling"`
}

// KrebsScaling makes the Krebs chance depend on boat size and crew Technik:
//
//	chance = clamp(round(base × SeatPercent[seats]/100 × TechnikPerSeat×seats / max(Σ Technik, 1)), Min, Max)
//
// More rowers catch more crabs (SeatPercent grows with the seats); a crew below the reference
// Technik catches more, one above it fewer.
type KrebsScaling struct {
	SeatPercent    map[int]int `json:"seatPercent"`
	TechnikPerSeat int         `json:"technikPerSeat"`
	Min            int         `json:"min"`
	Max            int         `json:"max"`
}

// Kentern is the capsize probability (‰) of a boat with the given number of seats.
func (i Incidents) Kentern(seats int) int { return i.KenternBySeats[seats] }

// BoatScale is how often a boat value counts in a race with the given number of seats.
func (r Rules) BoatScale(seats int) float64 {
	return scale(r.BoatValuePerSeat, r.BoatValueFactor, seats)
}

// TrainerScale is how often a trainer effect counts in a race with the given number of seats.
func (r Rules) TrainerScale(seats int) float64 {
	return scale(r.TrainerPerSeat, r.TrainerFactor, seats)
}

// TrainerAgeScale is how often a trainer age bonus counts when matching of the crew's rowers have
// one of its ages: once per matching rower (per seat rules) or once if any matches (per boat).
func (r Rules) TrainerAgeScale(matching int) float64 {
	if matching == 0 {
		return 0
	}

	if !r.TrainerPerSeat {
		matching = 1
	}

	return scale(true, r.TrainerFactor, matching)
}

// BoatPart is the boat part of an entry: value × BoatScale, rounded.
func (r Rules) BoatPart(value, seats int) int {
	return int(math.Round(float64(value) * r.BoatScale(seats)))
}

// TrainerPart is the per-seat trainer part of an entry: (effect + mood) × TrainerScale, rounded.
func (r Rules) TrainerPart(effect, seats int) int {
	return int(math.Round(float64(effect) * r.TrainerScale(seats)))
}

func scale(perSeat bool, factor float64, seats int) float64 {
	if factor == 0 {
		factor = 1
	}

	if perSeat {
		return factor * float64(seats)
	}

	return factor
}

// MaxGuestsPerRace is the most guest crews a race may list.
const MaxGuestsPerRace = 2

// Guests configures the guest crews (Gastmannschaften): real clubs (guests.json) that start in
// the races listing them (Race.Guests), take places like players but never score medal points.
// A game plays with guests only when its config asks for them.
type Guests struct {
	Enabled bool `json:"enabled"` // global switch; false disables guests even in games that ask for them
	// StatLevel is the value of every stat of a guest rower by the race's oldest allowed age group.
	StatLevel map[string]float64 `json:"statLevel"`
	// GrowthPerStation is added to every stat level per calendar station (season progress).
	GrowthPerStation float64 `json:"growthPerStation"`
	BoatValue        int     `json:"boatValue"` // value of the guest boat (scaled like player boats)
}

// GuestClub is a real club (or school, at JTFO) that can start as a guest crew.
type GuestClub struct {
	ID   string `json:"-"`
	Name string `json:"name"` // proper name, shown untranslated
	// Offset is added to the guest stat level; it reflects the club's real results.
	Offset float64 `json:"offset"`
}

// Data is the complete, validated rule data set. Treat it as read-only.
type Data struct {
	Rowers       []Rower
	Boats        []Boat
	Trainers     []Trainer
	Events       []EventType
	Ereignisse   []Ereignis
	Missions     []Mission
	Calendar     []Station
	Competitions map[string]*Competition
	GuestClubs   map[string]*GuestClub
	Rules        Rules
}

var (
	loadOnce sync.Once
	loaded   *Data
	errLoad  error
)

// Load parses and validates the embedded data once and returns the shared, read-only result.
func Load() (*Data, error) {
	loadOnce.Do(func() { loaded, errLoad = parse() })
	return loaded, errLoad
}

// MustLoad is Load for tests and tools; it panics on invalid data.
func MustLoad() *Data {
	d, err := Load()
	if err != nil {
		panic(err)
	}

	return d
}

func parse() (*Data, error) {
	d := &Data{}

	targets := []struct {
		file string
		v    any
	}{
		{"rowers.json", &d.Rowers},
		{"boats.json", &d.Boats},
		{"trainers.json", &d.Trainers},
		{"events.json", &d.Events},
		{"ereignisse.json", &d.Ereignisse},
		{"missions.json", &d.Missions},
		{"calendar.json", &d.Calendar},
		{"competitions.json", &d.Competitions},
		{"guests.json", &d.GuestClubs},
		{"rules.json", &d.Rules},
	}
	for _, t := range targets {
		raw, err := files.ReadFile(t.file)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", t.file, err)
		}

		err = json.Unmarshal(raw, t.v)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", t.file, err)
		}
	}

	for id, c := range d.Competitions {
		c.ID = id
		for i := range c.Races {
			c.Races[i].TextKey = raceTextKey(id, "", c.Races[i].ID)
		}

		for v, races := range c.Variants {
			for i := range races {
				races[i].TextKey = raceTextKey(id, v, races[i].ID)
			}
		}
	}

	for id, gc := range d.GuestClubs {
		gc.ID = id
	}

	err := d.Validate()
	if err != nil {
		return nil, err
	}

	if publicBuild {
		anonymize(d)
	}

	return d, nil
}

// StatWeights returns the effective weight of every stat at a competition before Ereignis
// modifiers: the competition's weight (0 if missing) plus rules.json baseStatWeight.
func (d *Data) StatWeights(c *Competition) map[string]float64 {
	w := make(map[string]float64, len(StatNames))
	for _, s := range StatNames {
		w[s] = c.Weights[s] + d.Rules.BaseStatWeight
	}

	return w
}

// StarterBoat returns the starter boat of a class (the eight Kraftwerk for "8x") or nil.
func (d *Data) StarterBoat(class string) *Boat {
	for i := range d.Boats {
		if d.Boats[i].Starter && d.Boats[i].Class == class {
			return &d.Boats[i]
		}
	}

	return nil
}

// WeatherTable returns the weather table of a water competition: its own one or the default.
func (d *Data) WeatherTable(c *Competition) []string {
	if c != nil && len(c.WeatherTable) > 0 {
		return c.WeatherTable
	}

	return d.Rules.WeatherTable
}

// Season returns the season of the year of a calendar section (rules.json sectionSeasons).
func (d *Data) Season(section int) string {
	return d.Rules.SectionSeasons[strconv.Itoa(section)]
}

// EventType returns the event type definition or nil.
func (d *Data) EventType(t string) *EventType {
	for i := range d.Events {
		if d.Events[i].Type == t {
			return &d.Events[i]
		}
	}

	return nil
}

// MinPlayers and MaxPlayers bound the seats of a game; rules.json has a deal and a JTFO variant
// for every count in between.
const (
	MinPlayers = 2
	MaxPlayers = 5
)

// MinMordPlayers and MaxMordPlayers bound the seats of a Mord game; rules.json has a setup for every
// count in between.
const (
	MinMordPlayers = 3
	MaxMordPlayers = 6
)

// MordSetupFor returns the setup of a Mord game for the given number of players.
func (d *Data) MordSetupFor(players int) MordSetup {
	return d.Rules.Mord.ByPlayers[strconv.Itoa(players)]
}

// RacesFor returns the races of a competition for the given number of players (JTFO variants).
func (d *Data) RacesFor(c *Competition, players int) []Race {
	if len(c.Variants) == 0 {
		return c.Races
	}

	return c.Variants[d.Rules.JTFOVariants[strconv.Itoa(players)]]
}

// DealRowers returns the number of starting rowers per player in the given age group for the given
// player count.
func (d *Data) DealRowers(players int, age string) int {
	return d.Rules.Deal.RowersByPlayers[strconv.Itoa(players)][age]
}

// CampOf returns the camp of a camp station: its rules.camps entry, or the default camp.
func (d *Data) CampOf(st Station) Camp {
	if c, ok := d.Rules.Camps[st.Camp]; ok {
		return c
	}

	return d.Rules.Camp
}
