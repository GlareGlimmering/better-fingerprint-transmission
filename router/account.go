package router

import (
	"github.com/gin-gonic/gin"
	"h-ui/controller"
)

func initAccountAdminRouter(accountApi *gin.RouterGroup) {
	account := accountApi.Group("/account")
	{
		account.GET("/pageAccount", controller.PageAccount)
		account.GET("/outboundOptions", controller.AccountOutboundOptions)
		account.POST("/exportRelayClientProfile", controller.ExportRelayClientProfile)
		account.POST("/bindUnassignedOutbounds", controller.BindUnassignedAccountOutbounds)
		account.POST("/generateConnectionPassword", controller.GenerateConnectionPassword)
		account.POST("/saveAccount", controller.SaveAccount)
		account.POST("/deleteAccount", controller.DeleteAccount)
		account.POST("/updateAccount", controller.UpdateAccount)
		account.POST("/resetTraffic", controller.ResetTraffic)
		account.GET("/getAccountInfo", controller.GetAccountInfo)
		account.GET("/getAccount", controller.GetAccount)
		account.GET("/getConnectionPassword", controller.GetConnectionPassword)
		account.POST("/releaseKickAccount", controller.ReleaseKickAccount)
	}
}
