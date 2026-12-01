package autotune

import (
	"context"
	"errors"
	"testing"

	"github.com/afroximity/yescord/internal/presets"
	"github.com/afroximity/yescord/internal/probe"
)

type fakeEngine struct {
	cur     string
	fail    map[string]bool
	started []string
}

func (f *fakeEngine) StartMethod(m presets.Method) error {
	f.started = append(f.started, m.ID)
	if f.fail[m.ID] {
		return errors.New("boom")
	}
	f.cur = m.ID
	return nil
}
func (f *fakeEngine) Stop() error { f.cur = ""; return nil }

// world: per method, which of the hosts pass (blocked1, blocked2, control).
func prober(f *fakeEngine, world map[string][3]bool) Prober {
	return func(context.Context) []probe.Result {
		w := world[f.cur]
		mk := func(h string, c, ok bool) probe.Result {
			r := probe.Result{Target: probe.Target{Host: h, Control: c}, Total: 4}
			if ok {
				r.Pass = 4
			}
			return r
		}
		return []probe.Result{mk("b1", false, w[0]), mk("b2", false, w[1]), mk("ctl", true, w[2])}
	}
}

var ms = []presets.Method{{ID: "a"}, {ID: "b"}, {ID: "c"}, {ID: "d"}}

func TestPicksBestAndStopsOnPerfect(t *testing.T) {
	f := &fakeEngine{fail: map[string]bool{"a": true}}
	world := map[string][3]bool{
		"":  {false, false, true},
		"b": {true, false, true},
		"c": {true, true, true},
		"d": {true, true, true},
	}
	out, err := Run(context.Background(), f, ms, prober(f, world), 0, nil, nil)
	if err != nil || out.Method != "c" || out.NoBlock {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if len(f.started) != 3 {
		t.Fatalf("should stop after the perfect method, started %v", f.started)
	}
	if f.cur != "" {
		t.Fatal("engine left running")
	}
}

func TestMethodThatBreaksControlLoses(t *testing.T) {
	f := &fakeEngine{}
	world := map[string][3]bool{
		"":  {false, false, true},
		"a": {true, true, false}, // opens everything, breaks the control host
		"b": {true, false, true},
		"c": {false, false, true},
		"d": {false, false, true},
	}
	out, err := Run(context.Background(), f, ms, prober(f, world), 0, nil, nil)
	if err != nil || out.Method != "b" {
		t.Fatalf("out=%+v err=%v", out, err)
	}
}

func TestNoBlockAndNoHelp(t *testing.T) {
	f := &fakeEngine{}
	out, err := Run(context.Background(), f, ms, prober(f, map[string][3]bool{"": {true, true, true}}), 0, nil, nil)
	if err != nil || !out.NoBlock || len(f.started) != 0 {
		t.Fatalf("out=%+v err=%v started=%v", out, err, f.started)
	}
	f = &fakeEngine{}
	out, err = Run(context.Background(), f, ms, prober(f, map[string][3]bool{"": {false, false, true}, "a": {false, false, true}, "b": {false, false, true}, "c": {false, false, true}, "d": {false, false, true}}), 0, nil, nil)
	if err == nil || out.Method != "" {
		t.Fatalf("expected failure, out=%+v", out)
	}
}
