package middlewareregistry

import (
	"keel-code/middlewares/commonmiddlewares"

	"github.com/glodb/keel/middlewares/basemiddlewares"
	keelregistry "github.com/glodb/keel/middlewares/middlewareregistry"
)

func init() {
	keelregistry.SetSetup(setup)
}

func setup(m *keelregistry.Registry) {
	loggingMiddleware := commonmiddlewares.LoggingMiddleware{}
	corsMiddleware := commonmiddlewares.CORSMiddleware{}
	sessionMiddleware := commonmiddlewares.SessionMiddleware{}
	userMiddleware := commonmiddlewares.UserMiddleware{}
	authMiddleware := commonmiddlewares.AuthMiddleware{}

	m.SetTier(BaseMiddleware, []basemiddlewares.Middleware{
		&loggingMiddleware,
		&corsMiddleware,
	})

	m.SetTier(OpenMiddleware, []basemiddlewares.Middleware{
		&loggingMiddleware,
		&corsMiddleware,
		&sessionMiddleware,
	})

	m.SetTier(AuthMiddleware, []basemiddlewares.Middleware{
		&loggingMiddleware,
		&corsMiddleware,
		&sessionMiddleware,
		&userMiddleware,
		&authMiddleware,
	})
}
