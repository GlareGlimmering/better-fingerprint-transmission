package controller

import (
	"errors"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"h-ui/model/bo"
	"h-ui/model/vo"
	"h-ui/service"
)

const maxOperationResults = 16

type operationResult struct {
	ID    string `json:"id"`
	State string `json:"state"`
	Error string `json:"error,omitempty"`
}

// Operations can outlive an individual HTTP proxy request.
type operationJobs struct {
	name    string
	mu      sync.Mutex
	results []operationResult
}

var configApplyJobs = operationJobs{name: "Hysteria2"}

func (jobs *operationJobs) begin(apply func() error) (operationResult, error) {
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	if n := len(jobs.results); n > 0 && jobs.results[n-1].State == "pending" {
		return operationResult{}, errors.New(jobs.name + " operation is already running")
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return operationResult{}, errors.New("could not create " + jobs.name + " operation")
	}
	result := operationResult{ID: id.String(), State: "pending"}
	if len(jobs.results) == maxOperationResults {
		copy(jobs.results, jobs.results[1:])
		jobs.results = jobs.results[:maxOperationResults-1]
	}
	jobs.results = append(jobs.results, result)
	go func(result operationResult) {
		result.State = "succeeded"
		if err := apply(); err != nil {
			result.State = "failed"
			result.Error = err.Error()
		}
		jobs.mu.Lock()
		jobs.results[len(jobs.results)-1] = result
		jobs.mu.Unlock()
	}(result)
	return result, nil
}

func (jobs *operationJobs) latest() *operationResult {
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	if len(jobs.results) == 0 {
		return nil
	}
	result := jobs.results[len(jobs.results)-1]
	return &result
}

func (jobs *operationJobs) status(id string) (operationResult, bool) {
	jobs.mu.Lock()
	defer jobs.mu.Unlock()
	for _, result := range jobs.results {
		if result.ID == id {
			return result, true
		}
	}
	return operationResult{}, false
}

func BeginHysteria2ConfigApply(c *gin.Context) {
	config, err := validateField(c, bo.Hysteria2ServerConfig{})
	if err != nil {
		return
	}
	beginHysteria2Job(c, func() error { return applyHysteria2Config(config) })
}

func RelayDNSStatuses(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	vo.Success(service.RelayDNSStatuses(), c)
}

func ListFixedUDPRelays(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	inventory, err := service.ListFixedUDPRelays()
	if err != nil {
		vo.Fail(err.Error(), c)
		return
	}
	vo.Success(inventory, c)
}

func BeginAddFixedUDPRelay(c *gin.Context) {
	relay, err := validateField(c, service.FixedUDPRelay{})
	if err != nil {
		return
	}
	beginHysteria2Job(c, func() error { return service.ChangeFixedUDPRelay("", &relay) })
}

func BeginUpdateFixedUDPRelay(c *gin.Context) {
	request, err := validateField(c, struct {
		PreviousName string `json:"previousName" validate:"required,max=64"`
		service.FixedUDPRelay
	}{})
	if err != nil {
		return
	}
	if strings.TrimSpace(request.PreviousName) == "" {
		vo.Fail("UDP relay name is required", c)
		return
	}
	beginHysteria2Job(c, func() error { return service.ChangeFixedUDPRelay(request.PreviousName, &request.FixedUDPRelay) })
}

func BeginDeleteFixedUDPRelay(c *gin.Context) {
	request, err := validateField(c, struct {
		Name string `json:"name" validate:"required,max=64"`
	}{})
	if err != nil {
		return
	}
	beginHysteria2Job(c, func() error { return service.ChangeFixedUDPRelay(request.Name, nil) })
}

func beginHysteria2Job(c *gin.Context, operation func() error) {
	result, err := configApplyJobs.begin(operation)
	if err != nil {
		vo.Fail(err.Error(), c)
		return
	}
	vo.Success(result, c)
}

func Hysteria2ConfigApplyStatus(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	result, ok := configApplyJobs.status(c.Query("id"))
	if !ok {
		vo.Fail("Hysteria2 configuration result unavailable", c)
		return
	}
	vo.Success(result, c)
}
