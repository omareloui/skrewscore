package store

import (
	"context"
	"testing"
	"time"

	"github.com/omareloui/skrewscore/internal/game"
)

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestSaveLoad(t *testing.T) {
	s := open(t)

	if g, err := s.LoadGame("nope"); err != nil || g != nil {
		t.Fatalf("missing game: %v, %v", g, err)
	}

	g := &game.Game{
		ID:          "abcde",
		Teams:       []game.Team{{Players: []game.Player{{Name: "Omar"}}}, {Players: []game.Player{{Name: "Ali"}}}},
		SoloMode:    true,
		DoubleRound: 4,
		CreatedAt:   time.Date(2026, 3, 24, 20, 0, 0, 0, time.UTC),
		Rounds:      []game.Round{{Number: 1}, {Number: 2}},
	}
	g.ScoreRound(1, [][]float64{{3}, {7.5}}, 1)
	g.CurrentRound = 2
	if err := s.SaveGame(g); err != nil {
		t.Fatal(err)
	}

	got, err := s.LoadGame("abcde")
	if err != nil || got == nil {
		t.Fatalf("load: %v, %v", got, err)
	}
	if !got.CreatedAt.Equal(g.CreatedAt) || got.CurrentRound != 2 || !got.Rounds[0].Played ||
		got.Rounds[0].Entries[1].Final != 15 || !got.Rounds[0].Entries[1].CalledSkrew ||
		got.Teams[1].Players[0].Name != "Ali" {
		t.Errorf("round trip: %+v", got)
	}

	// Saving again replaces the game.
	got.Done = true
	if err := s.SaveGame(got); err != nil {
		t.Fatal(err)
	}
	again, _ := s.LoadGame("abcde")
	if !again.Done {
		t.Error("update not saved")
	}
	if _, total, _ := s.ListGames(0, 10); total != 1 {
		t.Errorf("total after update = %d, want 1", total)
	}
}

func TestListGames(t *testing.T) {
	s := open(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i, id := range []string{"a", "b", "c", "d", "e"} {
		// Mixed zones: ordering is by instant, not by local clock.
		created := base.Add(time.Duration(i) * time.Hour).In(time.FixedZone("EET", 2*3600))
		if err := s.SaveGame(&game.Game{ID: id, CreatedAt: created}); err != nil {
			t.Fatal(err)
		}
	}

	games, total, err := s.ListGames(1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if total != 5 || len(games) != 2 || games[0].ID != "d" || games[1].ID != "c" {
		ids := []string{}
		for _, g := range games {
			ids = append(ids, g.ID)
		}
		t.Errorf("page = %v (total %d), want [d c] (5)", ids, total)
	}

	games, _, _ = s.ListGames(4, 2)
	if len(games) != 1 || games[0].ID != "a" {
		t.Errorf("last page = %+v", games)
	}
}
