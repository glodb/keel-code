package commonmiddlewares

import (
	"fmt"
	"net/http"
	"strings"

	"keel-code/models/keelmodels"
	"keel-code/settings/metrics"

	"keel-code/settings/responses"

	"github.com/glodb/keel/settings/configmanager"
	"github.com/glodb/keel/settings/logger"

	"github.com/gin-gonic/gin"
)

type AuthMiddleware struct {
}

func (u *AuthMiddleware) GetHandlerFunc() gin.HandlerFunc {
	return func(c *gin.Context) {
		serviceName := configmanager.GetInstance().ServiceLBName

		auth := strings.SplitN(c.Request.Header.Get("Authorization"), " ", 2)
		if len(auth) != 2 || auth[0] != "Bearer" {
			// Record unauthenticated request
			metrics.GetInstance().RecordUnauthenticatedRequest(serviceName)
			responses.SetResponse(c, http.StatusUnauthorized, responses.BEARER_AUTH_FAILED, fmt.Errorf("bearer token not provided or invalid format"), nil)
			c.Abort()
			return
		}

		if u.validate(auth[1], c) {
			c.Set("token", strings.TrimSpace(auth[1]))
			c.Next()

		} else {
			// Record unauthenticated request
			metrics.GetInstance().RecordUnauthenticatedRequest(serviceName)
			responses.SetResponse(c, http.StatusUnauthorized, responses.BEARER_AUTH_FAILED, fmt.Errorf("token validation failed"), nil)
			c.Abort()
			return
		}
	}
}

func (u *AuthMiddleware) validate(password string, c *gin.Context) bool {
	//If it passes session middleware means session exists
	sessionGeneric, _ := c.Get("session")
	session := sessionGeneric.(keelmodels.Session)

	if session.Token == password {
		c.Set("userId", session.UserId)
		c.Set("email", strings.ToLower(session.Email))
		metrics.GetInstance().RecordUserAccess(session.Email, configmanager.GetInstance().ServiceLBName)
		return true
	}

	logger.Log().Error("Error ExpiredNoSession", logger.StringField("session_token", session.Token), logger.StringField("provided_password", password), logger.StringField("email", session.Email))
	return false
}
