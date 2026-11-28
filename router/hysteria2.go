package router

import (
	"github.com/gin-gonic/gin"
	"h-ui/controller"
)

func initHysteria2SubscriptionRouter(hysteria2Api *gin.RouterGroup) {
	hysteria2Api.GET("/:conPass", controller.Hysteria2Subscribe)
}

func initHysteria2Router(hysteria2Api *gin.RouterGroup) {
	hysteria2 := hysteria2Api.Group("/hysteria2")
	{
		hysteria2.POST("/hysteria2Kick", controller.Hysteria2Kick)
		hysteria2.POST("/hysteria2ChangeVersion", controller.Hysteria2ChangeVersion)
		hysteria2.GET("/listRelease", controller.ListRelease)
		hysteria2.GET("/routingStatus", controller.Hysteria2RoutingStatus)
		hysteria2.POST("/start", controller.Hysteria2Start)
		hysteria2.POST("/stop", controller.Hysteria2Stop)
		hysteria2.POST("/restart", controller.Hysteria2Restart)
		hysteria2.GET("/hysteria2SubscribeUrl", controller.Hysteria2SubscribeUrl)
		hysteria2.GET("/hysteria2Url", controller.Hysteria2Url)
	}
}
