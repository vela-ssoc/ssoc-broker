package service

import (
	"context"
	"log/slog"

	"github.com/vela-ssoc/ssoc-common-mb/datalayer/model"
	"github.com/vela-ssoc/ssoc-common-mb/datalayer/polydb"
	"github.com/vela-ssoc/ssoc-common-mb/muxproto"
	"github.com/vela-ssoc/vela-tunnel/muxconn"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type AgentStream struct {
	pdb polydb.Sourcer
	hub muxproto.Huber
	log *slog.Logger
}

func NewAgentStream(pdb polydb.Sourcer, hub muxproto.Huber, log *slog.Logger) *AgentStream {
	return &AgentStream{pdb: pdb, hub: hub, log: log}
}

func (bs *AgentStream) Substreams(id bson.ObjectID) ([]muxconn.Streamer, bool) {
	host := muxproto.ObjectIDToHost(id)
	node := bs.hub.Get(host)
	if node == nil {
		return nil, false
	}

	mux := node.MUX()
	streams := mux.Streams()

	return streams, true
}

func (bs *AgentStream) Close(ctx context.Context, id bson.ObjectID) error {
	host := muxproto.ObjectIDToHost(id)
	if node := bs.hub.Get(host); node != nil {
		mux := node.MUX()
		_ = mux.Close()
		return nil
	}

	// 连接池中不存在，检查是否数据库状态是否在线，如果在线说明异常退出，
	// 中心端没有来得及标记为下线，状态数据不一致要进行纠错。
	db := bs.pdb.MDB()
	coll := db.Agent()

	filter := bson.M{"_id": id, "status": model.AgentStatusOnline}
	update := bson.M{"$set": bson.M{"status": model.AgentStatusOffline}}
	_, err := coll.UpdateOne(ctx, filter, update)

	return err
}
