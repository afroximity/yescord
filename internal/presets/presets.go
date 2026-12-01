// Package presets is the data behind the tray's Preset / DNS / Scope menus:
// GoodbyeDPI methods, the ISP -> method mapping and the DNS redirect targets.
package presets

import (
	"fmt"
	"regexp"
	"strconv"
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
	{ID: "ttl5", Args: []string{"-5", "--set-ttl", "5"}},
	{ID: "mode5", Args: []string{"-5"}},
	{ID: "mode9", Args: []string{"-9"}},
	{ID: "ttl3", Args: []string{"--set-ttl", "3"}},
	{ID: "fake", Args: []string{"-9", "--fake-gen", "5", "--fake-from-hex", fakeHello}},
	{ID: "mode7", Args: []string{"-7"}},
	{ID: "mode6", Args: []string{"-6"}},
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
var ISPs = []ISP{
	{ID: "tt", Name: "Türk Telekom", Methods: []string{"ttl5", "mode5", "mode9", "ttl3"}},
	{ID: "superonline", Name: "Turkcell Superonline", Methods: []string{"mode5", "ttl3", "mode9", "ttl5"}},
	{ID: "vodafone", Name: "Vodafone", Methods: []string{"ttl5", "mode5", "mode9", "ttl3"}},
	{ID: "turknet", Name: "TurkNet", Methods: []string{"ttl5", "mode5", "mode9", "ttl3"}},
	{ID: "kablonet", Name: "Türksat Kablonet", Methods: []string{"ttl5", "mode5", "mode9", "ttl3"}},
}

// DNS is a resolver GoodbyeDPI redirects plain DNS to. Non-standard ports
// dodge ISPs that hijack port 53.
type DNS struct {
	ID   string
	Name string
	V4   string
	V6   string
	Port int
}

const DNSOff = "off"

var DNSServers = []DNS{
	{ID: "yandex", Name: "Yandex (77.88.8.8:1253)", V4: "77.88.8.8", V6: "2a02:6b8::feed:0ff", Port: 1253},
	{ID: "quad9", Name: "Quad9 (9.9.9.9:9953)", V4: "9.9.9.9", V6: "2620:fe::fe", Port: 9953},
	{ID: "adguard", Name: "AdGuard (94.140.14.140:5353)", V4: "94.140.14.140", V6: "2a10:50c0::1:ff", Port: 5353},
	{ID: "opendns", Name: "OpenDNS (208.67.222.222:5353)", V4: "208.67.222.222", V6: "2620:119:35::35", Port: 5353},
	{ID: "cloudflare", Name: "Cloudflare (1.1.1.1:53)", V4: "1.1.1.1", V6: "2606:4700:4700::1111", Port: 53},
}

const (
	ScopeAll  = "all"
	ScopeList = "list"

	PresetAuto   = "auto"
	PresetCustom = "custom"

	DefaultMethod = "ttl5"
	DefaultDNS    = "yandex"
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
	if d, ok := FindDNS(dnsID); ok {
		p := strconv.Itoa(d.Port)
		out = append(out, "--dns-addr", d.V4, "--dns-port", p, "--dnsv6-addr", d.V6, "--dnsv6-port", p)
	}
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
		if strings.HasPrefix(t, "--blacklist") {
			return nil, fmt.Errorf("--blacklist is set from the menu")
		}
	}
	if !strings.HasPrefix(toks[0], "-") {
		return nil, fmt.Errorf("bad argument %q", toks[0])
	}
	return toks, nil
}
