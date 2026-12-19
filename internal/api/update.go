package api

import (
	"errors"
	"net/http"

	"pk95patch/internal/core"
)

// Updates of PK95 Patch itself (Einstellungen → Aktualisierung).

func (s *Server) getUpdate(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.C.Update())
}

// putUpdate changes what happens by itself: {auto_check} looks for new versions, {auto_install,
// auto_start} installs them. Only what is sent changes.
func (s *Server) putUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AutoCheck   *bool  `json:"auto_check"`
		AutoInstall *bool  `json:"auto_install"`
		AutoStart   string `json:"auto_start"`
	}
	if !decode(w, r, &req) {
		return
	}
	var err error
	if req.AutoInstall != nil {
		err = s.C.SetUpdateAuto(*req.AutoInstall, req.AutoStart)
	}
	if err == nil && req.AutoCheck != nil {
		err = s.C.SetUpdateAutoCheck(*req.AutoCheck)
	}
	if errors.Is(err, core.ErrUpdateTime) {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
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
