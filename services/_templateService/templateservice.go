package _templateService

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
type TemplateService struct {
}

func init() {
	servicehandler.Register("templateService", func() servicehandler.ServiceBase {
		return &SSOService{}
	})
}

// Run starts the service.
func (s *TemplateService) Run() error {
	service.GetInstance().Run(configmanager.GetInstance().MicroServiceName,
		service.SERVICE_TYPE_HTTP|service.SERVICE_TYPE_SIMPLE,
		&TemplateServiceSubscriptions{},
		middlewareregistry.GetInstance().GetMiddlewares(configmanager.GetInstance().MicroServiceName))

	return nil
}

// Stop the service.
func (s *TemplateService) Stop() {
	serviceutils.GetInstance().Shutdown() // Shutdown service
}
