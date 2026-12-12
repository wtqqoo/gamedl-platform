package main

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"common/identity"
)

// registerDevRoutes 只在 DEV_MODE 且用模拟短信时挂载：
//
//	GET /dev/sms/last?phone=&purpose=   最近一条模拟短信验证码（端到端测试用，线上不存在）
func registerDevRoutes(r gin.IRouter, sms *identity.MockSMS) {
	r.GET("/dev/sms/last", func(c *gin.Context) {
		phone, err := identity.NormalizePhone(c.Query("phone"))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		code := sms.LastCode(phone, identity.Purpose(c.Query("purpose")))
		if code == "" {
			c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "没有发过"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"code": code})
	})
}
