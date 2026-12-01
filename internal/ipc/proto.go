// Package ipc is the protocol between the tray (user) and the service
// (SYSTEM): one JSON request and one JSON response per pipe connection.
package ipc

// Commands.
const (
	CmdStatus        = "status"
	CmdEnable        = "enable"
	CmdDisable       = "disable"
	CmdRestart       = "restart"
	CmdSuspend       = "suspend" // tray exit: stop until the tray comes back or reboot
	CmdResume        = "resume"  // tray start
	CmdSetPreset     = "set_preset"
	CmdSetDNS        = "set_dns"
	CmdSetDNSEnabled = "set_dns_enabled"
	CmdSetStartup    = "set_startup"
	CmdSetScope      = "set_scope"
	CmdSetAutoUpdate = "set_auto_update" // value: "1" | "0"
	CmdAutotune      = "autotune"
	CmdUpdateCheck   = "update_check"
	CmdUpdateInstall = "update_install"
)

type Request struct {
	Cmd   string `json:"cmd"`
	Value string `json:"value,omitempty"`
}

// Tune results.
const (
	TuneOK      = "ok"
	TuneNoBlock = "noblock"
	TuneFailed  = "failed"
)

// Status is the full service state; every response carries it.
type Status struct {
	Version      string `json:"version"`
	Enabled      bool   `json:"enabled"`
	Running      bool   `json:"running"`
	Preset       string `json:"preset"`
	Method       string `json:"method"`
	DNS          string `json:"dns"`
	DNSRunning   bool   `json:"dns_running"`
	DNSError     string `json:"dns_error,omitempty"`
	Scope        string `json:"scope"`
	HasCustom    bool   `json:"has_custom"`
	AutoUpdate   bool   `json:"auto_update"`
	StartAtLogin bool   `json:"start_at_login"`

	Tuning     bool   `json:"tuning"`
	TuneSeq    int    `json:"tune_seq"` // bumped when a run finishes
	TuneResult string `json:"tune_result"`

	UpdateVersion string `json:"update_version"` // newer version available
	Updating      bool   `json:"updating"`
	UpdateError   string `json:"update_error"`
}

type Response struct {
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
	Status Status `json:"status"`
}
