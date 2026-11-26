package lifestage

import (
	"context"
	"log/slog"

	"github.com/vela-ssoc/ssoc-broker/muxtunnel/brokclient"
	modelv1 "github.com/vela-ssoc/ssoc-common-mb/dal/model"
	"github.com/vela-ssoc/ssoc-common-mb/datalayer/polydb"
	"github.com/vela-ssoc/ssoc-common-mb/lifecycle"
)

func NewAgentStatus(mux brokclient.Muxer, pdb polydb.Sourcer, log *slog.Logger) lifecycle.Stage {
	bs := &agentStatus{mux: mux, pdb: pdb, log: log}
	return lifecycle.Stage{
		Name:    "探针节点状态标记下线",
		OnStart: bs.updateAllOffline,
		OnClose: bs.updateAllOffline,
	}
}

type agentStatus struct {
	mux brokclient.Muxer
	pdb polydb.Sourcer
	log *slog.Logger
}

func (as *agentStatus) updateAllOffline(ctx context.Context) error {
	cfg := as.mux.Config()

	rdb := as.pdb.RDB()
	tbl := rdb.Minion
	dao := tbl.WithContext(ctx)

	slug, online, offline := cfg.Slug, uint8(modelv1.MSOnline), uint8(modelv1.MSOffline)
	_, err := dao.Where(tbl.BrokerSlug.Eq(slug), tbl.Status.Eq(online)).
		UpdateColumnSimple(tbl.Status.Value(offline))

	return err
}
