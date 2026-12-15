package composer

import (
	"github.com/gin-gonic/gin"
	sctx "github.com/taimaifika/service-context/v2"
	"github.com/taimaifika/service-context/v2/component/gormc"
	"github.com/taimaifika/service-context/v2/examples/gormcomp/common"

	taskbiz "github.com/taimaifika/service-context/v2/examples/gormcomp/services/task/biz"
	taskrepo "github.com/taimaifika/service-context/v2/examples/gormcomp/services/task/repository/pg"
	taskapi "github.com/taimaifika/service-context/v2/examples/gormcomp/services/task/transport/api"
)

type TaskService interface {
	ListTaskHdl() func(*gin.Context)
}

func ComposeTaskApiService(serviceCtx sctx.ServiceContext) TaskService {
	// load db
	db := sctx.MustGetAs[*gormc.Component](serviceCtx, common.KeyCompPostgres)

	taskRepo := taskrepo.NewPgRepo(db.GetDB())

	biz := taskbiz.NewBiz(taskRepo)
	serviceApi := taskapi.NewApi(serviceCtx, biz)

	return serviceApi
}
