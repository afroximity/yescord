// Package autotune finds the method that opens the most blocked hosts on the
// current connection without breaking anything else.
package autotune

import (
	"context"
	"fmt"
	"time"

	"github.com/afroximity/yescord/internal/presets"
	"github.com/afroximity/yescord/internal/probe"
)

// Engine starts and stops GoodbyeDPI with a given method.
type Engine interface {
	StartMethod(m presets.Method) error
	Stop() error
}

// Prober runs the reachability test (probe.Run in production).
type Prober func(ctx context.Context) []probe.Result

// Outcome of a run.
type Outcome struct {
	Method   string  // winning method ID, "" if none helped
	NoBlock  bool    // nothing is blocked without the engine
	Score    float64 // score of the winner
	Baseline float64
}

// Run tests the baseline, then each method. progress is called before each
// step with (step, total). The engine is left stopped.
func Run(ctx context.Context, eng Engine, methods []presets.Method, prober Prober, settle time.Duration, progress func(step, total int), logf func(string, ...any)) (Outcome, error) {
	total := len(methods) + 1
	if progress == nil {
		progress = func(int, int) {}
	}
	if logf == nil {
		logf = func(string, ...any) {}
	}
	_ = eng.Stop()
	progress(0, total)
	base := prober(ctx)
	out := Outcome{Baseline: probe.Score(base), Score: probe.Score(base)}
	logf("autotune baseline score=%.1f blocked=%v", out.Baseline, probe.Blocked(base))
	logf("  %s", probe.Detail(base))
	if len(probe.Blocked(base)) == 0 {
		out.NoBlock = true
		return out, nil
	}
	for i, m := range methods {
		if err := ctx.Err(); err != nil {
			_ = eng.Stop()
			return out, err
		}
		progress(i+1, total)
		if err := eng.StartMethod(m); err != nil {
			logf("autotune %s: engine failed: %v", m.ID, err)
			_ = eng.Stop()
			continue
		}
		sleep(ctx, settle)
		rs := prober(ctx)
		_ = eng.Stop()
		sc := probe.Score(rs)
		logf("autotune %s score=%.1f still-blocked=%v", m.ID, sc, probe.Blocked(rs))
		logf("  %s", probe.Detail(rs))
		if sc > out.Score {
			out.Score, out.Method = sc, m.ID
		}
		if probe.Perfect(rs) {
			break // methods are ordered by preference; a clean sweep can't be beaten
		}
	}
	if out.Method == "" {
		return out, fmt.Errorf("no method improved on the baseline")
	}
	return out, nil
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
