package ports

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"syscall"
	"testing"

	gosmtp "github.com/emersion/go-smtp"

	"mailio/internal/certs"
)

// conn is a connection from addr, which is all Listener looks at.
type conn struct {
	net.Conn
	addr net.Addr
}

func (c conn) RemoteAddr() net.Addr { return c.addr }

type listener1 struct {
	net.Listener
	next chan net.Conn
}

func (l listener1) Accept() (net.Conn, error) { return <-l.next, nil }

// A port is seen from outside when a public address connects, and not for a private, loopback or
// carrier-NAT one.
func TestAPortIsSeenFromOutsideOnlyByAPublicAddress(t *testing.T) {
	w := New("mail.example.org", func() string { return "" })
	next := make(chan net.Conn, 1)
	ln := w.Listener(listener1{next: next}, 25)
	for _, ip := range []string{"10.0.0.7", "172.17.0.1", "192.168.1.2", "127.0.0.1", "100.64.1.1", "::1", "fd00::1"} {
		next <- conn{addr: &net.TCPAddr{IP: net.ParseIP(ip), Port: 40000}}
		ln.Accept()
	}
	if len(w.Seen()) != 0 {
		t.Fatalf("seen from a private address: %v", w.Seen())
	}
	next <- conn{addr: &net.TCPAddr{IP: net.ParseIP("203.0.113.7"), Port: 40000}}
	ln.Accept()
	if _, ok := w.Seen()[25]; !ok {
		t.Errorf("not seen from a public address: %v", w.Seen())
	}
}

// own is a TLS certificate and its PEM, as the mail ports would present it.
func own(t *testing.T) (tls.Certificate, string) {
	t.Helper()
	c, err := certs.SelfSigned("mail.example.org")
	if err != nil {
		t.Fatal(err)
	}
	pair, err := tls.X509KeyPair([]byte(c.Chain), []byte(c.Key))
	if err != nil {
		t.Fatal(err)
	}
	return pair, c.Chain
}

// smtpd is a server that offers STARTTLS with pair, as 25 and 587 do.
type smtpd struct{}

func (smtpd) NewSession(*gosmtp.Conn) (gosmtp.Session, error) { return session{}, nil }

type session struct{}

func (session) Mail(string, *gosmtp.MailOptions) error { return nil }
func (session) Rcpt(string, *gosmtp.RcptOptions) error { return nil }
func (session) Data(io.Reader) error                   { return nil }
func (session) Reset()                                 {}
func (session) Logout() error                          { return nil }

// rig serves each port on a local address, 465 and 993 with TLS from the first byte and 25 and
// 587 with STARTTLS, and dials them by number.
func rig(t *testing.T, pair tls.Certificate) *Watch {
	t.Helper()
	cfg := &tls.Config{Certificates: []tls.Certificate{pair}}
	addrs := map[string]string{}
	for _, p := range Inbound {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addrs[fmt.Sprintf("mail.example.org:%d", p.Number)] = ln.Addr().String()
		if p.TLS {
			tl := tls.NewListener(ln, cfg)
			go func() {
				for {
					c, err := tl.Accept()
					if err != nil {
						return
					}
					go func() { c.(*tls.Conn).Handshake(); c.Close() }()
				}
			}()
			t.Cleanup(func() { tl.Close() })
			continue
		}
		s := gosmtp.NewServer(smtpd{})
		s.Domain = "mail.example.org"
		s.TLSConfig = cfg
		go s.Serve(ln)
		t.Cleanup(func() { s.Close() })
	}
	w := New("mail.example.org", nil)
	d := &net.Dialer{}
	w.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if to, ok := addrs[addr]; ok {
			return d.DialContext(ctx, network, to)
		}
		return nil, fmt.Errorf("dial %s: no such address", addr)
	}
	return w
}

// Dialing its own name, mailio answers on every port when the certificate there is its own, and
// another server does when it is not.
func TestMailioKnowsItselfOnItsOwnPorts(t *testing.T) {
	pair, chain := own(t)
	w := rig(t, pair)
	w.Own = func() string { return chain }
	for _, p := range Inbound {
		if got := w.self(context.Background(), p); !got.OK || got.Text != "OK" {
			t.Errorf("%d: %+v", p.Number, got)
		}
	}
	_, other := own(t)
	w.Own = func() string { return other }
	for _, p := range Inbound {
		if got := w.self(context.Background(), p); got.OK || got.Text != "Another server answers" {
			t.Errorf("%d with another certificate: %+v", p.Number, got)
		}
	}
}

// A port nothing listens on refuses, and one a firewall drops times out.
func TestAClosedPortSaysHow(t *testing.T) {
	w := New("mail.example.org", func() string { return "" })
	w.dial = func(context.Context, string, string) (net.Conn, error) {
		return nil, &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}
	}
	if got := w.self(context.Background(), Inbound[0]); got.OK || got.Text != "refused" {
		t.Errorf("refused: %+v", got)
	}
	w.dial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		return nil, context.DeadlineExceeded
	}
	if got := w.self(context.Background(), Inbound[0]); got.Text != "timed out" {
		t.Errorf("dropped: %+v", got)
	}
}

// Outbound 25 is open when the target's first mail server greets, and blocked when it cannot be
// reached.
func TestOutbound25IsOpenWhenAMailServerGreets(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			io.WriteString(c, "220 mx.example.net ESMTP\r\n")
			io.Copy(io.Discard, c)
			c.Close()
		}
	}()
	w := New("mail.example.org", func() string { return "" })
	w.mx = func(_ context.Context, name string) ([]*net.MX, error) {
		if name != OutboundTarget {
			t.Errorf("looked up %s", name)
		}
		return []*net.MX{{Host: "backup.example.net.", Pref: 20}, {Host: "mx.example.net.", Pref: 10}}, nil
	}
	var dialed string
	w.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		dialed = addr
		return (&net.Dialer{}).DialContext(ctx, network, ln.Addr().String())
	}
	if got := w.outbound(context.Background()); !got.OK || got.Text != "Open" {
		t.Errorf("open: %+v", got)
	}
	if dialed != "mx.example.net.:25" {
		t.Errorf("dialed %s, not the most preferred server", dialed)
	}
	w.dial = func(context.Context, string, string) (net.Conn, error) { return nil, context.DeadlineExceeded }
	if got := w.outbound(context.Background()); got.OK || got.Text != "Blocked: timed out" {
		t.Errorf("blocked: %+v", got)
	}
}

// checkHost answers like check-host.net: a probe started on three nodes, then their results, one
// still running on the first read.
func checkHost(t *testing.T, results string) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	reads := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Accept") != "application/json" {
			t.Errorf("asked for %q", r.Header.Get("Accept"))
		}
		switch {
		case r.URL.Path == "/check-tcp":
			if got := r.URL.Query().Get("host"); got != "mail.example.org:25" {
				t.Errorf("probed %s", got)
			}
			io.WriteString(w, `{"ok":1,"request_id":"5f03","nodes":{"a.node":["de"],"b.node":["us"],"c.node":["ir"]}}`)
		case r.URL.Path == "/check-result/5f03":
			mu.Lock()
			reads++
			first := reads == 1
			mu.Unlock()
			if first {
				io.WriteString(w, `{"a.node":null,"b.node":null,"c.node":null}`)
				return
			}
			io.WriteString(w, results)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// The probe from outside says from how many places it got through: open from any is open.
func TestTheProbeFromOutsideCountsThePlacesThatGotThrough(t *testing.T) {
	srv := checkHost(t, `{"a.node":[{"address":"203.0.113.7","time":0.04}],"b.node":[{"address":"203.0.113.7","time":0.09}],"c.node":[{"error":"Connection timed out"}]}`)
	if got, err := (CheckHost{Base: srv.URL}).Probe(context.Background(), "mail.example.org", 25); err != nil || !got.OK || got.Text != "Open from 2 of 3 places" {
		t.Errorf("open: %+v, %v", got, err)
	}
	srv = checkHost(t, `{"a.node":[{"error":"Connection timed out"}],"b.node":[{"error":"Connection timed out"}],"c.node":[{"error":"Connection refused"}]}`)
	if got, err := (CheckHost{Base: srv.URL}).Probe(context.Background(), "mail.example.org", 25); err != nil || got.OK || got.Text != "Closed from 3 of 3 places: Connection timed out" {
		t.Errorf("closed: %+v, %v", got, err)
	}
	if _, err := (CheckHost{Base: "http://127.0.0.1:1"}).Probe(context.Background(), "mail.example.org", 25); err == nil {
		t.Error("unreachable check-host.net said something")
	}
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "Page temporarily unavailable", http.StatusInternalServerError)
	}))
	t.Cleanup(down.Close)
	if _, err := (CheckHost{Base: down.URL}).Probe(context.Background(), "mail.example.org", 25); err == nil || err.Error() != "check-host.net answered 500 Internal Server Error" {
		t.Errorf("down: %v", err)
	}
}

// globalping answers like Globalping: a measurement started, then its results, still in progress
// on the first read.
func globalping(t *testing.T, results string) *httptest.Server {
	t.Helper()
	var mu sync.Mutex
	reads := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/measurements":
			var ask struct {
				Type    string `json:"type"`
				Target  string `json:"target"`
				Limit   int    `json:"limit"`
				Options struct {
					Protocol string `json:"protocol"`
					Port     int    `json:"port"`
				} `json:"measurementOptions"`
			}
			if err := json.NewDecoder(r.Body).Decode(&ask); err != nil {
				t.Errorf("asked: %v", err)
			}
			if ask.Type != "ping" || ask.Target != "mail.example.org" || ask.Limit != 3 || ask.Options.Protocol != "TCP" || ask.Options.Port != 25 {
				t.Errorf("asked %+v", ask)
			}
			w.WriteHeader(http.StatusAccepted)
			io.WriteString(w, `{"id":"m1","probesCount":3}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/measurements/m1":
			mu.Lock()
			reads++
			first := reads == 1
			mu.Unlock()
			if first {
				io.WriteString(w, `{"status":"in-progress","results":[]}`)
				return
			}
			io.WriteString(w, `{"status":"finished","results":`+results+`}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// Globalping, asked when check-host.net cannot say, counts the places the same way.
func TestGlobalpingCountsThePlacesThatGotThrough(t *testing.T) {
	got1 := `{"result":{"status":"finished","rawOutput":"Reply from mail.example.org","stats":{"rcv":1}}}`
	lost := `{"result":{"status":"finished","rawOutput":"No reply from mail.example.org","stats":{"rcv":0}}}`
	failed := `{"result":{"status":"failed","rawOutput":"mail.example.org: Name or service not known\nmore","stats":{"rcv":0}}}`
	srv := globalping(t, "["+got1+","+got1+","+lost+"]")
	if got, err := (Globalping{Base: srv.URL}).Probe(context.Background(), "mail.example.org", 25); err != nil || !got.OK || got.Text != "Open from 2 of 3 places" {
		t.Errorf("open: %+v, %v", got, err)
	}
	srv = globalping(t, "["+lost+","+lost+","+lost+"]")
	if got, err := (Globalping{Base: srv.URL}).Probe(context.Background(), "mail.example.org", 25); err != nil || got.OK || got.Text != "Closed from 3 of 3 places" {
		t.Errorf("closed: %+v, %v", got, err)
	}
	srv = globalping(t, "["+lost+","+failed+","+lost+"]")
	if got, err := (Globalping{Base: srv.URL}).Probe(context.Background(), "mail.example.org", 25); err != nil || got.OK || got.Text != "Closed from 3 of 3 places: mail.example.org: Name or service not known" {
		t.Errorf("failed: %+v, %v", got, err)
	}
	if _, err := (Globalping{Base: "http://127.0.0.1:1"}).Probe(context.Background(), "mail.example.org", 25); err == nil {
		t.Error("unreachable Globalping said something")
	}
}

// service is a prober that answers what it is told and counts how often it was asked.
type service struct {
	out   Outcome
	err   error
	asked int
}

func (s *service) Probe(context.Context, string, int) (Outcome, error) {
	s.asked++
	return s.out, s.err
}

// The probe from outside asks the next service only when one cannot say, and says why each
// could not when none can.
func TestTheProbeFromOutsideFallsBackToTheNextService(t *testing.T) {
	open := Outcome{OK: true, Text: "Open from 3 of 3 places"}
	first, second := &service{out: open}, &service{out: open}
	if got := firstAnswer(first, second)(context.Background(), "mail.example.org", 25); got != open || second.asked != 0 {
		t.Errorf("first answered: %+v, second asked %d times", got, second.asked)
	}
	closed := Outcome{Text: "Closed from 3 of 3 places"}
	first, second = &service{err: errors.New("check-host.net answered 500 Internal Server Error")}, &service{out: closed}
	if got := firstAnswer(first, second)(context.Background(), "mail.example.org", 25); got != closed {
		t.Errorf("second answered: %+v", got)
	}
	first, second = &service{err: errors.New("check-host.net took too long")}, &service{err: errors.New("Globalping answered 429 Too Many Requests")}
	got := firstAnswer(first, second)(context.Background(), "mail.example.org", 25)
	if got.OK || got.Text != "Could not check: check-host.net took too long; Globalping answered 429 Too Many Requests" {
		t.Errorf("none answered: %+v", got)
	}
}

// A check checks every port both ways and outbound 25, and is kept.
func TestACheckIsKept(t *testing.T) {
	pair, chain := own(t)
	w := rig(t, pair)
	w.Own = func() string { return chain }
	w.mx = func(context.Context, string) ([]*net.MX, error) { return nil, fmt.Errorf("no dns here") }
	var probed []int
	var mu sync.Mutex
	w.probe = func(_ context.Context, host string, port int) Outcome {
		mu.Lock()
		probed = append(probed, port)
		mu.Unlock()
		return Outcome{OK: true, Text: "Open from 3 of 3 places"}
	}
	if w.Last() != nil {
		t.Fatal("a check before any was made")
	}
	res := w.Check(context.Background())
	if w.Last() != res || len(res.Own) != 4 || len(res.Outside) != 4 || len(probed) != 4 {
		t.Errorf("result: %+v, probed %v", res, probed)
	}
	if res.Outbound.OK || !strings.Contains(res.Outbound.Text, OutboundTarget) {
		t.Errorf("outbound without dns: %+v", res.Outbound)
	}
}

// The hourly check logs a port that fails on the first check and each change after, and nothing
// for one that stays as it was.
func TestTheHourlyCheckLogsWhatChanged(t *testing.T) {
	var logged bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logged, nil))
	result := func(own25 bool) *Result {
		r := &Result{Own: map[int]Outcome{}, Outside: map[int]Outcome{}, Outbound: Outcome{Text: "Blocked: timed out"}}
		for _, p := range Inbound {
			r.Own[p.Number] = Outcome{OK: true, Text: "OK"}
			r.Outside[p.Number] = Outcome{OK: true, Text: "Open from 3 of 3 places"}
		}
		if !own25 {
			r.Own[25] = Outcome{Text: "refused"}
		}
		return r
	}
	lines := func() []string {
		t.Helper()
		out := strings.Split(strings.TrimSpace(logged.String()), "\n")
		logged.Reset()
		if len(out) == 1 && out[0] == "" {
			return nil
		}
		return out
	}

	logChanges(log, nil, result(false))
	got := lines()
	if len(got) != 2 || !strings.Contains(got[0], `"level":"WARN","msg":"port closed","port":25,"from":"here","result":"refused"`) ||
		!strings.Contains(got[1], `"msg":"outbound 25","open":false`) {
		t.Errorf("first check:\n%s", strings.Join(got, "\n"))
	}
	logChanges(log, result(false), result(false))
	if got := lines(); got != nil {
		t.Errorf("nothing changed:\n%s", strings.Join(got, "\n"))
	}
	logChanges(log, result(false), result(true))
	if got := lines(); len(got) != 1 || !strings.Contains(got[0], `"level":"INFO","msg":"port open","port":25,"from":"here"`) {
		t.Errorf("open again:\n%s", strings.Join(got, "\n"))
	}
}
