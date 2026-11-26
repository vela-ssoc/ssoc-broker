package request

import (
	"time"

	modelv1 "github.com/vela-ssoc/ssoc-common-mb/dal/model"
)

type AgentAuditEvent struct {
	Time     time.Time      `json:"time"`
	Subject  string         `json:"subject"   validate:"required"`
	FromCode string         `json:"from_code"`
	Typeof   string         `json:"typeof"`
	Msg      string         `json:"msg"`
	Alert    bool           `json:"alert"`
	Level    string         `json:"level"     validate:"required"`
	Metadata map[string]any `json:"metadata"`
}

func (e AgentAuditEvent) DBLevel() modelv1.EventLevel {
	switch e.Level {
	case "紧急":
		return modelv1.ELvlCritical
	case "重要":
		return modelv1.ELvlMajor
	case "次要":
		return modelv1.ELvlMinor
	default:
		return modelv1.ELvlNote
	}
}

type AgentAuditRisk struct {
}
