package ports

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// prober is a service that connects to a port from elsewhere on the internet. An error is the
// service failing to say; a closed port is an Outcome.
type prober interface {
	Probe(ctx context.Context, host string, port int) (Outcome, error)
}

// serviceShare is how long each service gets before the next is asked: two of them fit in a
// check's minute.
const serviceShare = 25 * time.Second

// places is how many places each probe connects from.
const places = 3

// firstAnswer probes through each service in turn until one says: check-host.net, then Globalping
// when it cannot. Asking means a third party connects to the mail host, and learns its name.
func firstAnswer(services ...prober) func(ctx context.Context, host string, port int) Outcome {
	return func(ctx context.Context, host string, port int) Outcome {
		var whys []string
		for _, s := range services {
			ctx, cancel := context.WithTimeout(ctx, serviceShare)
			out, err := s.Probe(ctx, host, port)
			cancel()
			if err == nil {
				return out
			}
			whys = append(whys, err.Error())
		}
		return Outcome{Text: "Could not check: " + strings.Join(whys, "; ")}
	}
}

// tally says how a probe from several places went: open from any is open, as the places are picked
// at random and one behind a country's filtering can fail to reach anything.
func tally(done, open int, why string) Outcome {
	switch {
	case open > 0:
		return Outcome{OK: true, Text: fmt.Sprintf("Open from %d of %d places", open, done)}
	case why != "":
		return Outcome{Text: fmt.Sprintf("Closed from %d of %d places: %s", done, done, why)}
	}
	return Outcome{Text: fmt.Sprintf("Closed from %d of %d places", done, done)}
}

// CheckHost probes a port from check-host.net's servers, a few countries apart.
// See https://check-host.net/about/api.
type CheckHost struct {
	// Base is the service's address, replaced in tests.
	Base string
	// Client is the HTTP client, nil for one with a timeout.
	Client *http.Client
}

const checkHostBase = "https://check-host.net"

// Probe connects to host on port from check-host.net's servers and says from how many it got
// through.
func (c CheckHost) Probe(ctx context.Context, host string, port int) (Outcome, error) {
	base := c.Base
	if base == "" {
		base = checkHostBase
	}
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	var started struct {
		OK        int                        `json:"ok"`
		RequestID string                     `json:"request_id"`
		Nodes     map[string]json.RawMessage `json:"nodes"`
	}
	const name = "check-host.net"
	q := url.Values{"host": {fmt.Sprintf("%s:%d", host, port)}, "max_nodes": {fmt.Sprint(places)}}
	if err := fetchJSON(ctx, client, name, http.MethodGet, base+"/check-tcp?"+q.Encode(), nil, &started); err != nil {
		return Outcome{}, err
	}
	if started.OK != 1 || started.RequestID == "" || len(started.Nodes) == 0 {
		return Outcome{}, errors.New("check-host.net started no probe")
	}
	// In order, so the reason a closed port gives is the same each time.
	nodes := make([]string, 0, len(started.Nodes))
	for node := range started.Nodes {
		nodes = append(nodes, node)
	}
	sort.Strings(nodes)

	// A node's result is null until it is done, a list holding {"time", "address"} when it
	// connected and {"error"} when it did not.
	type attempt struct {
		Time  *float64 `json:"time"`
		Error string   `json:"error"`
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return Outcome{}, errors.New("check-host.net took too long")
		case <-tick.C:
		}
		var results map[string][]attempt
		if err := fetchJSON(ctx, client, name, http.MethodGet, base+"/check-result/"+url.PathEscape(started.RequestID), nil, &results); err != nil {
			return Outcome{}, err
		}
		done, open, why := 0, 0, ""
		for _, node := range nodes {
			r := results[node]
			if r == nil {
				continue
			}
			done++
			if len(r) > 0 && r[0].Time != nil && r[0].Error == "" {
				open++
			} else if len(r) > 0 && why == "" {
				why = r[0].Error
			}
		}
		if done < len(nodes) {
			continue
		}
		return tally(done, open, why), nil
	}
}

// fetchJSON asks name's service and reads its JSON answer into into. body, if not nil, is sent as
// JSON. A service out of time says it took too long, rather than how the request broke off.
func fetchJSON(ctx context.Context, client *http.Client, name, method, u string, body, into any) error {
	var sent io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		sent = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, sent)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "mailio")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%s took too long", name)
		}
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("%s answered %s", name, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(into)
}
