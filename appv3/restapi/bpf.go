package restapi

import (
	"net/http"

	"github.com/vela-ssoc/ssoc-broker/appv3/request"
	"github.com/vela-ssoc/ssoc-broker/appv3/response"
	"github.com/vela-ssoc/ssoc-broker/appv3/service"
	"github.com/vela-ssoc/ssoc-broker/appv3/shipx"
	"github.com/xgfone/ship/v5"
)

type BPF struct {
	svc *service.BPF
}

func NewBPF(svc *service.BPF) *BPF {
	return &BPF{svc: svc}
}

func (b *BPF) RegisterHTTP(g shipx.RouteGroup) error {
	g.AgentV1.Group.Route("/broker/bpf/compile").POST(b.compile)

	return nil
}

func (b *BPF) compile(c *ship.Context) error {
	param := new(request.BPFCompile)
	if err := c.Bind(param); err != nil {
		return err
	}

	ctx := c.Request().Context()
	dat, err := b.svc.Compile(ctx, param.Expr)
	if err != nil {
		return err
	}
	ret := response.NewData(dat)

	return c.JSON(http.StatusOK, ret)
}
