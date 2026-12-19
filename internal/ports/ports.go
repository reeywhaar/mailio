// Package ports says whether the mail ports are open, three ways, since none is enough alone: when
// each last had a connection from a public address, whether mailio answers when it dials its own
// name, and whether a probe elsewhere on the internet gets through. It also says whether mail can
// leave on port 25, which built-in sending needs. The last two are checked every hour, and when an
// admin asks.
//
// Dialing its own name alone is not enough: on most hosts that never leaves the machine, so a
// provider's firewall in the way goes unseen. See docs/deploy.md.
package ports

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"net/smtp"
	"net/textproto"
	"sort"
	"sync"
	"syscall"
	"time"
)

// Port is one the mail host publishes.
type Port struct {
	Number int
	// TLS is whether it is encrypted from the first byte; the others start plain and offer STARTTLS.
	TLS bool
}

// Inbound is every port other servers and mail clients reach.
var Inbound = []Port{{25, false}, {465, true}, {587, false}, {993, true}}

// OutboundTarget is whose mail servers the outbound check dials on port 25: any domain whose
// servers always answer would do.
const OutboundTarget = "gmail.com"

// Outcome is one check's answer, in a few words for the admin interface.
type Outcome struct {
	OK   bool
	Text string
}

// Result is the last check of every port.
type Result struct {
	At time.Time
	// Own and Outside are by port number: mailio dialing its own name, and the probe elsewhere.
	Own     map[int]Outcome
	Outside map[int]Outcome
	// Outbound is port 25 going out.
	Outbound Outcome
}

// Watch keeps what is known about the ports: what reached them, and the last check.
type Watch struct {
	// Host is the mail host, the name the ports are published under.
	Host string
	// Own is the certificate the mail ports present now, PEM, which is how mailio knows itself
	// when it dials its own name.
	Own func() string

	since time.Time
	mu    sync.Mutex
	seen  map[int]time.Time
	last  *Result

	// Replaced in tests.
	dial  func(ctx context.Context, network, addr string) (net.Conn, error)
	mx    func(ctx context.Context, name string) ([]*net.MX, error)
	probe func(ctx context.Context, host string, port int) Outcome
}

// New starts watching the ports of host.
func New(host string, own func() string) *Watch {
	d := &net.Dialer{Timeout: 10 * time.Second}
	return &Watch{Host: host, Own: own, since: time.Now(), seen: map[int]time.Time{},
		dial: d.DialContext, mx: net.DefaultResolver.LookupMX, probe: firstAnswer(CheckHost{}, Globalping{})}
}

// Since is when watching began: a port no public address has reached since then, if that is a
// while ago, is likely closed.
func (w *Watch) Since() time.Time { return w.since }

// Seen is when each port last had a connection from a public address.
func (w *Watch) Seen() map[int]time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make(map[int]time.Time, len(w.seen))
	for p, t := range w.seen {
		out[p] = t
	}
	return out
}

// Last is the last check, or nil before the first.
func (w *Watch) Last() *Result {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.last
}

// Listener records, for port, each connection ln accepts from a public address.
func (w *Watch) Listener(ln net.Listener, port int) net.Listener {
	return &listener{Listener: ln, w: w, port: port}
}

type listener struct {
	net.Listener
	w    *Watch
	port int
}

func (l *listener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err == nil && public(c.RemoteAddr()) {
		l.w.mu.Lock()
		l.w.seen[l.port] = time.Now()
		l.w.mu.Unlock()
	}
	return c, err
}

// cgnat is the shared address space carriers put behind their own NAT: not the internet.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

func public(a net.Addr) bool {
	ap, err := netip.ParseAddrPort(a.String())
	if err != nil {
		return false
	}
	ip := ap.Addr().Unmap()
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !cgnat.Contains(ip)
}

// Every is how often Run checks the ports.
const Every = time.Hour

// Run checks the ports half a minute after start, once the listeners are up, and every hour
// after, logging what changed since the check before: a port closing, or opening again.
func (w *Watch) Run(ctx context.Context, log *slog.Logger) {
	t := time.NewTimer(30 * time.Second)
	defer t.Stop()
	var before *Result
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		res := w.Check(ctx)
		if ctx.Err() != nil {
			return
		}
		logChanges(log, before, res)
		before = res
		t.Reset(Every)
	}
}

// logChanges logs each outcome that differs from the check before, or failed on the first.
func logChanges(log *slog.Logger, before, now *Result) {
	changed := func(was map[int]Outcome, p int, o Outcome) bool {
		if before == nil {
			return !o.OK
		}
		return was[p].OK != o.OK
	}
	var wasOwn, wasOutside map[int]Outcome
	if before != nil {
		wasOwn, wasOutside = before.Own, before.Outside
	}
	for _, p := range Inbound {
		for _, c := range []struct {
			from string
			was  map[int]Outcome
			now  Outcome
		}{{"here", wasOwn, now.Own[p.Number]}, {"outside", wasOutside, now.Outside[p.Number]}} {
			if !changed(c.was, p.Number, c.now) {
				continue
			}
			if c.now.OK {
				log.Info("port open", "port", p.Number, "from", c.from, "result", c.now.Text)
			} else {
				log.Warn("port closed", "port", p.Number, "from", c.from, "result", c.now.Text)
			}
		}
	}
	if before == nil || before.Outbound.OK != now.Outbound.OK {
		// Info either way: behind a provider that blocks it, a relay carries the mail.
		log.Info("outbound 25", "open", now.Outbound.OK, "result", now.Outbound.Text)
	}
}

// Check checks every port now, all at once, and keeps the result. Bounded by a minute in all.
func (w *Watch) Check(ctx context.Context) *Result {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	res := &Result{At: time.Now(), Own: map[int]Outcome{}, Outside: map[int]Outcome{}}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, p := range Inbound {
		wg.Go(func() {
			own := w.self(ctx, p)
			mu.Lock()
			res.Own[p.Number] = own
			mu.Unlock()
		})
		wg.Go(func() {
			outside := w.probe(ctx, w.Host, p.Number)
			mu.Lock()
			res.Outside[p.Number] = outside
			mu.Unlock()
		})
	}
	wg.Go(func() {
		out := w.outbound(ctx)
		mu.Lock()
		res.Outbound = out
		mu.Unlock()
	})
	wg.Wait()
	w.mu.Lock()
	w.last = res
	w.mu.Unlock()
	return res
}

// self dials the mail host's own name on p and says whether mailio answers: the certificate
// presented is the one the mail ports have, rather than another server's in front.
func (w *Watch) self(ctx context.Context, p Port) Outcome {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	conn, err := w.dial(ctx, "tcp", net.JoinHostPort(w.Host, fmt.Sprint(p.Number)))
	if err != nil {
		return Outcome{Text: reason(err)}
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	}
	// Unverified: the question is whose certificate it is, not whether it is trusted.
	cfg := &tls.Config{ServerName: w.Host, InsecureSkipVerify: true}
	var state tls.ConnectionState
	if p.TLS {
		tc := tls.Client(conn, cfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			return Outcome{Text: reason(err)}
		}
		state = tc.ConnectionState()
	} else {
		c, err := smtp.NewClient(conn, w.Host)
		if err != nil {
			return Outcome{Text: reason(err)}
		}
		if err := c.StartTLS(cfg); err != nil {
			return Outcome{Text: reason(err)}
		}
		state, _ = c.TLSConnectionState()
		c.Quit()
	}
	if len(state.PeerCertificates) == 0 || !w.isOwn(state.PeerCertificates[0].Raw) {
		return Outcome{Text: "Another server answers"}
	}
	return Outcome{OK: true, Text: "OK"}
}

func (w *Watch) isOwn(der []byte) bool {
	block, _ := pem.Decode([]byte(w.Own()))
	if block == nil {
		return false
	}
	a, b := sha256.Sum256(der), sha256.Sum256(block.Bytes)
	return bytes.Equal(a[:], b[:])
}

// outbound dials OutboundTarget's mail servers on port 25 and waits for the greeting: what a
// provider that blocks outbound 25 never lets through.
func (w *Watch) outbound(ctx context.Context) Outcome {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	mxs, err := w.mx(ctx, OutboundTarget)
	if err != nil || len(mxs) == 0 {
		return Outcome{Text: "Could not look up " + OutboundTarget + "'s mail servers"}
	}
	sort.Slice(mxs, func(i, j int) bool { return mxs[i].Pref < mxs[j].Pref })
	host := mxs[0].Host
	conn, err := w.dial(ctx, "tcp", net.JoinHostPort(host, "25"))
	if err != nil {
		return Outcome{Text: "Blocked: " + reason(err)}
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	}
	tc := textproto.NewConn(conn)
	if _, _, err := tc.ReadResponse(220); err != nil {
		return Outcome{Text: "No greeting: " + reason(err)}
	}
	tc.PrintfLine("QUIT")
	return Outcome{OK: true, Text: "Open"}
}

// reason is an error in the words that matter here: a firewall dropping the connection times
// out, and nothing listening refuses it.
func reason(err error) string {
	var ne net.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout():
		return "timed out"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "refused"
	}
	return err.Error()
}
