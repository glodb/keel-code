package commonmiddlewares

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"keel-code/models/keelmodels"
	"keel-code/settings/metrics"
	"keel-code/settings/responses"

	"github.com/glodb/keel/settings/cachesettings/cache"
	"github.com/glodb/keel/settings/configmanager"
	"github.com/glodb/keel/settings/cookie"

	"github.com/gin-gonic/gin"
)

type SessionMiddleware struct {
}

func (u *SessionMiddleware) GetHandlerFunc() gin.HandlerFunc {
	return func(c *gin.Context) {

		sessionId := c.GetHeader("keelSession")
		var session keelmodels.Session
		var err error
		if sessionId != "" {
			session, err = u.performWithHeader(sessionId)
			if err != nil {
				responses.SetResponse(c, http.StatusUnauthorized, responses.SESSION_NOT_PROVIDED, fmt.Errorf("session not found: %w", err), nil)
				c.Abort()
				return
			}
		} else {
			if localCookie, err := c.Cookie(configmanager.GetInstance().GetString("cookieName")); err == nil {
				session, err = u.performWithCookie(localCookie)
				if err != nil {
					responses.SetResponse(c, http.StatusUnauthorized, responses.SESSION_NOT_PROVIDED, fmt.Errorf("session not found: %w", err), nil)
					c.Abort()
					return
				}
			} else {
				responses.SetResponse(c, http.StatusUnauthorized, responses.SESSION_NOT_PROVIDED, fmt.Errorf("session not provided"), nil)
				c.Abort()
				return
			}
		}

		session.LastActivity = time.Now().Unix()

		err = cache.GetCache().Set(cache.GetCacheContext(), session.SessionId+"_user_session", session.EncodeRedisData())
		if err != nil {
			responses.SetResponse(c, http.StatusUnauthorized, responses.SESSION_NOT_PROVIDED, fmt.Errorf("mainSession:Saving Session failed"), nil)
			c.Abort()
			return
		}

		c.Set("session", session)
		c.Set("session-id", session.SessionId)
		c.Set("userId", session.UserId)
		c.Set("version", session.Version)
		c.Set("email", session.Email)

		// Record session access metrics
		serviceName := configmanager.GetInstance().ServiceLBName
		metrics.GetInstance().RecordSessionAccess(serviceName)

		c.Next()
	}
}

func (u *SessionMiddleware) performWithHeader(sessionId string) (keelmodels.Session, error) {

	var session keelmodels.Session
	data, err := cache.GetCache().Get(cache.GetCacheContext(), sessionId+"_user_session")
	if err != nil || len(data) == 0 {
		if err == nil {
			err = errors.New("session not found in redis")
		}
		return session, err
	} else {

		session.DecodeRedisData(data)
		if string(session.SessionId) != string(sessionId) {
			return session, errors.New("session cookie value is not same with session got:" + string(data) + ", but required:")
		}
	}
	return session, nil
}

func (u *SessionMiddleware) performWithCookie(cookieValue string) (keelmodels.Session, error) {

	var value string
	var session keelmodels.Session
	if err := cookie.GetInstance().GetCookie().Decode(configmanager.GetInstance().GetString("cookieName"), cookieValue, &value); err == nil {

		data, err := cache.GetCache().Get(cache.GetCacheContext(), value+"_user_session")
		if err != nil || len(data) == 0 {
			if err == nil {
				err = errors.New("session not found in redis")
			}
			return session, err
		} else {

			session.DecodeRedisData(data)
			if string(session.SessionId) != string(value) {
				return session, errors.New("session cookie value is not same with session got:" + string(data) + ", but required:")
			}

			// if session.App == string(customtypes.keelHealth) {
			// 	if common.GetInstance().CompareVersions(configmanager.GetInstance().LegacyVersion, session.Version) {
			// 		return session, errors.New("session is not valid for this version")
			// 	}
			// }
		}

	} else {
		return session, err
	}
	return session, nil
}
