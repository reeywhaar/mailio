package ports

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Globalping probes a port from Globalping's probes, a few picked at random: asked when
// check-host.net cannot say. Free without an account, 250 probe runs an hour from one address.
// See https://globalping.io/docs/api.globalping.io.
type Globalping struct {
	// Base is the service's address, replaced in tests.
	Base string
	// Client is the HTTP client, nil for one with a timeout.
	Client *http.Client
}

const globalpingBase = "https://api.globalping.io"

// Probe connects to host on port from Globalping's probes, a TCP ping of one packet each, and
// says from how many it got through.
func (g Globalping) Probe(ctx context.Context, host string, port int) (Outcome, error) {
	base := g.Base
	if base == "" {
		base = globalpingBase
	}
	client := g.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	const name = "Globalping"
	ask := map[string]any{
		"type":   "ping",
		"target": host,
		"limit":  places,
		"measurementOptions": map[string]any{
			"protocol": "TCP",
			"port":     port,
			"packets":  1,
		},
	}
	var started struct {
		ID string `json:"id"`
	}
	if err := fetchJSON(ctx, client, name, http.MethodPost, base+"/v1/measurements", ask, &started); err != nil {
		return Outcome{}, err
	}
	if started.ID == "" {
		return Outcome{}, errors.New("Globalping started no probe")
	}

	// The measurement is in-progress until every probe is done. A probe that connected received
	// its packet; one that failed, as on a name it could not look up, says why in its output.
	var measured struct {
		Status  string `json:"status"`
		Results []struct {
			Result struct {
				Status    string `json:"status"`
				RawOutput string `json:"rawOutput"`
				Stats     struct {
					Rcv int `json:"rcv"`
				} `json:"stats"`
			} `json:"result"`
		} `json:"results"`
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return Outcome{}, errors.New("Globalping took too long")
		case <-tick.C:
		}
		if err := fetchJSON(ctx, client, name, http.MethodGet, base+"/v1/measurements/"+url.PathEscape(started.ID), nil, &measured); err != nil {
			return Outcome{}, err
		}
		if measured.Status == "in-progress" {
			continue
		}
		if len(measured.Results) == 0 {
			return Outcome{}, errors.New("Globalping found no probes")
		}
		open, why := 0, ""
		for _, r := range measured.Results {
			switch {
			case r.Result.Stats.Rcv > 0:
				open++
			case r.Result.Status == "failed" && why == "":
				why = firstLine(r.Result.RawOutput)
			}
		}
		return tally(len(measured.Results), open, why), nil
	}
}

// firstLine is s up to its first line break, trimmed.
func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}
