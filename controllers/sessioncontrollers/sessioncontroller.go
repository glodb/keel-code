package sessioncontrollers

import (
	"context"
	"encoding/hex"
	"net/http"
	"time"

	"keel-code/models/keelmodels"
	"keel-code/settings/responses"

	"github.com/glodb/keel/database/basetypes"
	"github.com/glodb/keel/httpHandler/basevalidators"
	"github.com/glodb/keel/httpHandler/controllers"
	"github.com/glodb/keel/httpHandler/controllers/baseinterfaces"
	"github.com/glodb/keel/models/genericmodels"
	"github.com/glodb/keel/settings/cachesettings/cache"
	"github.com/glodb/keel/settings/configmanager"
	"github.com/glodb/keel/settings/cookie"
	"github.com/glodb/keel/settings/customtypes"
	"github.com/glodb/keel/settings/serviceutils"

	"keel-code/models/jsonmodels"
	keelcodecommon "keel-code/settings/common"
	"keel-code/models/rpcreplymodels"

	"github.com/bytedance/sonic"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/securecookie"
)

// SessionController manages the lifecycle of anonymous and authenticated sessions.
type SessionController struct {
	controllers.BaseController
}

func init() {
	controllers.Register(basetypes.MONGO, "session", func() baseinterfaces.Controller {
		return &SessionController{}
	})
}

func (sc *SessionController) GetCollectionName() basetypes.CollectionName {
	return "sessions"
}

func (sc *SessionController) Initialize() error {
	ctx := context.Background()
	_ = sc.EnsureIndex(ctx, sc, customtypes.M{}, false, nil)
	return nil
}

// PublishHandleOTP publishes an OTP payload to the keel-code.handle-otp topic.
// Called from other controllers (e.g. UserController) via GetController.
func (sc *SessionController) PublishHandleOTP(email, otp string) {
	serviceutils.GetInstance().PublishEvent(
		jsonmodels.OTPMessage{Email: email, OTP: otp},
		configmanager.GetInstance().ClassName,
		keelcodecommon.TopicHandleOTP,
	)
}

// RequestLargerOTP calls the OTP service over RPC and returns the 8-digit OTP reply.
func (sc *SessionController) RequestLargerOTP(email string) (rpcreplymodels.LargerOTPReply, error) {
	var reply rpcreplymodels.LargerOTPReply

	msg, err := serviceutils.GetInstance().RpcRequest(
		jsonmodels.SendOTPRequest{Email: email},
		keelcodecommon.TopicHandleLargerOTP,
	)
	if err != nil {
		return reply, err
	}
	if err := sonic.Unmarshal(msg.Data, &reply); err != nil {
		return reply, err
	}
	if reply.IsError() {
		return reply, reply.GetError()
	}
	return reply, nil
}

func (sc *SessionController) GetApisMap() map[customtypes.RouterNames][]genericmodels.Apis {
	return map[customtypes.RouterNames][]genericmodels.Apis{
		"base": {
			{
				ApiName:   "createSession",
				ApiMethod: customtypes.POST,
				Method:    sc.handleCreateSession(),
				Doc: &genericmodels.ApiDoc{
					Summary:     "Create an anonymous session",
					Description: "Creates a new anonymous session and sets a secure cookie. Call this before any authenticated flow to obtain a session ID.",
					Tags:        []string{"Session"},
					Responses: map[string]string{
						"200": "Session created, cookie set",
						"400": "Validation error or missing fields",
						"500": "Internal server error",
					},
				},
			},
			{
				ApiName:   "updateSession",
				ApiMethod: customtypes.POST,
				Method:    sc.handleUpdateSession(),
				Doc: &genericmodels.ApiDoc{
					Summary:     "Update session metadata",
					Description: "Refreshes device metadata (FCM token, language, OS version, etc.) on an existing session. Requires a valid session cookie.",
					Tags:        []string{"Session"},
					Responses: map[string]string{
						"200": "Session updated successfully",
						"401": "No active session found",
						"400": "Validation error",
						"500": "Internal server error",
					},
				},
			},
		},
	}
}

// handleCreateSession creates a new anonymous session and sets a secure cookie.
func (sc *SessionController) handleCreateSession() gin.HandlerFunc {
	return func(c *gin.Context) {
		var req keelmodels.SessionRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			responses.SetResponse(c, http.StatusBadRequest, responses.BAD_REQUEST, err.Error(), nil)
			return
		}
		if err := basevalidators.GetInstance().GetValidator().Struct(req); err != nil {
			responses.SetResponse(c, http.StatusBadRequest, responses.VALIDATION_FAILED, basevalidators.GetInstance().CreateErrors(err), nil)
			return
		}

		sessionId := hex.EncodeToString(securecookie.GenerateRandomKey(32))
		cookieKey, err := cookie.GetInstance().GetCookie().Encode(
			configmanager.GetInstance().GetString("cookieName"), sessionId,
		)
		if err != nil {
			responses.SetResponse(c, http.StatusInternalServerError, responses.SERVER_ERROR, err, nil)
			return
		}

		now := time.Now().Unix()
		expirySeconds := configmanager.GetInstance().GetInt64("secureSessionExpirySeconds")
		session := keelmodels.Session{
			SessionId:   sessionId,
			Version:     req.Version,
			Platform:    req.Platform,
			FcmKey:      req.FcmKey,
			VoipKey:     req.VoipKey,
			OsType:      req.OsType,
			OsVersion:   req.OsVersion,
			DeviceModel: req.DeviceModel,
			DeviceId:    req.DeviceId,
			Language:    req.Language,
			CreatedAt:   now,
			ExpiringAt:  now + expirySeconds,
		}

		if err := cache.GetCache().SetEx(cache.GetCacheContext(), sessionId+"_user_session", session.EncodeRedisData(), int(expirySeconds)); err != nil {
			responses.SetResponse(c, http.StatusInternalServerError, responses.SERVER_ERROR, err, nil)
			return
		}
		_ = cache.GetCache().Expire(cache.GetCacheContext(), sessionId+"_user_session", int(expirySeconds))

		sameSite := http.SameSiteNoneMode
		if configmanager.GetInstance().IsProduction {
			sameSite = http.SameSiteLaxMode
		}
		http.SetCookie(c.Writer, &http.Cookie{
			Name:     configmanager.GetInstance().GetString("cookieName"),
			Value:    cookieKey,
			Path:     configmanager.GetInstance().GetString("cookiePath"),
			Domain:   configmanager.GetInstance().GetString("cookieDomain"),
			MaxAge:   int(expirySeconds),
			HttpOnly: true,
			Secure:   configmanager.GetInstance().GetBool("useSecureCookie"),
			SameSite: sameSite,
		})

		responses.SetResponse(c, http.StatusOK, responses.CREATE_SESSION_SUCCESS, nil, session)
	}
}

// handleUpdateSession refreshes metadata (FCM token, language, etc.) on an existing session.
func (sc *SessionController) handleUpdateSession() gin.HandlerFunc {
	return func(c *gin.Context) {
		sessionRaw, ok := c.Get("session")
		if !ok {
			responses.SetResponse(c, http.StatusUnauthorized, responses.SESSION_NOT_PROVIDED, nil, nil)
			return
		}
		session := sessionRaw.(keelmodels.Session)

		var req keelmodels.SessionUpdateRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			responses.SetResponse(c, http.StatusBadRequest, responses.BAD_REQUEST, err.Error(), nil)
			return
		}

		if req.FcmKey != "" {
			session.FcmKey = req.FcmKey
		}
		if req.VoipKey != "" {
			session.VoipKey = req.VoipKey
		}
		if req.OsType != "" {
			session.OsType = req.OsType
		}
		if req.OsVersion != "" {
			session.OsVersion = req.OsVersion
		}
		if req.DeviceModel != "" {
			session.DeviceModel = req.DeviceModel
		}
		if req.DeviceId != "" {
			session.DeviceId = req.DeviceId
		}
		if req.Language != "" {
			session.Language = req.Language
		}
		if req.Version != "" {
			session.Version = req.Version
		}

		if err := cache.GetCache().Set(cache.GetCacheContext(), session.SessionId+"_user_session", session.EncodeRedisData()); err != nil {
			responses.SetResponse(c, http.StatusInternalServerError, responses.SERVER_ERROR, err, nil)
			return
		}

		responses.SetResponse(c, http.StatusOK, responses.UPDATED_SUCCESSFULLY, nil, session)
	}
}
