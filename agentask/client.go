package agentask

import (
	"context"
	"errors"
	"log/slog"
	"sort"

	"github.com/vela-ssoc/ssoc-broker/muxtunnel/apiclient"
	"github.com/vela-ssoc/ssoc-common-mb/datalayer/model"
	"github.com/vela-ssoc/ssoc-common-mb/datalayer/polydb"
	"github.com/vela-ssoc/ssoc-common-mb/muxproto"
	"go.mongodb.org/mongo-driver/v2/bson"
)

type Client struct {
	cli apiclient.Client
	pdb polydb.Sourcer
	log *slog.Logger
}

func NewClient(cli apiclient.Client, pdb polydb.Sourcer, log *slog.Logger) Client {
	return Client{cli: cli, pdb: pdb, log: log}
}

func (c Client) APIClient() apiclient.Client {
	return c.cli
}

func (c Client) ReloadTask(ctx context.Context, agentID, scriptID bson.ObjectID) error {
	args := []any{"agent_id", agentID, "script_id", scriptID}
	agt, err := c.pdb.MDB().Agent().FindByID(ctx, agentID)
	if err != nil {
		args = append(args, "err", err)
		c.log.Error("探针节点查询出错", args...)
		return err
	}
	if agt.Unload {
		c.log.Warn("探针节点处于静默模式", args...)
		return nil
	}

	script, err := c.pdb.MDB().AgentServiceScript().FindByID(ctx, scriptID)
	if err != nil {
		args = append(args, "err", err)
		c.log.Error("查询脚本信息出错", args...)
		return err
	}
	args = append(args, "script_name", script.Name)

	scope := script.Scope
	if !scope.IsZero() && scope != agentID {
		return errors.New("没有改配置权限")
	}

	diff := &apiclient.AgentTaskDiff{Updates: []*apiclient.AgentTaskChunk{{
		ID:      model.ObjectIDToInt64(script.ID),
		Name:    script.Name,
		Dialect: scope == agentID,
		Hash:    script.Checksum.MD5,
		Chunk:   []byte(script.Content),
	}}}

	host := muxproto.ObjectIDToHost(agentID)
	cli := c.cli.Agent(host).Task()
	status, err := cli.Diff(ctx, diff)
	if err != nil {
		args = append(args, "err", err)
		c.log.Error("推送脚本差异出错", args...)
		return err
	}

	c.saveTaskReport(ctx, agt, status)

	return nil
}

func (c Client) ResyncTasks(ctx context.Context, agentID bson.ObjectID, tires int) error {
	tires = min(max(tires, 1), 10)
	args := []any{"agent_id", agentID}
	agt, err := c.pdb.MDB().Agent().FindByID(ctx, agentID)
	if err != nil {
		args = append(args, "err", err)
		c.log.Error("查询节点出错", args...)
		return err
	}

	var inet string
	if ts := agt.TunnelStat; ts != nil {
		inet = ts.Inet
	}
	args = append(args, "idv1", agt.IDV1, "inet", inet, "unload", agt.Unload)

	scripts, err := c.effectiveScripts(ctx, agt)
	if err != nil {
		args = append(args, "err", err)
		c.log.Error("查询数据库当前节点生效的脚本出错", args...)
		return err
	}

	host := muxproto.ObjectIDToHost(agentID)
	cli := c.cli.Agent(host).Task()
	status, err := cli.Status(ctx) // 先查询当前 agent 的配置运行状态
	if err != nil {
		args = append(args, "err", err)
		c.log.Error("查询当前节点配置运行信息出错", args...)
		return err
	}
	if status == nil {
		status = new(apiclient.AgentTaskStatusOut)
	}

	var synced bool
	for range tires {
		diff := c.diffScripts(agentID, status, scripts)
		if diff.NotModified() {
			c.log.Info("节点脚本已经同步一致", args...)
			synced = true
			break
		}

		nstatus, nerr := cli.Diff(ctx, diff)
		if nerr != nil {
			args = append(args, "err", nerr)
			c.log.Error("推送脚本差异出错", args...)
			break
		}
		if nstatus == nil {
			nstatus = new(apiclient.AgentTaskStatusOut)
		}
		status = nstatus
	}
	if !synced {
		c.log.Warn("多次同步依然未能达成同步", args...)
	}

	c.saveTaskReport(ctx, agt, status)

	return nil
}

func (c Client) effectiveScripts(ctx context.Context, agt *model.Agent) ([]*model.AgentServiceScript, error) {
	if agt.Unload {
		return nil, nil
	}

	mdb := c.pdb.MDB()
	tags := make([]string, 0, len(agt.Tags))
	for _, tag := range agt.Tags {
		tags = append(tags, tag.Name)
	}

	// 1. 该节点标签命中的启用中下发。
	var scriptIDs []bson.ObjectID
	if len(tags) != 0 {
		deps, err := mdb.AgentServiceScriptDeployment().Find(ctx, bson.M{
			"enabled": true,
			"tags":    bson.M{"$in": tags},
		})
		if err != nil {
			return nil, err
		}
		seen := make(map[bson.ObjectID]struct{}, 16)
		for _, dep := range deps {
			for _, id := range dep.Scripts {
				if _, ok := seen[id]; ok {
					continue
				}
				seen[id] = struct{}{}
				scriptIDs = append(scriptIDs, id)
			}
		}
	}

	// 2. 公有脚本（下发命中）+ 绑定到本节点的私有脚本。
	or := []bson.M{{"scope": agt.ID}}
	if len(scriptIDs) != 0 {
		or = append(or, bson.M{"_id": bson.M{"$in": scriptIDs}})
	}
	scripts, err := mdb.AgentServiceScript().Find(ctx, bson.M{"$or": or})
	if err != nil {
		return nil, err
	}

	sort.Slice(scripts, func(i, j int) bool {
		if scripts[i].Name != scripts[j].Name {
			return scripts[i].Name < scripts[j].Name
		}
		return scripts[i].ID.Hex() < scripts[j].ID.Hex()
	})

	return scripts, nil
}

func (c Client) diffScripts(agentID bson.ObjectID, status *apiclient.AgentTaskStatusOut, scripts []*model.AgentServiceScript) *apiclient.AgentTaskDiff {
	hm := status.IDMap()
	removes := make([]int64, 0, 8)
	updates := make([]*apiclient.AgentTaskChunk, 0, len(scripts))

	for _, script := range scripts {
		id := model.ObjectIDToInt64(script.ID)
		rp, ok := hm[id]
		delete(hm, id)

		hash := script.Checksum.MD5
		if ok && rp.Hash == hash {
			continue
		}

		updates = append(updates, &apiclient.AgentTaskChunk{
			ID:      id,
			Name:    script.Name,
			Dialect: script.Scope == agentID,
			Hash:    hash,
			Chunk:   []byte(script.Content),
		})
	}

	for _, rp := range hm {
		if rp.From == model.AgentScriptFromTunnel {
			removes = append(removes, rp.ID)
		}
	}

	return &apiclient.AgentTaskDiff{Removes: removes, Updates: updates}
}

func (c Client) saveTaskReport(ctx context.Context, agt *model.Agent, status *apiclient.AgentTaskStatusOut) {
	if status == nil {
		return
	}

	var inet string
	if ts := agt.TunnelStat; ts != nil {
		inet = ts.Inet
	}

	tbl := c.pdb.RDB().MinionTask
	dao := tbl.WithContext(ctx)
	_, _ = dao.Where(tbl.MinionID.Eq(agt.IDV1)).Delete()

	tasks := status.ToModels(agt.IDV1, inet)
	if len(tasks) != 0 {
		_ = tbl.WithContext(ctx).Create(tasks...)
	}
}
