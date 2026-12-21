package handlers

import (
	"bytes"
	"fmt"
	"log"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	gonanoid "github.com/matoous/go-nanoid/v2"
	"github.com/omareloui/skrewscore/internal/eval"
	"github.com/omareloui/skrewscore/internal/game"
	"github.com/omareloui/skrewscore/internal/mongodb"
	"github.com/omareloui/skrewscore/views"
)

const (
	idLength   = 5
	wsInterval = 500 * time.Millisecond
)

var wsUpgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func GamePreview(w http.ResponseWriter, r *http.Request) {
	id := extractGameID(r.URL.Path)
	g, err := mongodb.LoadGame(id)
	if err != nil {
		log.Println("mongodb.LoadGame:", err)
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}
	if g == nil {
		renderNotFound(w, r, views.GameNotFound())
		return
	}
	renderFull(w, r, views.Preview(g, id, findWinners(g)))
}

func GamePreviewWS(w http.ResponseWriter, r *http.Request) {
	id := extractGameID(r.URL.Path)

	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("ws upgrade:", err)
		return
	}
	defer conn.Close()

	// Push the board whenever its rendered HTML changes (new round, edits, end).
	var last []byte
	sendBoard := func(g *game.Game) error {
		var buf bytes.Buffer
		if err := views.PreviewBoard(g, findWinners(g)).Render(r.Context(), &buf); err != nil {
			return err
		}
		if bytes.Equal(buf.Bytes(), last) {
			return nil
		}
		last = buf.Bytes()
		return conn.WriteMessage(websocket.TextMessage, last)
	}

	g, err := mongodb.LoadGame(id)
	if err != nil || g == nil {
		return
	}
	if err := sendBoard(g); err != nil {
		return
	}

	ticker := time.NewTicker(wsInterval)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			g, err = mongodb.LoadGame(id)
			if err != nil || g == nil {
				return
			}
			if err := sendBoard(g); err != nil {
				return
			}
		}
	}
}

func Index(w http.ResponseWriter, r *http.Request) {
	renderFull(w, r, views.Setup(views.NewSetupPrefill(nil)))
}

func Start(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	mode := r.FormValue("mode")

	doubleRound := 4
	if dr, err := strconv.Atoi(r.FormValue("double_round")); err == nil && dr >= 1 && dr <= game.TotalRounds {
		doubleRound = dr
	}

	g := &game.Game{
		ID:          gonanoid.Must(idLength),
		CreatedAt:   time.Now(),
		DoubleRound: doubleRound,
	}

	if mode == "pairs" {
		g.SoloMode = false
		p1s := r.Form["team_p1"]
		p2s := r.Form["team_p2"]
		for i := range p1s {
			n1 := strings.TrimSpace(p1s[i])
			n2 := ""
			if i < len(p2s) {
				n2 = strings.TrimSpace(p2s[i])
			}
			if n1 == "" && n2 == "" {
				continue
			}
			team := game.Team{}
			if n1 != "" {
				team.Players = append(team.Players, game.Player{Name: n1})
			}
			if n2 != "" {
				team.Players = append(team.Players, game.Player{Name: n2})
			}
			g.Teams = append(g.Teams, team)
		}
	} else {
		g.SoloMode = true
		for _, name := range r.Form["players"] {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			g.Teams = append(g.Teams, game.Team{Players: []game.Player{{Name: name}}})
		}
	}

	if len(g.Teams) < 2 {
		render(w, r, views.Setup(views.NewSetupPrefill(nil)))
		return
	}

	g.Rounds = make([]game.Round, game.TotalRounds)
	for i := range g.Rounds {
		g.Rounds[i] = game.Round{
			Number:      i + 1,
			Entries:     make([]game.RoundEntry, len(g.Teams)),
			SkrewCaller: -1,
		}
	}
	g.CurrentRound = 1

	if err := mongodb.SaveGame(g); err != nil {
		log.Println("mongodb.SaveGame:", err)
		http.Error(w, "Failed to save game", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/game/"+g.ID, http.StatusSeeOther)
}

// StartNew renders the setup form, prefilled from the game in `game_id` when given.
func StartNew(w http.ResponseWriter, r *http.Request) {
	var prev *game.Game
	if id := strings.TrimSpace(r.FormValue("game_id")); id != "" {
		g, err := mongodb.LoadGame(id)
		if err != nil {
			log.Println("mongodb.LoadGame:", err)
		}
		prev = g
	}
	render(w, r, views.Setup(views.NewSetupPrefill(prev)))
}

func Game(w http.ResponseWriter, r *http.Request) {
	g, ok := loadGame(w, r)
	if !ok {
		return
	}
	renderGame(w, r, g)
}

// renderGame shows the finished screen or the current round's form.
func renderGame(w http.ResponseWriter, r *http.Request, g *game.Game) {
	if g.Done {
		render(w, r, views.Done(g, g.ID, findWinners(g)))
		return
	}
	cur := g.CurrentRoundData()
	render(w, r, views.Round(g, cur, g.ID, views.NewRoundForm(cur), ""))
}

// EditRound shows the score form for an already-played round, prefilled.
func EditRound(w http.ResponseWriter, r *http.Request) {
	g, ok := loadGame(w, r)
	if !ok {
		return
	}
	n, _ := strconv.Atoi(path.Base(r.URL.Path))
	rd := g.RoundData(n)
	if rd == nil || !rd.Played {
		// Nothing to edit yet — fall back to the game itself.
		w.Header().Set("HX-Push-Url", "/game/"+g.ID)
		renderGame(w, r, g)
		return
	}
	render(w, r, views.Round(g, rd, g.ID, views.NewRoundForm(rd), ""))
}

// targetRound resolves the round a form posts about: the "round" field when it
// names a played round or the current one, otherwise the current round.
func targetRound(r *http.Request, g *game.Game) *game.Round {
	if n, err := strconv.Atoi(r.FormValue("round")); err == nil {
		if rd := g.RoundData(n); rd != nil && (rd.Played || n == g.CurrentRound) {
			return rd
		}
	}
	return g.CurrentRoundData()
}

// formFromRequest keeps what the user typed across re-renders.
func formFromRequest(r *http.Request, g *game.Game, rd *game.Round) views.RoundForm {
	f := views.RoundForm{Editing: rd.Played, Values: map[string]string{}, SkrewCaller: -1}
	for i, team := range g.Teams {
		for pi := range team.Players {
			k := views.ScoreKey(i, pi)
			f.Values[k] = r.FormValue(k)
		}
	}
	if n, err := strconv.Atoi(r.FormValue("skrew_caller")); err == nil {
		f.SkrewCaller = n
	}
	return f
}

func ToggleLoserDouble(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	g, ok := loadGame(w, r)
	if !ok {
		return
	}
	rd := targetRound(r, g)
	if rd == nil {
		renderGame(w, r, g)
		return
	}
	form := formFromRequest(r, g, rd)

	if rd.Played {
		// Editing a played round: only flip the form state; saving applies it.
		view := *rd
		on := r.FormValue("loser_doubled") == "1"
		view.LoserDoubled = !on && g.LoserDoubleAvailable(rd.Number)
		render(w, r, views.Round(g, &view, g.ID, form, ""))
		return
	}

	if rd.LoserDoubled {
		rd.LoserDoubled = false
	} else if g.LoserDoubleAvailable(rd.Number) {
		rd.LoserDoubled = true
	}
	g.SyncLoserDoubleUsed()
	if err := mongodb.SaveGame(g); err != nil {
		log.Println("mongodb.SaveGame:", err)
	}
	render(w, r, views.Round(g, rd, g.ID, form, ""))
}

func SubmitRound(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	g, ok := loadGame(w, r)
	if !ok {
		return
	}
	rd := targetRound(r, g)
	if rd == nil {
		renderGame(w, r, g)
		return
	}
	editing := rd.Played
	form := formFromRequest(r, g, rd)

	// In edit mode the loser's double comes from the form (not yet saved).
	view := *rd
	if editing {
		view.LoserDoubled = r.FormValue("loser_doubled") == "1" && g.LoserDoubleAvailable(rd.Number)
	}
	fail := func(msg string) {
		render(w, r, views.Round(g, &view, g.ID, form, msg))
	}

	// Validate skrew caller (required)
	skrewStr := strings.TrimSpace(r.FormValue("skrew_caller"))
	if skrewStr == "" {
		fail("You must select who called Skrew")
		return
	}
	skrewCaller, convErr := strconv.Atoi(skrewStr)
	if convErr != nil || skrewCaller < 0 || skrewCaller >= len(g.Teams) {
		fail("Invalid Skrew caller selection")
		return
	}

	// Parse scores
	rawScores := make([][]float64, len(g.Teams))
	for i, team := range g.Teams {
		rawScores[i] = make([]float64, len(team.Players))
		for pi, p := range team.Players {
			val := strings.TrimSpace(r.FormValue(views.ScoreKey(i, pi)))
			v, evalErr := eval.Expr(val)
			if evalErr != nil {
				fail(fmt.Sprintf("Invalid score for %s: \"%s\"", p.Name, val))
				return
			}
			rawScores[i][pi] = v
		}
	}

	rd.LoserDoubled = view.LoserDoubled
	g.SyncLoserDoubleUsed()
	g.ScoreRound(rd.Number, rawScores, skrewCaller)

	if !editing {
		if g.CurrentRound < game.TotalRounds {
			g.CurrentRound++
		} else {
			g.Done = true
		}
	}
	if err := mongodb.SaveGame(g); err != nil {
		log.Println("mongodb.SaveGame:", err)
	}
	if editing {
		w.Header().Set("HX-Push-Url", "/game/"+g.ID)
	}
	renderGame(w, r, g)
}

const gamesPerPage = 20

// AllGames lists every game, paginated. Not linked anywhere in the UI.
func AllGames(w http.ResponseWriter, r *http.Request) {
	page, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || page < 1 {
		page = 1
	}

	games, total, err := mongodb.ListGames(int64((page-1)*gamesPerPage), gamesPerPage)
	if err != nil {
		log.Println("mongodb.ListGames:", err)
		http.Error(w, "DB error", http.StatusInternalServerError)
		return
	}

	totalPages := int((total + gamesPerPage - 1) / gamesPerPage)
	if totalPages < 1 {
		totalPages = 1
	}

	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	renderFull(w, r, views.GamesList(games, page, totalPages, int(total)))
}
