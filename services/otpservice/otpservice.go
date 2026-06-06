package otpservice

import (
	"github.com/glodb/keel/middlewares/middlewareregistry"
	"github.com/glodb/keel/settings/configmanager"
	"github.com/glodb/keel/settings/service"
	"github.com/glodb/keel/settings/servicehandler"
	"github.com/glodb/keel/settings/serviceutils"
)

// OTPService listens for OTP events on NATS and delivers them (console for now).
type OTPService struct{}

func init() {
	servicehandler.Register("otpservice", func() servicehandler.ServiceBase {
		return &OTPService{}
	})
}

// Run starts the NATS subscriber service.
func (s *OTPService) Run() error {
	service.GetInstance().Run(
		configmanager.GetInstance().MicroServiceName,
		service.SERVICE_TYPE_SIMPLE,
		&OTPServiceSubscriptions{},
		middlewareregistry.GetInstance().GetMiddlewares(configmanager.GetInstance().MicroServiceName),
	)
	return nil
}

// Stop shuts down the service.
func (s *OTPService) Stop() {
	serviceutils.GetInstance().Shutdown()
}
