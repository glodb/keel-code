package commonmiddlewares

import (
	"fmt"
	"net/http"

	"keel-code/models/keelmodels"
	"keel-code/settings/responses"

	"github.com/glodb/keel/settings/cachesettings/cache"

	"github.com/gin-gonic/gin"
)

type UserMiddleware struct {
}

func (u *UserMiddleware) GetHandlerFunc() gin.HandlerFunc {
	return func(c *gin.Context) {

		var session keelmodels.Session
		if val, ok := c.Get("session"); ok {
			session = val.(keelmodels.Session) // Retrieve session data if available
		}

		if session.Email == "" {
			responses.SetResponse(c, http.StatusUnauthorized, responses.USER_DOES_NOT_EXIST, fmt.Errorf("mainSession:Session is blacklisted"), nil)
			c.Abort()
			return
		}

		userData, err := cache.GetCache().Get(cache.GetCacheContext(), fmt.Sprintf("%s_user_info", session.UserId))
		if err != nil {
			responses.SetResponse(c, http.StatusUnauthorized, responses.USER_DOES_NOT_EXIST, fmt.Errorf("mainSession:Session is blacklisted"), nil)
			c.Abort()
			return
		}

		if len(userData) == 0 {
			responses.SetResponse(c, http.StatusUnauthorized, responses.USER_DOES_NOT_EXIST, fmt.Errorf("mainSession:Session is blacklisted"), nil)
			c.Abort()
			return
		}

		var user keelmodels.UserInfo
		user.DecodeRedisData(userData)

		c.Set("userInfo", user)
		c.Set("isVerified", user.IsVerified)
		c.Set("email", session.Email)
		c.Set("role", user.Role)

		c.Next()
	}
}
