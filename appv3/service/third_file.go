package service

import (
	"context"
	"log/slog"
	"path"

	"github.com/vela-ssoc/ssoc-common-mb/dal/gridfs"
	modelv1 "github.com/vela-ssoc/ssoc-common-mb/dal/model"
	"github.com/vela-ssoc/ssoc-common-mb/datalayer/polydb"
	"gorm.io/gen"
)

type ThirdFile struct {
	pdb polydb.Sourcer
	gfs gridfs.FS
	log *slog.Logger
}

func NewThirdFile(pdb polydb.Sourcer, gfs gridfs.FS, log *slog.Logger) *ThirdFile {
	return &ThirdFile{pdb: pdb, gfs: gfs, log: log}
}

func (tf *ThirdFile) List(ctx context.Context, customized, pattern string) ([]*modelv1.Third, error) {
	tbl := tf.pdb.RDB().Third
	dao := tbl.WithContext(ctx)
	var wheres []gen.Condition
	if customized != "" {
		wheres = append(wheres, tbl.Customized.Eq(customized))
	}

	thirds, err := dao.Where(wheres...).Find()
	if err != nil || pattern == "" {
		return thirds, err
	}

	ret := make([]*modelv1.Third, 0, len(thirds))
	for _, third := range thirds {
		if matched, _ := path.Match(pattern, third.Name); matched {
			ret = append(ret, third)
		}
	}

	return ret, nil
}

func (tf *ThirdFile) Open(ctx context.Context, name string) (*modelv1.Third, gridfs.File, error) {
	tbl := tf.pdb.RDB().Third
	dat, err := tbl.WithContext(ctx).Where(tbl.Name.Eq(name)).First()
	if err != nil {
		return nil, nil, err
	}

	file, err := tf.gfs.OpenID(dat.FileID)
	if err != nil {
		return dat, nil, err
	}

	return dat, file, nil
}
