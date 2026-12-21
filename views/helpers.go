package views

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/omareloui/skrewscore/internal/game"
)

func FormatScore(f float64) string {
	if f == math.Trunc(f) {
		return fmt.Sprintf("%.0f", f)
	}
	return fmt.Sprintf("%.1f", f)
}

func IsDoubleRound(g *game.Game, n int) bool { return n == g.DoubleRound }

func FormatRoundNumber(n int) string {
	return fmt.Sprintf("%d", n)
}

func HasPlayedRounds(rounds []game.Round) bool {
	for _, r := range rounds {
		if r.Played {
			return true
		}
	}
	return false
}

func IsWinner(team game.Team, winners []game.Team) bool {
	for _, w := range winners {
		if w.DisplayName() == team.DisplayName() {
			return true
		}
	}
	return false
}

// RoundMultiplier returns the multiplier applied to a round (1, 2 or 4).
func RoundMultiplier(g *game.Game, r game.Round) int {
	m := 1
	if IsDoubleRound(g, r.Number) {
		m *= 2
	}
	if r.LoserDoubled {
		m *= 2
	}
	return m
}

// AvatarClass picks a stable color class for a seat index.
func AvatarClass(i int) string {
	return fmt.Sprintf("av-%d", i%6)
}

// Initial returns the first letter of a name, upper-cased.
func Initial(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "?"
	}
	r, _ := utf8.DecodeRuneInString(name)
	return string(unicode.ToUpper(r))
}

var suits = []string{"♠", "♥", "♣", "♦", "♠"}

// Suit returns a decorative card suit for a round number.
func Suit(n int) string { return suits[(n-1)%len(suits)] }

func IsRedSuit(n int) bool {
	s := Suit(n)
	return s == "♥" || s == "♦"
}

// IsLeader reports whether team i currently has the lowest total.
func IsLeader(g *game.Game, i int) bool {
	if !HasPlayedRounds(g.Rounds) {
		return false
	}
	min := math.Inf(1)
	for t := range g.Teams {
		min = math.Min(min, g.TotalScore(t))
	}
	return g.TotalScore(i) == min
}

// PreviousLosers names the team(s) with the highest final score in the round before n.
func PreviousLosers(g *game.Game, n int) string {
	if n < 2 || n-2 >= len(g.Rounds) {
		return ""
	}
	prev := g.Rounds[n-2]
	if !prev.Played || len(prev.Entries) == 0 {
		return ""
	}
	max := math.Inf(-1)
	for _, e := range prev.Entries {
		max = math.Max(max, e.Final)
	}
	var names []string
	for i, e := range prev.Entries {
		if e.Final == max && i < len(g.Teams) {
			names = append(names, g.Teams[i].DisplayName())
		}
	}
	return strings.Join(names, ", ")
}

type Standing struct {
	Index int
	Team  game.Team
	Total float64
	Rank  int
}

// Standings returns teams sorted by total score (lowest first), ties share a rank.
func Standings(g *game.Game) []Standing {
	out := make([]Standing, len(g.Teams))
	for i, t := range g.Teams {
		out[i] = Standing{Index: i, Team: t, Total: g.TotalScore(i)}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Total < out[b].Total })
	for i := range out {
		if i > 0 && out[i].Total == out[i-1].Total {
			out[i].Rank = out[i-1].Rank
		} else {
			out[i].Rank = i + 1
		}
	}
	return out
}

// GameTeamsLabel joins all team names for list display.
func GameTeamsLabel(g game.Game) string {
	names := make([]string, len(g.Teams))
	for i, t := range g.Teams {
		names[i] = t.DisplayName()
	}
	return strings.Join(names, " vs ")
}

// GameStatusLabel describes a game's progress.
func GameStatusLabel(g game.Game) string {
	if g.Done {
		return "Done"
	}
	return fmt.Sprintf("Round %d/%d", g.CurrentRound, game.TotalRounds)
}

// SetupPrefill holds the values used to pre-populate the new game form.
type SetupPrefill struct {
	Pairs       bool
	DoubleRound int
	Players     []string    // solo mode names
	TeamPlayers [][2]string // pairs mode names (A, B)
}

// NewSetupPrefill builds form defaults, copying players and config from prev when given.
func NewSetupPrefill(prev *game.Game) SetupPrefill {
	p := SetupPrefill{DoubleRound: 4}
	if prev != nil {
		if prev.DoubleRound >= 1 && prev.DoubleRound <= game.TotalRounds {
			p.DoubleRound = prev.DoubleRound
		}
		p.Pairs = !prev.SoloMode
		for _, t := range prev.Teams {
			if prev.SoloMode {
				if len(t.Players) > 0 {
					p.Players = append(p.Players, t.Players[0].Name)
				}
				continue
			}
			var pair [2]string
			for i := 0; i < len(t.Players) && i < 2; i++ {
				pair[i] = t.Players[i].Name
			}
			p.TeamPlayers = append(p.TeamPlayers, pair)
		}
	}
	for len(p.Players) < MIN_PLAYERS {
		p.Players = append(p.Players, "")
	}
	for len(p.TeamPlayers) < MIN_TEAMS {
		p.TeamPlayers = append(p.TeamPlayers, [2]string{})
	}
	return p
}

// RoundForm carries the score form's state between renders.
type RoundForm struct {
	Editing     bool              // fixing an already-played round
	Values      map[string]string // "score_<team>_<player>" → input text
	SkrewCaller int               // -1 when nobody is picked
}

// ScoreKey is the input name for a player's score.
func ScoreKey(team, player int) string { return fmt.Sprintf("score_%d_%d", team, player) }

func (f RoundForm) Value(team, player int) string { return f.Values[ScoreKey(team, player)] }

func (f RoundForm) Picked(team int) bool { return f.SkrewCaller == team }

// NewRoundForm prefills the form from a round's stored scores.
func NewRoundForm(r *game.Round) RoundForm {
	f := RoundForm{Values: map[string]string{}, SkrewCaller: -1}
	if r == nil || !r.Played {
		return f
	}
	f.Editing = true
	f.SkrewCaller = r.SkrewCaller
	for i, e := range r.Entries {
		for pi, v := range e.RawScores {
			f.Values[ScoreKey(i, pi)] = strconv.FormatFloat(v, 'f', -1, 64)
		}
	}
	return f
}

// RoundURL is the edit page for a played round.
func RoundURL(g *game.Game, n int) string { return fmt.Sprintf("/game/%s/rounds/%d", g.ID, n) }

func ariaCurrent(on bool) string {
	if on {
		return "page"
	}
	return "false"
}
