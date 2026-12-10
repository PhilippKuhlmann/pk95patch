package api

import "net/http"

// Updates of PK95 Patch itself (Einstellungen → Aktualisierung).

func (s *Server) getUpdate(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.C.Update())
}

// putUpdate turns the regular look for new versions on or off: {auto_check}.
func (s *Server) putUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AutoCheck bool `json:"auto_check"`
	}
	if !decode(w, r, &req) {
		return
	}
	if err := s.C.SetUpdateAutoCheck(req.AutoCheck); err != nil {
		internalErr(w, "update", err)
		return
	}
	writeJSON(w, http.StatusOK, s.C.Update())
}

// checkUpdate looks for the newest release now; a failure stands in the answer (error).
func (s *Server) checkUpdate(w http.ResponseWriter, r *http.Request) {
	info, _ := s.C.CheckUpdate(r.Context())
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) installUpdate(w http.ResponseWriter, r *http.Request) {
	if err := s.C.InstallUpdate(currentUser(r).Username); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.C.Update())
}
