package api

import (
	"net/http"

	"mailio/internal/ids"
	"mailio/internal/store"
)

// InvitationPath is the page an invitation's link opens, one for a new admin and a reset alike, so
// the link says nothing about which. The token is the fragment, for the reason AdminLinkPath's is;
// it is base64url, so it needs no escaping there.
func InvitationPath(token string) string {
	return "/password#" + token
}

// invitationJSON is a link as a list shows it: its kind, invitation or reset, who it is for, ""
// when the invitee chooses, and who made it, "" from the command line.
func invitationJSON(inv *store.Invitation) map[string]any {
	return map[string]any{
		"id":         inv.ID,
		"kind":       inv.Kind,
		"name":       inv.Name,
		"by":         inv.By,
		"created_at": inv.CreatedAt.Unix(),
		"expires_at": inv.ExpiresAt.Unix(),
	}
}

// madeJSON is a link just made, with the link itself, in this answer and nowhere else.
func (s *Server) madeJSON(inv *store.Invitation, token string) map[string]any {
	out := invitationJSON(inv)
	out["link"] = s.cfg.Link(InvitationPath(token))
	return out
}

func (s *Server) listInvitations(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.Invitations(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]map[string]any, len(list))
	for i := range list {
		out[i] = invitationJSON(&list[i])
	}
	writeJSON(w, http.StatusOK, out)
}

// invite makes a link letting somebody in as an admin, under the name given, or "" for one they
// choose.
func (s *Server) invite(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &req) {
		return
	}
	inv, token, err := s.st.Invite(r.Context(), adminOf(r).ID, req.Name)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("admin invited", "invitation", inv.ID, "name", inv.Name, "by", adminOf(r).ID)
	writeJSON(w, http.StatusCreated, s.madeJSON(inv, token))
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
	inv, token, err := s.st.ResetAdmin(r.Context(), adminOf(r).ID, id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("admin password reset", "admin", id, "by", adminOf(r).ID)
	writeJSON(w, http.StatusCreated, s.madeJSON(inv, token))
}

func (s *Server) revokeInvitation(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r, ids.Invitation)
	if !ok {
		return
	}
	if err := s.st.RevokeInvitation(r.Context(), id); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("invitation revoked", "invitation", id, "by", adminOf(r).ID)
	w.WriteHeader(http.StatusNoContent)
}

// checkInvitation tells the page what an invitation is for, and that it is live, before somebody
// types a password into it. A POST for the reason adminLink is one.
func (s *Server) checkInvitation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if !decode(w, r, &req) {
		return
	}
	inv, err := s.st.InvitationFor(r.Context(), req.Token)
	if err != nil {
		s.tokenRefused(r, err, "admin invitation")
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"kind": inv.Kind, "name": inv.Name, "expires_at": inv.ExpiresAt.Unix()})
}

// acceptInvitation spends an invitation on a password, and a name when it asks for one, and signs
// the admin in, as useAdminLink does.
func (s *Server) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
		credentials
	}
	if !decode(w, r, &req) {
		return
	}
	if !s.signInAll.allow("") {
		refuse(w, http.StatusTooManyRequests, CodeRateLimited, "Too many attempts. Wait a minute.")
		return
	}
	a, err := s.st.AcceptInvitation(r.Context(), req.Token, req.Name, req.Password)
	if err != nil {
		s.tokenRefused(r, err, "admin invitation")
		s.fail(w, r, err)
		return
	}
	if err := s.issue(w, r, a.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.Info("invitation accepted", "admin", a.ID)
	w.WriteHeader(http.StatusNoContent)
}
