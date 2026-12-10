package server

import (
	"net/http"

	"bbxd/internal/projects"
)

func nextCard(root, client, event, crew string) string {
	if root == "" {
		return "Card 1"
	}
	return projects.NextCard(root, client, event, crew)
}

// compat answers what the existing Android app asks of the old box, so the app keeps working:
//
//	GET /touch-api.php?action=ping   -> {"ok":true,"box":"backupbox"}   (BoxFinder.probe, port 8080, no login)
//	GET /touch.php                   -> the UI (the app's WebView loads https://<box>/touch.php)
//
// Everything else the old page asked for is part of the old UI; the new UI uses /api/v1.
func (s *Server) compat(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("action") {
	case "ping":
		writeJSON(w, 200, map[string]any{"ok": true, "box": "backupbox"})
	case "file":
		s.file(w, r)
	case "thumb":
		s.thumb(w, r)
	default:
		// the app treats 400 with "ok" in the body as a box as well (older boxes answer unknown actions so)
		writeJSON(w, 400, map[string]any{"ok": false, "error": "unknown action"})
	}
}
