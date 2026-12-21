package game

import (
	"math"
	"strings"
	"time"
)

const TotalRounds = 5

type Player struct {
	Name string `bson:"name"`
}

type Team struct {
	Players []Player `bson:"players"`
}

func (t Team) DisplayName() string {
	names := make([]string, len(t.Players))
	for i, p := range t.Players {
		names[i] = p.Name
	}
	return strings.Join(names, " & ")
}

type RoundEntry struct {
	RawScores   []float64 `bson:"raw_scores"`
	TeamScore   float64   `bson:"team_score"`
	CalledSkrew bool      `bson:"called_skrew"`
	Final       float64   `bson:"final"`
}

type Round struct {
	Number       int          `bson:"number"`
	Entries      []RoundEntry `bson:"entries"`
	Played       bool         `bson:"locked"` // scores entered; still editable
	SkrewCaller  int          `bson:"skrew_caller"`
	LoserDoubled bool         `bson:"loser_doubled"`
}

type Game struct {
	ID              string    `bson:"_id"`
	Teams           []Team    `bson:"teams"`
	SoloMode        bool      `bson:"solo_mode"`
	Rounds          []Round   `bson:"rounds"`
	CurrentRound    int       `bson:"current_round"`
	DoubleRound     int       `bson:"double_round"`
	LoserDoubleUsed bool      `bson:"loser_double_used"`
	Done            bool      `bson:"done"`
	CreatedAt       time.Time `bson:"created_at"`
}

func (g *Game) TotalScore(teamIdx int) float64 {
	total := 0.0
	for _, r := range g.Rounds {
		if r.Played && teamIdx < len(r.Entries) {
			total += r.Entries[teamIdx].Final
		}
	}
	return total
}

func (g *Game) CurrentRoundData() *Round {
	if g.CurrentRound < 1 || g.CurrentRound > len(g.Rounds) {
		return nil
	}
	return &g.Rounds[g.CurrentRound-1]
}

// RoundData returns round n (1-based), or nil when out of range.
func (g *Game) RoundData(n int) *Round {
	if n < 1 || n > len(g.Rounds) {
		return nil
	}
	return &g.Rounds[n-1]
}

// LoserDoubleAvailable reports whether round n may use the loser's double:
// from round 3 on, and only if no other round has already used it.
func (g *Game) LoserDoubleAvailable(n int) bool {
	if n < 3 {
		return false
	}
	for _, r := range g.Rounds {
		if r.Number != n && r.LoserDoubled {
			return false
		}
	}
	return true
}

// SyncLoserDoubleUsed recomputes LoserDoubleUsed from the rounds.
func (g *Game) SyncLoserDoubleUsed() {
	g.LoserDoubleUsed = false
	for _, r := range g.Rounds {
		if r.LoserDoubled {
			g.LoserDoubleUsed = true
			return
		}
	}
}

// ScoreRound stores raw scores for round n and computes final scores.
// rawScores[i] holds each player's card total for team i.
func (g *Game) ScoreRound(n int, rawScores [][]float64, skrewCaller int) {
	r := g.RoundData(n)
	if r == nil {
		return
	}

	entries := make([]RoundEntry, len(rawScores))
	minScore := math.Inf(1)
	for i, raw := range rawScores {
		var team float64
		for _, s := range raw {
			team += s
		}
		entries[i] = RoundEntry{RawScores: raw, TeamScore: team, CalledSkrew: i == skrewCaller}
		minScore = math.Min(minScore, team)
	}

	for i := range entries {
		e := &entries[i]
		base := e.TeamScore
		if n == g.DoubleRound {
			base *= 2
		}
		// Loser's double stacks with the double round (→ ×4).
		if r.LoserDoubled {
			base *= 2
		}
		// Skrew penalty: caller not lowest → doubled after multipliers.
		if e.CalledSkrew && e.TeamScore != minScore {
			base *= 2
		}
		// Lowest score(s) → 0.
		if e.TeamScore == minScore {
			base = 0
		}
		e.Final = base
	}

	r.Entries = entries
	r.SkrewCaller = skrewCaller
	r.Played = true
}
