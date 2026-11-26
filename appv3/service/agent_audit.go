package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"time"

	"github.com/vela-ssoc/ssoc-broker/appv3/request"
	modelv1 "github.com/vela-ssoc/ssoc-common-mb/dal/model"
	"github.com/vela-ssoc/ssoc-common-mb/datalayer/polydb"
	"github.com/vela-ssoc/ssoc-common-mb/muxproto"
)

type AgentAudit struct {
	pdb polydb.Sourcer
	log *slog.Logger
}

func NewAgentAudit(pdb polydb.Sourcer, log *slog.Logger) *AgentAudit {
	return &AgentAudit{pdb: pdb, log: log}
}

func (aa *AgentAudit) Event(ctx context.Context, node muxproto.Node, param request.AgentAuditEvent) error {
	now := time.Now()
	inf := node.Info()
	buf := make([]byte, 10)
	_, _ = rand.Read(buf)

	dat := &modelv1.Event{
		MinionID:  inf.IDV1,
		Inet:      inf.Inet,
		Subject:   param.Subject,
		FromCode:  param.FromCode,
		Typeof:    param.Typeof,
		Msg:       param.Msg,
		Level:     param.DBLevel(),
		SendAlert: param.Alert,             // 是否发送告警
		Secret:    hex.EncodeToString(buf), // 主要目的是防止通过数据 ID 遍历告警
		Metadata:  param.Metadata,
		OccurAt:   param.Time,
		CreatedAt: now,
	}
	if dat.OccurAt.IsZero() {
		dat.OccurAt = now
	}
	tbl := aa.pdb.RDB().Event
	dao := tbl.WithContext(ctx)

	args := []any{"info", inf, "event", param}
	if err := dao.Create(dat); err != nil {
		args = append(args, "err", err)
		aa.log.Error("节点上报事件保存失败", args...)
		return err
	}
	aa.log.Debug("节点上报事件保存成功", args...)
	if !dat.SendAlert {
		return nil
	}
	// TODO 发送告警

	return nil
}

func (aa *AgentAudit) Risk(ctx context.Context, node muxproto.Node, param request.AgentAuditRisk) error {
	aa.log.Warn("TODO")
	return nil
}
