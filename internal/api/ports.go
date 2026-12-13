package api

import (
	"net/http"

	"mailio/internal/ports"
)

// portsJSON is what is known about each mail port: when a public address last reached it, null if
// none has since watching began, and the last check, mailio dialing its own name and the probe
// from outside, null before the first. outbound is port 25 going out.
func portsJSON(p Ports) map[string]any {
	seen, last := p.Seen(), p.Last()
	outcome := func(o ports.Outcome, ok bool) any {
		if !ok {
			return nil
		}
		return map[string]any{"ok": o.OK, "text": o.Text}
	}
	inbound := make([]map[string]any, 0, len(ports.Inbound))
	for _, port := range ports.Inbound {
		row := map[string]any{"port": port.Number, "seen": nil, "own": nil, "outside": nil}
		if t, ok := seen[port.Number]; ok {
			row["seen"] = t.Unix()
		}
		if last != nil {
			own, ok := last.Own[port.Number]
			row["own"] = outcome(own, ok)
			outside, ok := last.Outside[port.Number]
			row["outside"] = outcome(outside, ok)
		}
		inbound = append(inbound, row)
	}
	out := map[string]any{"since": p.Since().Unix(), "inbound": inbound, "outbound": nil, "checked_at": nil}
	if last != nil {
		out["outbound"] = outcome(last.Outbound, true)
		out["checked_at"] = last.At.Unix()
	}
	return out
}

// checkPorts checks every mail port now, from here and from outside, and whether mail can leave
// on 25, rather than at the next hourly check, and answers with what is known after.
func (s *Server) checkPorts(w http.ResponseWriter, r *http.Request) {
	if s.mail == nil {
		refuse(w, http.StatusConflict, CodeConflict, "The mail server is not running.")
		return
	}
	p := s.mail.Ports()
	p.Check(r.Context())
	s.log.Info("ports checked", "by", adminOf(r).ID)
	writeJSON(w, http.StatusOK, portsJSON(p))
}
