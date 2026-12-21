package muxauth

import (
	"time"

	"github.com/vela-ssoc/ssoc-common-mb/datalayer/model"
)

type sessionDataV1 struct {
	ConnectedAt        time.Time
	BrokerConfigParams model.BrokerConfigParams
	Ident              IdentV1
	Agent              *model.Agent
	DisconnectedAt     time.Time
}
