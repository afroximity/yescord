// Package probe measures whether hosts are reachable over HTTPS. It talks to
// the network exactly like an app would (system DNS servers, real TLS), so a
// poisoned DNS answer or an SNI reset both show up as a failure.
package probe

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Target is a host to test. Control hosts are never blocked: a method that
// breaks them is worse than no method.
type Target struct {
	Host    string
	Control bool
}

// Targets: what Turkish ISPs block (Discord app + CDN + gateway, Roblox,
// Wattpad, Pastebin, adult sites) and controls that must keep working.
var Targets = []Target{
	{Host: "discord.com"},
	{Host: "gateway.discord.gg"},
	{Host: "cdn.discordapp.com"},
	{Host: "media.discordapp.net"},
	{Host: "updates.discord.com"},
	{Host: "www.roblox.com"},
	{Host: "www.wattpad.com"},
	{Host: "pastebin.com"},
	{Host: "www.pornhub.com"},
	{Host: "www.xvideos.com"},
	{Host: "www.google.com", Control: true},
	{Host: "www.cloudflare.com", Control: true},
	{Host: "github.com", Control: true},
	{Host: "www.microsoft.com", Control: true},
	{Host: "store.steampowered.com", Control: true},
}

// Result is the pass rate of one host over all attempts.
type Result struct {
	Target
	Pass  int
	Total int
	Err   string // last error
}

func (r Result) Rate() float64 {
	if r.Total == 0 {
		return 0
	}
	return float64(r.Pass) / float64(r.Total)
}

const attemptTimeout = 7 * time.Second

// profiles: browsers send a post-quantum ClientHello that spans two TCP
// segments, older clients a short one. DPI treats them differently, so every
// round tests both.
var profiles = [][]tls.CurveID{
	{tls.X25519, tls.CurveP256},
	nil, // Go default: includes X25519MLKEM768
}

// Run tests every target `rounds` times with both TLS profiles, hosts in
// parallel. It returns one Result per target, in order.
func Run(ctx context.Context, targets []Target, rounds int) []Result {
	out := make([]Result, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		out[i].Target = t
		wg.Add(1)
		go func(r *Result) {
			defer wg.Done()
			for n := 0; n < rounds; n++ {
				for _, curves := range profiles {
					if ctx.Err() != nil {
						return
					}
					r.Total++
					if err := Once(ctx, r.Host, curves); err != nil {
						r.Err = err.Error()
					} else {
						r.Pass++
					}
				}
			}
		}(&out[i])
	}
	wg.Wait()
	return out
}

// Once makes a single fresh HTTPS request. Any HTTP response over a
// certificate valid for host counts as reachable.
func Once(ctx context.Context, host string, curves []tls.CurveID) error {
	ctx, cancel := context.WithTimeout(ctx, attemptTimeout)
	defer cancel()
	dialer := &net.Dialer{
		Timeout: attemptTimeout,
		// PreferGo: query the configured DNS servers directly instead of the
		// OS cache, which may still hold a poisoned answer.
		Resolver: &net.Resolver{PreferGo: true},
	}
	tr := &http.Transport{
		DialContext:           dialer.DialContext,
		TLSClientConfig:       &tls.Config{ServerName: host, CurvePreferences: curves, MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout:   attemptTimeout,
		ResponseHeaderTimeout: attemptTimeout,
		DisableKeepAlives:     true,
		ForceAttemptHTTP2:     true,
		Proxy:                 nil,
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{
		Transport:     tr,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+host+"/", nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	return nil
}

// Score rates a result set: every reachable blocked host adds, every broken
// control host costs three times as much.
func Score(rs []Result) float64 {
	var s float64
	for _, r := range rs {
		if r.Control {
			s -= 30 * (1 - r.Rate())
		} else {
			s += 10 * r.Rate()
		}
	}
	return s
}

// Blocked returns the non-control hosts that are not fully reachable.
func Blocked(rs []Result) []string {
	var out []string
	for _, r := range rs {
		if !r.Control && r.Rate() < 1 {
			out = append(out, r.Host)
		}
	}
	return out
}

// Perfect reports whether every host passed every attempt.
func Perfect(rs []Result) bool {
	for _, r := range rs {
		if r.Rate() < 1 {
			return false
		}
	}
	return len(rs) > 0
}

// Detail lists every host that failed with its pass count and last error, so
// the log shows whether DNS, the TLS handshake or the response was at fault.
func Detail(rs []Result) string {
	var b strings.Builder
	for _, r := range rs {
		if r.Rate() == 1 {
			continue
		}
		fmt.Fprintf(&b, "%s %d/%d (%s); ", r.Host, r.Pass, r.Total, r.Err)
	}
	if b.Len() == 0 {
		return "all hosts reachable"
	}
	return b.String()
}

// Lookup resolves host through one DNS server ("" = the system's), bypassing
// the OS cache. It is used to tell DNS blocking apart from DPI blocking.
func Lookup(ctx context.Context, host, server string) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	r := &net.Resolver{PreferGo: true}
	if server != "" {
		r.Dial = func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 4 * time.Second}).DialContext(ctx, network, server)
		}
	}
	return r.LookupHost(ctx, host)
}
