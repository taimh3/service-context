package common

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type GINComponent interface {
	Port() int
	Router() *gin.Engine
}

type GormComponent interface {
	GetDB() *gorm.DB
}
