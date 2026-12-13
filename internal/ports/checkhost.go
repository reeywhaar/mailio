package ports

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"time"
)

// CheckHost probes a port from check-host.net's servers, a few countries apart: the one check here
// made from outside, which means asking check-host.net, a third party, to connect to the mail host.
// See https://check-host.net/about/api.
type CheckHost struct {
	// Base is the service's address, replaced in tests.
	Base string
	// Client is the HTTP client, nil for one with a timeout.
	Client *http.Client
}

const checkHostBase = "https://check-host.net"

// checkHostNodes is how many of its servers each probe asks.
const checkHostNodes = 3

// Probe connects to host on port from check-host.net's servers and says from how many it got
// through.
func (c CheckHost) Probe(ctx context.Context, host string, port int) Outcome {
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
	q := url.Values{"host": {fmt.Sprintf("%s:%d", host, port)}, "max_nodes": {fmt.Sprint(checkHostNodes)}}
	if err := getJSON(ctx, client, base+"/check-tcp?"+q.Encode(), &started); err != nil {
		return Outcome{Text: "Could not check: " + err.Error()}
	}
	if started.OK != 1 || started.RequestID == "" || len(started.Nodes) == 0 {
		return Outcome{Text: "Could not check: check-host.net started no probe"}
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
			return Outcome{Text: "Could not check: check-host.net took too long"}
		case <-tick.C:
		}
		var results map[string][]attempt
		if err := getJSON(ctx, client, base+"/check-result/"+url.PathEscape(started.RequestID), &results); err != nil {
			return Outcome{Text: "Could not check: " + err.Error()}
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
		// Open from anywhere is open: the nodes are picked at random, and one behind a country's
		// filtering can fail to reach anything.
		switch {
		case open > 0:
			return Outcome{OK: true, Text: fmt.Sprintf("Open from %d of %d places", open, done)}
		case why != "":
			return Outcome{Text: fmt.Sprintf("Closed from %d of %d places: %s", done, done, why)}
		}
		return Outcome{Text: fmt.Sprintf("Closed from %d of %d places", done, done)}
	}
}

func getJSON(ctx context.Context, client *http.Client, u string, into any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("check-host.net answered %s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(into)
}
