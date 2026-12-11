package router

import (
	"github.com/gin-gonic/gin"
	"h-ui/controller"
)

func initConfigRouter(configApi *gin.RouterGroup) {
	config := configApi.Group("/config")
	{
		config.POST("/updateConfigs", controller.UpdateConfigs)
		config.GET("/getConfig", controller.GetConfig)
		config.POST("/listConfig", controller.ListConfig)
		config.GET("/getHysteria2Config", controller.GetHysteria2Config)
		config.POST("/readACMEDNSValue", controller.ReadACMEDNSValue)
		config.POST("/updateHysteria2Config", controller.UpdateHysteria2Config)
		config.POST("/applyHysteria2Config", controller.BeginHysteria2ConfigApply)
		config.GET("/applyHysteria2Config", controller.Hysteria2ConfigApplyStatus)
		config.GET("/localExitPeers", controller.ListLocalExitPeers)
		config.POST("/localExitPublicKey", controller.CopyLocalExitPublicKey)
		config.POST("/localExitRotateKey", controller.BeginRotateLocalExitKey)
		config.POST("/localExitPeers", controller.BeginSaveLocalExitPeer)
		config.DELETE("/localExitPeers", controller.BeginDeleteLocalExitPeer)
		config.GET("/udpRelayDNS", controller.RelayDNSStatuses)
		config.GET("/fixedUDPRelays", controller.ListFixedUDPRelays)
		config.POST("/fixedUDPRelays", controller.BeginAddFixedUDPRelay)
		config.PUT("/fixedUDPRelays", controller.BeginUpdateFixedUDPRelay)
		config.DELETE("/fixedUDPRelays", controller.BeginDeleteFixedUDPRelay)
		config.POST("/exportHysteria2Config", controller.ExportHysteria2Config)
		config.POST("/importHysteria2Config", controller.ImportHysteria2Config)
		config.POST("/exportConfig", controller.ExportConfig)
		config.POST("/importConfig", controller.ImportConfig)
		config.GET("/hysteria2AcmePath", controller.Hysteria2AcmePath)
		config.POST("/restartServer", controller.RestartServer)
		config.POST("/uploadCertFile", controller.UploadCertFile)
		config.GET("/getSubscriptionTemplate", controller.GetSubscriptionTemplate)
		config.POST("/updateSubscriptionTemplate", controller.UpdateSubscriptionTemplate)
		config.POST("/resetSubscriptionTemplate", controller.ResetSubscriptionTemplate)
	}
}
