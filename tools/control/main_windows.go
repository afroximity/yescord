package main

import (
	"encoding/json"
	"fmt"
	"github.com/afroximity/yescord/internal/ipc"
	"os"
	"time"
)

func main() {
	if len(os.Args) < 2 {
		os.Exit(2)
	}
	r := ipc.Request{Cmd: os.Args[1]}
	if len(os.Args) > 2 {
		r.Value = os.Args[2]
	}
	resp, err := ipc.Call(r, 120*time.Second)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	b, _ := json.Marshal(resp)
	fmt.Println(string(b))
	if !resp.OK {
		os.Exit(1)
	}
}
