package netway

import (
	"encoding/json"
	"os"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// note says which way last held with a setting.
type note struct {
	Setting string `json:"setting"` // its mark, never the setting itself
	Way     Way    `json:"way"`
}

// remembered is called when the setting is new to this Agent. It is "" without
// a note, and a note about another setting is of no more use.
func (r *Router) remembered(mark string) Way {
	if r.File == nil {
		return ""
	}
	raw, err := os.ReadFile(r.File())
	if err != nil {
		return ""
	}
	var last note
	if json.Unmarshal(raw, &last) == nil && mark != "" && last.Setting == mark && (last.Way == Direct || last.Way == System) {
		return last.Way
	}
	_ = os.Remove(r.File())
	return ""
}

func (r *Router) remember(way Way, mark string) {
	if r.File == nil {
		return
	}
	if raw, err := json.Marshal(note{mark, way}); err == nil {
		_ = config.DurableWrite(r.File(), append(raw, '\n'), 0o600)
	}
}
