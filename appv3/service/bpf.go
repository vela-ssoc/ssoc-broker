package service

import (
	"context"
	"log/slog"

	"github.com/pgaskin/go-pcapfilter"
)

type BPF struct {
	log *slog.Logger
}

func NewBPF(log *slog.Logger) *BPF {
	return &BPF{log: log}
}

func (b *BPF) Compile(_ context.Context, expr string) ([]pcapfilter.RawInstruction, error) {
	opts := &pcapfilter.Options{LinkType: pcapfilter.DLT_EN10MB, Optimize: true}
	prg, err := pcapfilter.Compile(expr, opts)
	if err != nil {
		return nil, err
	}
	ins := prg.Instructions()

	return ins, nil
}
