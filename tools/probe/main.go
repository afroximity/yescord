// probe prints the reachability table the Auto preset works from.
package main

import (
	"context"
	"fmt"

	"github.com/afroximity/yescord/internal/probe"
)

func main() {
	rs := probe.Run(context.Background(), probe.Targets, 2)
	for _, r := range rs {
		kind := "blocked?"
		if r.Control {
			kind = "control"
		}
		fmt.Printf("%-26s %-8s %d/%d  %s\n", r.Host, kind, r.Pass, r.Total, r.Err)
	}
	fmt.Printf("score=%.1f blocked=%v\n", probe.Score(rs), probe.Blocked(rs))
}
