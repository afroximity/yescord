// Package presets is the data behind the tray's Preset / DNS / Scope menus:
// GoodbyeDPI methods, the ISP -> method mapping and the DNS redirect targets.
package presets

import (
	"fmt"
	"regexp"
	"strings"
)

// Method is one GoodbyeDPI argument set.
type Method struct {
	ID   string
	Args []string
}

// Label is what the menu shows for a method: its raw arguments.
func (m Method) Label() string { return strings.Join(m.shortArgs(), " ") }

func (m Method) shortArgs() []string {
	out := make([]string, 0, len(m.Args))
	for _, a := range m.Args {
		if len(a) > 24 {
			a = a[:10] + "…"
		}
		out = append(out, a)
	}
	return out
}

// fakeHello is the fake TLS ClientHello Yescord 1.x shipped with.
const fakeHello = "160301FFFF01FFFFFF0303594F5552204144564552544953454D454E542048455245202D202431302F6D6F000000000009000000050003000000"

// Methods are listed in the order Auto tries them.
// ttl5/ttl3/mode5/mode9 are the GoodbyeDPI-Turkey set, fake is Yescord 1.x.
var Methods = []Method{
	{ID: "mode1", Args: []string{"-1"}},
	{ID: "mode2", Args: []string{"-2"}},
	{ID: "mode4", Args: []string{"-4"}},
	{ID: "ttl5", Args: []string{"-5", "--set-ttl", "5"}},
	{ID: "mode5", Args: []string{"-5"}},
	{ID: "ttl3", Args: []string{"--set-ttl", "3"}},
	{ID: "mode9", Args: []string{"-9"}},
	{ID: "fake", Args: []string{"-9", "--fake-gen", "5", "--fake-from-hex", fakeHello}},
	{ID: "mode6", Args: []string{"-6"}},
	{ID: "mode7", Args: []string{"-7"}},
}

// ISP maps a Turkish provider to the methods worth trying, best first.
type ISP struct {
	ID      string
	Name    string
	Methods []string
}

// ISPs: Türk Telekom and Superonline follow GoodbyeDPI-Turkey (default script
// and its "superonline" alternatives). The others start from the general
// Turkey default until field reports say otherwise.
// Starting profiles, not ISP compatibility guarantees. A manual method
// replaces the selected profile; DNS is always an independent setting.
var ISPs = []ISP{
	{ID: "tt", Name: "Türk Telekom", Methods: []string{"ttl5", "mode5", "mode9"}},
	{ID: "superonline", Name: "Superonline", Methods: []string{"mode1", "mode2", "mode5"}},
	{ID: "vodafone", Name: "Vodafone", Methods: []string{"mode5", "ttl5", "mode9"}},
}

type DNS struct {
	ID, Name string
	Stamps   []string
}

const DNSOff = "off"

var DNSServers = []DNS{
	{ID: "cloudflare", Name: "Cloudflare · DoH", Stamps: []string{"sdns://AgcAAAAAAAAABzEuMC4wLjEAEmRucy5jbG91ZGZsYXJlLmNvbQovZG5zLXF1ZXJ5", "sdns://AgcAAAAAAAAABzEuMC4wLjEABzEuMC4wLjEKL2Rucy1xdWVyeQ"}},
	{ID: "quad9", Name: "Quad9 · DoH", Stamps: []string{"sdns://AgMAAAAAAAAABzkuOS45LjkgsBkgdEu7dsmrBT4B4Ht-BQ5HPSD3n3vqQ1-v5DydJC8SZG5zOS5xdWFkOS5uZXQ6NDQzCi9kbnMtcXVlcnk", "sdns://AgMAAAAAAAAADTE0OS4xMTIuMTEyLjkgsBkgdEu7dsmrBT4B4Ht-BQ5HPSD3n3vqQ1-v5DydJC8SZG5zOS5xdWFkOS5uZXQ6NDQzCi9kbnMtcXVlcnk"}},
	{ID: "google", Name: "Google · DoH", Stamps: []string{"sdns://AgUAAAAAAAAABzguOC44LjggalBisNF41VbxY7E7Gw8ZQ10CWIKRzHVYnf7m6xHI1cMHOC44LjguOAovZG5zLXF1ZXJ5", "sdns://AgUAAAAAAAAABzguOC40LjQgalBisNF41VbxY7E7Gw8ZQ10CWIKRzHVYnf7m6xHI1cMHOC44LjQuNAovZG5zLXF1ZXJ5"}},
	{ID: "quad9-dnscrypt", Name: "Quad9 · DNSCrypt", Stamps: []string{"sdns://AQMAAAAAAAAADDkuOS45Ljk6ODQ0MyBnyEe4yHWM0SAkVUO-dWdG3zTfHYTAC4xHA2jfgh2GPhkyLmRuc2NyeXB0LWNlcnQucXVhZDkubmV0", "sdns://AQMAAAAAAAAAEjE0OS4xMTIuMTEyLjk6ODQ0MyBnyEe4yHWM0SAkVUO-dWdG3zTfHYTAC4xHA2jfgh2GPhkyLmRuc2NyeXB0LWNlcnQucXVhZDkubmV0"}},
}

const (
	ScopeAll  = "all"
	ScopeList = "list"

	PresetAuto   = "auto"
	PresetCustom = "custom"

	DefaultMethod = "mode9"
	DefaultDNS    = "cloudflare"
)

func FindMethod(id string) (Method, bool) {
	for _, m := range Methods {
		if m.ID == id {
			return m, true
		}
	}
	return Method{}, false
}

func FindISP(id string) (ISP, bool) {
	for _, i := range ISPs {
		if i.ID == id {
			return i, true
		}
	}
	return ISP{}, false
}

func FindDNS(id string) (DNS, bool) {
	for _, d := range DNSServers {
		if d.ID == id {
			return d, true
		}
	}
	return DNS{}, false
}

// ValidPreset reports whether id can be stored as the selected preset.
func ValidPreset(id string) bool {
	if id == PresetAuto || id == PresetCustom {
		return true
	}
	if _, ok := FindISP(id); ok {
		return true
	}
	_, ok := FindMethod(id)
	return ok
}

// Resolve turns the selected preset into a method ID. autoMethod is the last
// Auto result (may be empty).
func Resolve(preset, autoMethod string) string {
	if isp, ok := FindISP(preset); ok {
		return isp.Methods[0]
	}
	if _, ok := FindMethod(preset); ok {
		return preset
	}
	if _, ok := FindMethod(autoMethod); ok {
		return autoMethod
	}
	return DefaultMethod
}

// Args builds the full GoodbyeDPI command line.
func Args(methodArgs []string, dnsID, scope string, lists []string) []string {
	out := append([]string{}, methodArgs...)
	if scope == ScopeList {
		for _, l := range lists {
			out = append(out, "--blacklist", l)
		}
	}
	return out
}

var customTok = regexp.MustCompile(`^[A-Za-z0-9.:\-]+$`)

// ParseCustom validates user-supplied GoodbyeDPI arguments. The service runs
// as SYSTEM, so anything that names a file or carries shell syntax is refused;
// DNS and the host list are set from the menu instead.
func ParseCustom(s string) ([]string, error) {
	toks := strings.Fields(s)
	if len(toks) == 0 {
		return nil, fmt.Errorf("empty")
	}
	if len(toks) > 40 {
		return nil, fmt.Errorf("too many arguments")
	}
	for _, t := range toks {
		if !customTok.MatchString(t) || len(t) > 600 {
			return nil, fmt.Errorf("bad argument %q", t)
		}
		if strings.HasPrefix(t, "--dns") || strings.HasPrefix(t, "--blacklist") {
			return nil, fmt.Errorf("DNS and lists are set from their own menu")
		}
	}
	if !strings.HasPrefix(toks[0], "-") {
		return nil, fmt.Errorf("bad argument %q", toks[0])
	}
	return toks, nil
}
