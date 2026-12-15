package composer

import (
	"github.com/gin-gonic/gin"

	sctx "github.com/taimaifika/service-context/v2"
	"github.com/taimaifika/service-context/v2/component/redisc"
	"github.com/taimaifika/service-context/v2/examples/rediscomp/common"
	cachebiz "github.com/taimaifika/service-context/v2/examples/rediscomp/services/cache/biz"
	cacherepo "github.com/taimaifika/service-context/v2/examples/rediscomp/services/cache/repository/redis"
	cacheapi "github.com/taimaifika/service-context/v2/examples/rediscomp/services/cache/transport/api"
)

type CacheService interface {
	SetCacheHandler() func(*gin.Context)
	GetCacheHandler() func(*gin.Context)
	DeleteCacheHandler() func(*gin.Context)
	ExistsCacheHandler() func(*gin.Context)
	ListKeysHandler() func(*gin.Context)
}

func ComposeCacheApiService(serviceCtx sctx.ServiceContext) CacheService {
	// load redis client
	redisComp := sctx.MustGetAs[*redisc.Component](serviceCtx, common.KeyCompRedis)

	// create repository
	cacheRepo := cacherepo.NewRedisRepo(redisComp.Client())

	// create business logic
	biz := cachebiz.NewCacheBiz(cacheRepo)

	// create API service
	serviceApi := cacheapi.NewCacheApi(serviceCtx, biz)

	return serviceApi
}
