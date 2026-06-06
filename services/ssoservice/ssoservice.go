package ssoservice

import (
	"github.com/glodb/keel/middlewares/middlewareregistry"
	"github.com/glodb/keel/settings/configmanager"
	"github.com/glodb/keel/settings/service"
	"github.com/glodb/keel/settings/servicehandler"
	"github.com/glodb/keel/settings/serviceutils"

	_ "keel-code/controllers/sessioncontrollers"
	_ "keel-code/controllers/usercontrollers"
)

// SSOService struct represents a service for handling operations.
type SSOService struct {
}

func init() {
	servicehandler.Register("ssoservice", func() servicehandler.ServiceBase {
		return &SSOService{}
	})
}

// Run starts the service.
func (s *SSOService) Run() error {
	service.GetInstance().Run(configmanager.GetInstance().MicroServiceName,
		service.SERVICE_TYPE_HTTP|service.SERVICE_TYPE_SIMPLE,
		&SSOServiceSubscriptions{},
		middlewareregistry.GetInstance().GetMiddlewares(configmanager.GetInstance().MicroServiceName))

	return nil
}

// Stop the service.
func (s *SSOService) Stop() {
	serviceutils.GetInstance().Shutdown() // Shutdown service
}
