package lifestage

import (
	"context"
	"log/slog"

	"github.com/vela-ssoc/ssoc-broker/muxtunnel/brokclient"
	"github.com/vela-ssoc/ssoc-common-mb/datalayer/model"
	"github.com/vela-ssoc/ssoc-common-mb/datalayer/polydb"
	"github.com/vela-ssoc/ssoc-common-mb/lifecycle"
	"go.mongodb.org/mongo-driver/v2/bson"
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

	db := as.pdb.MDB()
	coll := db.Agent()
	filter := bson.M{"broker.ident": cfg.Ident, "status": model.AgentStatusOnline}
	update := bson.M{"$set": bson.M{"status": model.AgentStatusOffline}}
	_, err := coll.UpdateMany(ctx, filter, update)

	return err
}
