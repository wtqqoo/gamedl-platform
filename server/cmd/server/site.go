package main

// 网站备案信息：国内网站要在首页底部显示 ICP 备案号（链接到工信部备案系统），公安联网备案号也建议显示。
//
//	ICP_NO      可选；ICP 备案号，例如“粤ICP备12345678号-1”。买家网页底部和后台登录页显示
//	POLICE_NO   可选；公安联网备案号，例如“粤公网安备44030502000001号”
//
// 前端从 GET /api/v1/site 读，改了环境变量重启后端就生效，不用重新打包前端。

import (
	"net/http"
	"os"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
)

// siteInfo 返回备案号。公安备案号里的数字是查询链接的 recordcode。
func siteInfo() gin.HandlerFunc {
	icp := strings.TrimSpace(os.Getenv("ICP_NO"))
	police := strings.TrimSpace(os.Getenv("POLICE_NO"))
	policeCode := regexp.MustCompile(`\d+`).FindString(police)
	return func(c *gin.Context) {
		c.Header("Cache-Control", "public, max-age=3600")
		c.JSON(http.StatusOK, gin.H{"icp_no": icp, "police_no": police, "police_code": policeCode})
	}
}
