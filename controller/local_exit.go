package controller

import (
	"github.com/gin-gonic/gin"
	"h-ui/model/vo"
	"h-ui/service"
	"h-ui/service/localexit"
)

func ListLocalExitPeers(c *gin.Context) {
	list, err := service.ListLocalExitPeers()
	if err != nil {
		vo.Fail(err.Error(), c)
		return
	}
	vo.Success(list, c)
}

func BeginSaveLocalExitPeer(c *gin.Context) {
	draft, err := validateField(c, struct {
		ID string `json:"id" validate:"omitempty,max=30"`
		localexit.PeerDraft
	}{})
	if err == nil {
		beginHysteria2Job(c, func() error { return service.ChangeLocalExitPeer(draft.ID, &draft.PeerDraft) })
	}
}

func BeginDeleteLocalExitPeer(c *gin.Context) {
	request, err := validateField(c, struct {
		ID string `json:"id" validate:"required,max=30"`
	}{})
	if err == nil {
		beginHysteria2Job(c, func() error { return service.ChangeLocalExitPeer(request.ID, nil) })
	}
}

func CopyLocalExitPublicKey(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	key, err := service.LocalExitPublicKey()
	if err != nil {
		vo.Fail(err.Error(), c)
		return
	}
	vo.Success(map[string]string{"publicKey": key}, c)
}

func BeginRotateLocalExitKey(c *gin.Context) {
	beginHysteria2Job(c, service.RotateLocalExitKey)
}
