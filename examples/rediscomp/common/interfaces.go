package common

import (
	"github.com/gin-gonic/gin"
)

// GINComponent interface for gin component
type GINComponent interface {
	GetPort() int
	GetRouter() *gin.Engine
}
