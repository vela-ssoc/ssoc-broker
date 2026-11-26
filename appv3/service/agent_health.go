package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/vela-ssoc/ssoc-common-mb/datalayer/polydb"
	"github.com/vela-ssoc/ssoc-common-mb/muxproto"
)

type AgentHealth struct {
	pdb polydb.Sourcer
	log *slog.Logger
}

func NewAgentHealth(pdb polydb.Sourcer, log *slog.Logger) *AgentHealth {
	return &AgentHealth{pdb: pdb, log: log}
}

func (ah *AgentHealth) Ping(ctx context.Context, node muxproto.Node) error {
	now, inf := time.Now(), node.Info()
	ah.log.Debug("探针节点发来了心跳", "info", inf)
	tbl := ah.pdb.RDB().Minion
	dao := tbl.WithContext(ctx)
	_, err := dao.Where(tbl.ID.Eq(inf.IDV1)).
		UpdateSimple(tbl.HeartbeatAt.Value(now))

	return err
}
