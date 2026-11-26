package restapi

import (
	"mime"
	"net/http"

	"github.com/vela-ssoc/ssoc-broker/appv3/request"
	"github.com/vela-ssoc/ssoc-broker/appv3/service"
	"github.com/vela-ssoc/ssoc-broker/appv3/shipx"
	"github.com/xgfone/ship/v5"
)

type ThirdFile struct {
	svc *service.ThirdFile
}

func NewThirdFile(svc *service.ThirdFile) *ThirdFile {
	return &ThirdFile{svc: svc}
}

func (tf *ThirdFile) RegisterHTTP(g shipx.RouteGroup) error {
	g.AgentV1.Group.Route("/broker/third").GET(tf.download)
	g.ExposeV3.Group.Route("/broker/thirds").GET(tf.list)

	return nil
}

func (tf *ThirdFile) download(c *ship.Context) error {
	param := new(request.ThirdFileDownload)
	if err := c.BindQuery(param); err != nil {
		return err
	}
	ctx := c.Request().Context()
	data, file, err := tf.svc.Open(ctx, param.Name)
	if err != nil {
		return err
	}
	defer file.Close()

	params := data.MediaTypeParam()
	disposition := mime.FormatMediaType("attachment", params)
	c.Header().Set(ship.HeaderContentLength, file.ContentLength())
	c.Header().Set(ship.HeaderContentDisposition, disposition)

	return c.Stream(http.StatusOK, file.ContentType(), file)
}

func (tf *ThirdFile) list(c *ship.Context) error {
	param := new(request.ThirdFileList)
	if err := c.BindQuery(param); err != nil {
		return err
	}

	ctx := c.Request().Context()
	ret, err := tf.svc.List(ctx, param.Customized, param.Pattern)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, ret)
}
