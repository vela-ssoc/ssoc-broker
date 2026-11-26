package service

import (
	"context"
	"log/slog"
	"math"

	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcap"
)

type BPF struct {
	log *slog.Logger
}

func NewBPF(log *slog.Logger) *BPF {
	return &BPF{log: log}
}

func (b *BPF) Compile(_ context.Context, expr string) ([]pcap.BPFInstruction, error) {
	link, length := layers.LinkTypeEthernet, math.MaxUint16
	args := []any{"expr", expr, "link_type", link}
	fts, err := pcap.CompileBPFFilter(link, length, expr)
	if err != nil {
		args = append(args, "err", err)
		b.log.Error("编译 BPF 出错", args...)
		return nil, err
	}

	args = append(args, "instructions", fts)
	b.log.Debug("编译 BPF 成功", args...)

	return fts, nil
}
