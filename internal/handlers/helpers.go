package handlers

import (
	"log"
	"math"
	"net/http"
	"strings"

	"github.com/a-h/templ"
	"github.com/omareloui/skrewscore/internal/game"
	"github.com/omareloui/skrewscore/internal/mongodb"
	"github.com/omareloui/skrewscore/views"
)

func renderFull(w http.ResponseWriter, r *http.Request, content templ.Component) {
	w.Header().Set("Content-Type", "text/html")
	if err := views.Layout(content).Render(r.Context(), w); err != nil {
		log.Println("template error:", err)
	}
}

func renderPartial(w http.ResponseWriter, r *http.Request, content templ.Component) {
	w.Header().Set("Content-Type", "text/html")
	if err := content.Render(r.Context(), w); err != nil {
		log.Println("template error:", err)
	}
}

// isHTMX reports a partial-swap request. History restores need the full page.
func isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true" && r.Header.Get("HX-History-Restore-Request") != "true"
}

// render picks full layout for direct navigation, partial for HTMX swaps.
func render(w http.ResponseWriter, r *http.Request, content templ.Component) {
	if isHTMX(r) {
		renderPartial(w, r, content)
	} else {
		renderFull(w, r, content)
	}
}

// renderNotFound renders a 404 page. Full-page loads get a real 404 status;
// HTMX requests keep 200 so the partial still gets swapped in.
func renderNotFound(w http.ResponseWriter, r *http.Request, content templ.Component) {
	w.Header().Set("Content-Type", "text/html")
	if isHTMX(r) {
		renderPartial(w, r, content)
		return
	}
	w.WriteHeader(http.StatusNotFound)
	if err := views.Layout(content).Render(r.Context(), w); err != nil {
		log.Println("template error:", err)
	}
}

// NotFound handles any unmatched route.
func NotFound(w http.ResponseWriter, r *http.Request) {
	renderNotFound(w, r, views.PageNotFound())
}

func extractGameID(path string) string {
	path = strings.TrimPrefix(path, "/game/")
	if before, _, ok := strings.Cut(path, "/"); ok {
		return before
	}
	return path
}

func findWinners(g *game.Game) []game.Team {
	minTotal := math.Inf(1)
	for i := range g.Teams {
		if t := g.TotalScore(i); t < minTotal {
			minTotal = t
		}
	}
	var winners []game.Team
	for i, team := range g.Teams {
		if g.TotalScore(i) == minTotal {
			winners = append(winners, team)
		}
	}
	return winners
}

// loadGame fetches the game named in the URL, writing an error page when it can't.
func loadGame(w http.ResponseWriter, r *http.Request) (*game.Game, bool) {
	g, err := mongodb.LoadGame(extractGameID(r.URL.Path))
	if err != nil {
		log.Println("mongodb.LoadGame:", err)
		http.Error(w, "DB error", http.StatusInternalServerError)
		return nil, false
	}
	if g == nil {
		renderNotFound(w, r, views.GameNotFound())
		return nil, false
	}
	return g, true
}
