package presets

import (
	"encoding/hex"
	"strings"
	"testing"
)

func TestDataIsConsistent(t *testing.T) {
	seen := map[string]bool{}
	for _, m := range Methods {
		if seen[m.ID] {
			t.Fatalf("duplicate id %s", m.ID)
		}
		seen[m.ID] = true
		if _, err := ParseCustom(strings.Join(m.Args, " ")); err != nil {
			t.Fatalf("method %s does not pass the custom validator: %v", m.ID, err)
		}
	}
	for _, i := range ISPs {
		if seen[i.ID] {
			t.Fatalf("isp id %s collides", i.ID)
		}
		seen[i.ID] = true
		for _, m := range i.Methods {
			if _, ok := FindMethod(m); !ok {
				t.Fatalf("isp %s references unknown method %s", i.ID, m)
			}
		}
	}
	if _, ok := FindMethod(DefaultMethod); !ok {
		t.Fatal("default method missing")
	}
	if _, ok := FindDNS(DefaultDNS); !ok {
		t.Fatal("default dns missing")
	}
	if _, err := hex.DecodeString(fakeHello); err != nil {
		t.Fatal(err)
	}
}

func TestResolve(t *testing.T) {
	cases := []struct{ preset, auto, want string }{
		{"superonline", "", "mode5"},
		{"mode9", "ttl3", "mode9"},
		{"auto", "ttl3", "ttl3"},
		{"auto", "", DefaultMethod},
		{"auto", "gone", DefaultMethod},
		{"nonsense", "", DefaultMethod},
	}
	for _, c := range cases {
		if got := Resolve(c.preset, c.auto); got != c.want {
			t.Errorf("Resolve(%q,%q)=%q want %q", c.preset, c.auto, got, c.want)
		}
	}
}

func TestArgs(t *testing.T) {
	m, _ := FindMethod("ttl5")
	got := strings.Join(Args(m.Args, "yandex", ScopeAll, []string{"x.txt"}), " ")
	want := "-5 --set-ttl 5 --dns-addr 77.88.8.8 --dns-port 1253 --dnsv6-addr 2a02:6b8::feed:0ff --dnsv6-port 1253"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	got = strings.Join(Args([]string{"-9"}, DNSOff, ScopeList, []string{`C:\a b\l.txt`, "u.txt"}), "|")
	if got != `-9|--blacklist|C:\a b\l.txt|--blacklist|u.txt` {
		t.Fatalf("got %s", got)
	}
}

func TestParseCustom(t *testing.T) {
	for _, ok := range []string{"-5", "-9 --set-ttl 4 --max-payload 1200", "--dns-addr 2a02:6b8::feed:0ff -q"} {
		if _, err := ParseCustom(ok); err != nil {
			t.Errorf("%q rejected: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "   ", `--blacklist C:\x.txt`, "--blacklist=x", "-5 & calc", `-5 "x"`, "-5 ..\\x", "calc.exe", "-5 a/b", "-5 %TEMP%"} {
		if _, err := ParseCustom(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}
