package common

import (
	"github.com/gin-gonic/gin"
)

type GinComponent interface {
	Port() int
	Router() *gin.Engine
}
