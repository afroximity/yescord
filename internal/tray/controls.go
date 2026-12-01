package tray

import (
	"github.com/afroximity/yescord/internal/ipc"
	"github.com/afroximity/yescord/internal/presets"
)

type controlGroups struct{ DPI, DNS bool }

func enabledControls(st ipc.Status, have bool) controlGroups {
	return controlGroups{
		DPI: have && st.Enabled && !st.Tuning,
		DNS: have && st.DNS != presets.DNSOff && !st.Tuning,
	}
}
