package muxauth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/vela-ssoc/ssoc-common-mb/datalayer/model"
	"github.com/vela-ssoc/ssoc-common-mb/muxproto"
	velasmux "github.com/vela-ssoc/vela-tunnel/legacy/smux"
	"github.com/vela-ssoc/vela-tunnel/muxconn"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

func (srv *Server) AcceptTCP(w http.ResponseWriter, r *http.Request) error {
	sess := &sessionDataV1{
		ConnectedAt:        time.Now(),
		BrokerConfigParams: srv.mux.Config(),
	}
	node, err := srv.authenticationV1(w, r, sess)
	if err != nil {
		return err
	}

	srv.opts.Event.OnConnected(node)
	err = srv.serveHTTP(node)
	sess.DisconnectedAt = time.Now()
	srv.disconnectedV1(node, sess)
	srv.opts.Event.OnDisconnected(node)

	return err
}

func (srv *Server) authenticationV1(w http.ResponseWriter, r *http.Request, sess *sessionDataV1) (muxproto.Node, error) {
	payload := make([]byte, 100*1024) // 100K 一般是足够存放认证报文了。
	n, err := io.ReadFull(r.Body, payload)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		srv.log.Error("读取认证报文错误", "err", err)
		return nil, err
	}

	hijacker, support := w.(http.Hijacker)
	if !support {
		srv.log.Error("客户端连接不支持 Hijacker")
		return nil, err
	}
	conn, _, err := hijacker.Hijack()
	if err != nil {
		srv.log.Warn("客户端连接 Hijack 出错", "err", err)
		return nil, http.ErrHijacked
	}

	var ident IdentV1
	if err = ident.Decrypt(payload[:n]); err != nil {
		srv.log.Error("认证报文解析错误", "err", err)
		return nil, err
	}
	if err = srv.validateIdentV1(ident); err != nil {
		srv.log.Error("认证报文验证出错", "err", err)
		_ = srv.writeErrorV1(conn, r, http.StatusBadRequest, err)
		return nil, err
	}
	sess.Ident = ident

	// TODO 限流器检查
	agent, err := srv.findOrCreateByInetV1(sess)
	if err != nil {
		_ = srv.writeErrorV1(conn, r, http.StatusBadRequest, err)
		return nil, err
	}
	if agent.Status == model.AgentStatusOnline {
		err = errors.New("节点已经在线了（数据库检查）")
		// _ = srv.writeErrorV1(conn, r, http.StatusConflict, err) 避免再次生成机器码
		_ = srv.writeErrorV1(conn, r, http.StatusForbidden, err)
		srv.log.Error("节点重复上线", "ident", ident, "err", err)
		return nil, err
	} else if agent.Status == model.AgentStatusDeleted {
		err = errors.New("节点已被标记删除")
		_ = srv.writeErrorV1(conn, r, http.StatusForbidden, err)
		srv.log.Error("节点已被标记删除", "ident", ident, "err", err)
		return nil, err
	}
	sess.Agent = agent

	velacfg := velasmux.DefaultConfig()
	if ident.Keepalive {
		velacfg.KeepAliveDisabled = false
		srv.log.Info("此 vela-tunnel 开启了 keepalive", "ident", ident)
	}

	mux, err := muxconn.NewVela(context.Background(), conn, velacfg, true)
	if err != nil {
		_ = srv.writeErrorV1(conn, r, http.StatusBadRequest, err)
		srv.log.Error("升级到多路通道出错", "ident", ident, "err", err)
		return nil, err
	}

	info := muxproto.NodeInfo{
		ID:      agent.ID,
		IDV1:    agent.IDV1,
		Inet:    ident.Inet,
		GOOS:    ident.GOOS,
		GOARCH:  ident.Arch,
		Version: ident.Semver,
	}
	host := agent.ID.Hex()
	node := srv.hub.Put(host, mux, info)
	if node == nil {
		err = errors.New("节点已经在线了（连接池检查）")
		_ = srv.writeErrorV1(conn, r, http.StatusBadRequest, err)
		srv.log.Error("节点重复上线", "ident", ident, "err", err)
		return nil, err
	}

	// 修改数据库中的上线状态
	if err = srv.updateOnlineV1(sess); err != nil {
		srv.hub.Del(host)
		_ = srv.writeErrorV1(conn, r, http.StatusBadRequest, err)
		return nil, err
	}

	// 回写成功报文
	iss := IssueV1{ID: agent.IDV1}
	err = srv.writeSuccessV1(conn, r, iss)
	if err == nil {
		// 刷新标签状态
		_ = srv.updateTagsV1(agent, ident)

		srv.log.Info("节点上线验证成功", "ident", ident)
		return node, nil
	}

	// 撤回下线状态
	if ret, err1 := srv.rollbackOfflineV1(agent.ID); err1 != nil {
		srv.log.Error("回滚节点上线状态出错", "ident", ident, "err", err)
	} else if ret == 0 {
		srv.log.Error("回滚节点上线状态异常（无任何修改）", "ident", ident)
	}
	srv.hub.Del(host) // 连接池回滚

	return nil, err
}

func (srv *Server) findOrCreateByInetV1(sess *sessionDataV1) (*model.Agent, error) {
	ctx, cancel := srv.perContext()
	defer cancel()

	ident, now := sess.Ident, sess.ConnectedAt
	inet, machineID := ident.Inet, ident.MachineID
	coll := srv.pdb.MDB().Agent()

	filter := bson.M{"machine_id": machineID}
	if machineID == "" {
		// 低版本探针没有机器码，退化为按出口 IP 匹配。
		filter = bson.M{"machine_id": "", "tunnel_stat.inet": inet}
	}

	dat, err := coll.FindOne(ctx, filter)
	if err == nil {
		return dat, nil
	} else if !errors.Is(err, mongo.ErrNoDocuments) {
		srv.log.Error("查询探针节点错误", "ident", ident, "err", err)
		return nil, err
	}

	oid := bson.NewObjectID()
	doc := &model.Agent{
		ID:          oid,
		IDV1:        model.ObjectIDToInt64(oid),
		MachineID:   machineID,
		Status:      model.AgentStatusOffline,
		Unload:      ident.Unload,
		TunnelStat:  &model.TunnelStat{Inet: inet},
		HeartbeatAt: now,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if _, err = coll.InsertOne(ctx, doc); err != nil {
		srv.log.Error("数据库新建探针节点错误", "ident", ident, "err", err)
		return nil, err
	}
	srv.log.Info("添加注册了新的探针节点", "ident", ident)

	return doc, nil
}

func (srv *Server) updateOnlineV1(sess *sessionDataV1) error {
	ctx, cancel := srv.perContext()
	defer cancel()

	agent, ident := sess.Agent, sess.Ident
	bcfg := sess.BrokerConfigParams
	now := time.Now()

	update := bson.M{"$set": bson.M{
		"status":                   model.AgentStatusOnline,
		"tunnel_stat.inet":         ident.Inet,
		"tunnel_stat.connected_at": sess.ConnectedAt,
		"execute_stat": model.ExecuteStat{
			GOOS:       ident.GOOS,
			GOARCH:     ident.Arch,
			Version:    ident.Semver,
			Unstable:   ident.Unstable,
			Customized: ident.Customized,
			PID:        ident.PID,
			Args:       ident.Args,
			Hostname:   ident.Hostname,
			Workdir:    ident.Workdir,
			Executable: ident.Executable,
		},
		"broker": &model.BrokerEndpoint{
			ID:    bcfg.ID,
			IDV1:  bcfg.IDV1,
			Ident: bcfg.Ident,
			Name:  bcfg.Name,
		},
		"heartbeat_at": now,
		"updated_at":   now,
	}}

	coll := srv.pdb.MDB().Agent()
	res, err := coll.UpdateOne(ctx,
		bson.M{"_id": agent.ID, "status": model.AgentStatusOffline}, update)
	if err != nil {
		srv.log.Error("修改节点上线失败", "ident", ident, "err", err)
		return err
	} else if res.MatchedCount == 0 {
		err = errors.New("修改节点上线失败（没有匹配到离线节点）")
		srv.log.Error("修改节点上线失败", "ident", ident, "err", err)
		return err
	}

	return nil
}

func (srv *Server) updateTagsV1(agent *model.Agent, ident IdentV1) error {
	ctx, cancel := srv.perContext()
	defer cancel()

	names := []string{ident.Inet, ident.GOOS, ident.Arch}
	tags := rebuildBuiltinTags(agent.Tags, names)

	coll := srv.pdb.MDB().Agent()
	_, err := coll.UpdateByID(ctx, agent.ID, bson.M{"$set": bson.M{"tags": tags}})

	return err
}

// rebuildBuiltinTags 保留人工标签与程序上报标签，并用 names 重建内置标签。
func rebuildBuiltinTags(tags model.AgentTags, names []string) model.AgentTags {
	ret := make(model.AgentTags, 0, len(tags)+len(names))
	seen := make(map[string]struct{}, len(names))

	for _, tag := range tags {
		if tag.Type == model.AgentTagBuiltin {
			continue
		}
		ret = append(ret, tag)
	}

	for _, name := range names {
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		ret = append(ret, model.AgentTag{Type: model.AgentTagBuiltin, Name: name})
	}

	return ret
}

func (srv *Server) disconnectedV1(node muxproto.Node, sess *sessionDataV1) {
	host, mux, ident := node.Host(), node.MUX(), sess.Ident
	defer func() {
		_ = mux.Close()
		srv.hub.Del(host)
	}()

	srv.log.Info("探针节点下线了", "ident", ident)

	ctx, cancel := srv.perContext()
	defer cancel()

	agent := sess.Agent
	coll := srv.pdb.MDB().Agent()
	res, err := coll.UpdateOne(ctx,
		bson.M{"_id": agent.ID, "status": model.AgentStatusOnline},
		bson.M{"$set": bson.M{
			"status":        model.AgentStatusOffline,
			"disconnect_at": sess.DisconnectedAt,
			"updated_at":    sess.DisconnectedAt,
		}},
	)
	if err != nil {
		srv.log.Info("修改节点下线状态出错", "ident", ident, "err", err)
	} else if res.MatchedCount == 0 {
		srv.log.Info("修改节点下线状态出错（没有匹配到在线节点）", "ident", ident)
	}

	{
		connAt, disconnAt := sess.ConnectedAt, sess.DisconnectedAt
		sec := int64(disconnAt.Sub(connAt).Seconds())
		bcfg := sess.BrokerConfigParams

		library, module := mux.Library()
		cumulative, _ := mux.NumStreams()
		tx, rx := mux.Traffic() // RX/TX 互换

		his := &model.AgentConnectHistory{
			TargetID:   agent.ID,
			TargetIDV1: agent.IDV1,
			ExecuteStat: model.ExecuteStat{
				GOOS:       ident.GOOS,
				GOARCH:     ident.Arch,
				Version:    ident.Semver,
				Unstable:   ident.Unstable,
				Customized: ident.Customized,
				PID:        ident.PID,
				Args:       ident.Args,
				Hostname:   ident.Hostname,
				Workdir:    ident.Workdir,
				Executable: ident.Executable,
			},
			TunnelStat: model.TunnelStat{
				Library:       library,
				Module:        module,
				Inet:          ident.Inet,
				ConnectedAt:   connAt,
				Cumulative:    cumulative,
				LocalAddr:     mux.RemoteAddr().String(),
				RemoteAddr:    mux.Addr().String(),
				ReceiveBytes:  rx,
				TransmitBytes: tx,
			},
			Broker: model.BrokerEndpoint{
				ID:    bcfg.ID,
				IDV1:  bcfg.IDV1,
				Ident: bcfg.Ident,
				Name:  bcfg.Name,
			},
			Seconds:        sec,
			DisconnectedAt: disconnAt,
		}

		ctx1, cancel1 := srv.perContext()
		defer cancel1()

		_, _ = srv.pdb.MDB().AgentConnectHistory().InsertOne(ctx1, his)
	}
}

func (srv *Server) rollbackOfflineV1(id bson.ObjectID) (int64, error) {
	ctx, cancel := srv.perContext()
	defer cancel()

	coll := srv.pdb.MDB().Agent()
	res, err := coll.UpdateOne(ctx,
		bson.M{"_id": id, "status": model.AgentStatusOnline},
		bson.M{"$set": bson.M{
			"status":     model.AgentStatusOffline,
			"updated_at": time.Now(),
		}},
	)
	if err != nil {
		return 0, err
	}

	return res.MatchedCount, nil
}

func (srv *Server) validateIdentV1(ident IdentV1) error {
	if mid := ident.MachineID; mid == "" {
		// v4 及以上版本必须含有机器码
		majors, _ := strings.CutSuffix(ident.Semver, ".")
		if major, _ := strconv.Atoi(majors); major >= 4 {
			srv.log.Warn("高版本探针程序必须携带机器码", "ident", ident)
			return fmt.Errorf("此版本 %s 必须携带机器码", majors)
		}
	}

	if fn := srv.opts.Validate; fn != nil {
		return fn(ident)
	}

	return nil
}

func (srv *Server) perContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), srv.perTimeout())
}

func (srv *Server) perTimeout() time.Duration {
	if d := srv.opts.PerTimeout; d > 0 {
		return d
	}

	return 30 * time.Second
}

func (srv *Server) serveHTTP(node muxproto.Node) error {
	h := srv.next
	if h == nil {
		h = http.NotFoundHandler()
	}
	hs := &http.Server{
		Handler: h,
		BaseContext: func(net.Listener) context.Context {
			return muxproto.WithContext(context.Background(), node)
		},
	}

	mux := node.MUX()
	//goland:noinspection GoUnhandledErrorResult
	defer mux.Close()

	return hs.Serve(mux)
}

// writeErrorV1 旧版 agent 上线失败响应消息。
//
//goland:noinspection GoUnhandledErrorResult
func (srv *Server) writeErrorV1(conn net.Conn, r *http.Request, status int, err error) error {
	defer conn.Close()

	body := new(bytes.Buffer)
	auth := &muxproto.AuthError{Code: status, Text: err.Error()}
	if err = json.NewEncoder(body).Encode(auth); err != nil {
		return err
	}

	return srv.writeBodyV1(conn, r, status, body)
}

//goland:noinspection GoUnhandledErrorResult
func (srv *Server) writeBodyV1(conn net.Conn, r *http.Request, status int, body *bytes.Buffer) error {
	res := &http.Response{
		Status:        http.StatusText(status),
		StatusCode:    status,
		Proto:         r.Proto,
		ProtoMajor:    r.ProtoMajor,
		ProtoMinor:    r.ProtoMinor,
		Request:       r,
		Body:          io.NopCloser(body),
		ContentLength: int64(body.Len()),
	}

	d := srv.perTimeout()
	conn.SetWriteDeadline(time.Now().Add(d))
	err := res.Write(conn)
	conn.SetWriteDeadline(time.Time{}) // 设置 deadline 后一定要清除。

	return err
}

func (srv *Server) writeSuccessV1(conn net.Conn, r *http.Request, iss IssueV1) error {
	enc, err := iss.Encrypt()
	if err != nil {
		return err
	}

	return srv.writeBodyV1(conn, r, http.StatusAccepted, bytes.NewBuffer(enc))
}
