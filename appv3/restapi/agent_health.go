package restapi

import (
	"github.com/vela-ssoc/ssoc-broker/appv3/service"
	"github.com/vela-ssoc/ssoc-broker/appv3/shipx"
	"github.com/vela-ssoc/ssoc-common-mb/muxproto"
	"github.com/xgfone/ship/v5"
)

type AgentHealth struct {
	svc *service.AgentHealth
}

func NewAgentHealth(svc *service.AgentHealth) *AgentHealth {
	return &AgentHealth{svc: svc}
}

func (ah *AgentHealth) RegisterHTTP(g shipx.RouteGroup) error {
	g.AgentV1.Group.Route("/minion/ping").POST(ah.ping)

	return nil
}

func (ah *AgentHealth) ping(c *ship.Context) error {
	ctx := c.Request().Context()
	node := muxproto.FromContext(ctx)

	return ah.svc.Ping(ctx, node)
}
