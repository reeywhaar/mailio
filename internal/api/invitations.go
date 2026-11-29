package api

import (
	"net/http"
	"time"

	"mailio/internal/ids"
)

// InvitationPath is the page an invitation's link opens, one for a new admin and a reset alike, so
// the link says nothing about which. The token is the fragment, for the reason AdminLinkPath's is;
// it is base64url, so it needs no escaping there.
func InvitationPath(token string) string {
	return "/password#" + token
}

// invitationJSON is a link just made, in this answer and nowhere else.
func (s *Server) invitationJSON(token string, expires time.Time) map[string]any {
	return map[string]any{"link": s.cfg.Link(InvitationPath(token)), "expires_at": expires.Unix()}
}

// inviteAdmin adds an admin by name, who sets their own password from the link in the answer.
func (s *Server) inviteAdmin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &req) {
		return
	}
	a, token, err := s.st.InviteAdmin(r.Context(), req.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("admin invited", "admin", a.ID, "by", adminOf(r).ID)
	out := s.adminJSON(a)
	out["invitation"] = s.invitationJSON(token, a.InvitationExpires)
	writeJSON(w, http.StatusCreated, out)
}

// resetAdmin takes another admin's password away and answers with the link they set a new one
// from. Their own goes with the current one, at PUT /api/me/password.
func (s *Server) resetAdmin(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, ids.Admin)
	if !ok {
		return
	}
	if id == adminOf(r).ID {
		refuse(w, http.StatusBadRequest, CodeInvalid, "Your own password is changed with the current one, at PUT /api/me/password.")
		return
	}
	token, expires, err := s.st.ResetAdmin(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("admin password reset", "admin", id, "by", adminOf(r).ID)
	writeJSON(w, http.StatusCreated, s.invitationJSON(token, expires))
}

func (s *Server) revokeInvitation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, ids.Admin)
	if !ok {
		return
	}
	if err := s.st.RevokeInvitation(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("admin invitation revoked", "admin", id, "by", adminOf(r).ID)
	w.WriteHeader(http.StatusNoContent)
}

// checkInvitation tells the page whose an invitation is, and that it is live, before somebody
// types a password into it. A POST for the reason adminLink is one.
func (s *Server) checkInvitation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if !decode(w, r, &req) {
		return
	}
	a, err := s.st.InvitationFor(r.Context(), req.Token)
	if err != nil {
		s.tokenRefused(r, err, "admin invitation")
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": a.Name, "expires_at": a.InvitationExpires.Unix()})
}

// acceptInvitation spends an invitation on a password and signs the admin in, as useAdminLink
// does.
func (s *Server) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decode(w, r, &req) {
		return
	}
	if !s.signInAll.allow("") {
		refuse(w, http.StatusTooManyRequests, CodeRateLimited, "Too many attempts. Wait a minute.")
		return
	}
	a, err := s.st.AcceptInvitation(r.Context(), req.Token, req.Password)
	if err != nil {
		s.tokenRefused(r, err, "admin invitation")
		s.fail(w, r, err)
		return
	}
	if err := s.issue(w, r, a.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("admin invitation accepted", "admin", a.ID)
	w.WriteHeader(http.StatusNoContent)
}
