package router

import (
	"net/http"
	"strings"

	"github.com/omareloui/skrewscore/internal/handlers"
	"github.com/omareloui/skrewscore/static"
)

var staticFiles = http.FileServerFS(static.FS)

func Router(w http.ResponseWriter, r *http.Request) {
	p, m := r.URL.Path, r.Method

	switch {
	case (p == "/favicon.svg" || p == "/favicon.ico" || p == "/apple-touch-icon.png") && m == "GET":
		w.Header().Set("Cache-Control", "public, max-age=604800")
		staticFiles.ServeHTTP(w, r)
	case p == "/health" && m == "GET":
		handlers.Health(w, r)
	case p == "/" && m == "GET":
		handlers.Index(w, r)
	case p == "/start" && m == "POST":
		handlers.Start(w, r)
	case p == "/games" && m == "GET":
		handlers.AllGames(w, r)
	case p == "/start-new" && m == "POST":
		handlers.StartNew(w, r)
	case strings.HasPrefix(p, "/game/") && strings.HasSuffix(p, "/toggle-loser-double") && m == "POST":
		handlers.ToggleLoserDouble(w, r)
	case strings.HasPrefix(p, "/game/") && strings.HasSuffix(p, "/submit-round") && m == "POST":
		handlers.SubmitRound(w, r)
	case strings.HasPrefix(p, "/game/") && strings.Contains(p, "/rounds/") && m == "GET":
		handlers.EditRound(w, r)
	case strings.HasPrefix(p, "/game/") && strings.HasSuffix(p, "/preview/ws") && m == "GET":
		handlers.GamePreviewWS(w, r)
	case strings.HasPrefix(p, "/game/") && strings.HasSuffix(p, "/preview") && m == "GET":
		handlers.GamePreview(w, r)
	case strings.HasPrefix(p, "/game/") && m == "GET":
		handlers.Game(w, r)
	default:
		handlers.NotFound(w, r)
	}
}
