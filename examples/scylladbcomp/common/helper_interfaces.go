package common

import (
	"github.com/gin-gonic/gin"
)

type GinComponent interface {
	GetPort() int
	GetRouter() *gin.Engine
}
