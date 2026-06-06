package ssocontrollers

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"keel-code/controllers/sessioncontrollers"
	"keel-code/models/jsonmodels"
	"keel-code/models/keelmodels"
	keelcodecommon "keel-code/settings/common"
	"keel-code/settings/responses"

	"github.com/glodb/keel/database/basetypes"
	"github.com/glodb/keel/httpHandler/basevalidators"
	"github.com/glodb/keel/httpHandler/controllers"
	"github.com/glodb/keel/httpHandler/controllers/baseinterfaces"
	"github.com/glodb/keel/models/genericmodels"
	"github.com/glodb/keel/settings/cachesettings/cache"
	"github.com/glodb/keel/settings/configmanager"
	"github.com/glodb/keel/settings/customtypes"
	"github.com/glodb/keel/settings/logger"
	keelmeili "github.com/glodb/keel/settings/searchsettings/meilisearch"
	"github.com/glodb/keel/settings/searchsettings/search"
	"github.com/glodb/keel/utils"

	"github.com/bytedance/sonic"
	"github.com/gin-gonic/gin"
	"github.com/rs/xid"
)

// UserController handles user registration, login, profile, and logout.
type UserController struct {
	controllers.BaseController
	utils *utils.Utils
}

func init() {
	controllers.Register(basetypes.MONGO, "user", func() baseinterfaces.Controller {
		return &UserController{}
	})
}

func (uc *UserController) GetDBName() basetypes.DBName {
	return basetypes.DBName(configmanager.GetInstance().Mongo.DBName)
}

func (uc *UserController) GetCollectionName() basetypes.CollectionName {
	return "users"
}

func (uc *UserController) Initialize() error {
	uc.utils = utils.NewUtils("config/migrations")
	ctx := context.Background()
	_ = uc.EnsureIndex(ctx, uc, customtypes.M{}, false, nil)

	writeModels := uc.utils.CreateMigrations(uc, &keelmodels.UserInfo{})
	if len(writeModels) > 0 {
		if err := uc.BulkWrite(ctx, uc, writeModels); err != nil {
			logger.Log().Error("users migration failed", logger.ErrorField("error", err))
		}
	}

	// Configure the Meilisearch users index in the background — non-blocking
	// so a missing/slow Meilisearch instance does not delay startup.
	go func() {
		ms := keelmeili.NewMeilisearchClient(configmanager.GetInstance().MeilisearchConfig.Host, configmanager.GetInstance().MeilisearchConfig.ApiKey)
		if ms == nil {
			return
		}
		if err := ms.Health(context.Background()); err != nil {
			logger.Log().Warn("Meilisearch unavailable at startup; index setup skipped", logger.ErrorField("error", err))
			return
		}
		bgCtx := context.Background()
		_ = ms.CreateIndex(bgCtx, "users", "userId")
		_ = ms.UpdateSearchableAttributes(bgCtx, "users", []string{"name", "email", "userName", "phone"})
		_ = ms.UpdateFilterableAttributes(bgCtx, "users", []string{"role", "status", "isVerified"})
		_ = ms.UpdateSortableAttributes(bgCtx, "users", []string{"createdAt"})
		logger.Log().Info("Meilisearch users index configured")
	}()
	return nil
}

func (uc *UserController) GetApisMap() map[customtypes.RouterNames][]genericmodels.Apis {
	return map[customtypes.RouterNames][]genericmodels.Apis{
		"open": {
			{
				ApiName:   "register",
				ApiMethod: customtypes.POST,
				Method:    uc.handleRegister(),
				Doc: &genericmodels.ApiDoc{
					Summary:     "Register a new user",
					Description: "Creates a new user account. Returns a session token on success.",
					Tags:        []string{"Users"},
					Body: []genericmodels.DocBodyField{
						{Name: "name", Type: "string", Required: true, Description: "Full name", Example: "John Doe"},
						{Name: "email", Type: "string", Required: true, Description: "Email address", Example: "john@example.com"},
						{Name: "password", Type: "string", Required: true, Description: "Password (min 8 chars)", Example: "Secret@123"},
						{Name: "phone", Type: "string", Required: false, Description: "Phone number", Example: "+1234567890"},
					},
					ResponseBodies: map[string]genericmodels.DocResponse{
						"200": {Description: "User registered successfully", Body: []genericmodels.DocBodyField{
							{Name: "userId", Type: "string", Description: "New user ID"},
							{Name: "email", Type: "string", Description: "Registered email"},
							{Name: "name", Type: "string", Description: "Full name"},
						}},
						"400": {Description: "Validation error or missing fields"},
						"409": {Description: "Email already registered"},
						"500": {Description: "Internal server error"},
					},
				},
			},
			{
				ApiName:   "sendOtp",
				ApiMethod: customtypes.POST,
				Method:    uc.handleSendOTP(),
				Doc: &genericmodels.ApiDoc{
					Summary:     "Send OTP to email",
					Description: "Generates an OTP and publishes it to the OTP service via NATS. For testing, the OTP is printed in the OTP service console.",
					Tags:        []string{"Users"},
					Body: []genericmodels.DocBodyField{
						{Name: "email", Type: "string", Required: true, Description: "Recipient email", Example: "john@example.com"},
					},
					ResponseBodies: map[string]genericmodels.DocResponse{
						"200": {Description: "OTP queued for delivery"},
						"400": {Description: "Validation error"},
						"500": {Description: "Internal server error"},
					},
				},
			},
			{
				ApiName:   "sendLargerOtp",
				ApiMethod: customtypes.POST,
				Method:    uc.handleSendLargerOTP(),
				Doc: &genericmodels.ApiDoc{
					Summary:     "Send larger OTP via RPC",
					Description: "Calls the OTP service over NATS RPC. The OTP service generates an 8-digit OTP and returns it synchronously in the API response.",
					Tags:        []string{"Users"},
					Body: []genericmodels.DocBodyField{
						{Name: "email", Type: "string", Required: true, Description: "Recipient email", Example: "john@example.com"},
					},
					ResponseBodies: map[string]genericmodels.DocResponse{
						"200": {Description: "OTP generated", Body: []genericmodels.DocBodyField{
							{Name: "email", Type: "string", Description: "Recipient email"},
							{Name: "otp", Type: "string", Description: "8-digit OTP from OTP service"},
						}},
						"400": {Description: "Validation error"},
						"500": {Description: "RPC or internal server error"},
					},
				},
			},
			{
				ApiName:   "login",
				ApiMethod: customtypes.POST,
				Method:    uc.handleLogin(),
				Doc: &genericmodels.ApiDoc{
					Summary:     "Login with email and password",
					Description: "Authenticates a user and returns a JWT token along with the user profile.",
					Tags:        []string{"Users"},
					Body: []genericmodels.DocBodyField{
						{Name: "email", Type: "string", Required: true, Description: "Registered email", Example: "john@example.com"},
						{Name: "password", Type: "string", Required: true, Description: "Account password", Example: "Secret@123"},
					},
					ResponseBodies: map[string]genericmodels.DocResponse{
						"200": {Description: "Login successful", Body: []genericmodels.DocBodyField{
							{Name: "token", Type: "string", Description: "Bearer JWT token"},
							{Name: "userId", Type: "string", Description: "User ID"},
							{Name: "email", Type: "string", Description: "Email"},
						}},
						"400": {Description: "Validation error"},
						"401": {Description: "Invalid credentials"},
						"500": {Description: "Internal server error"},
					},
				},
			},
		},
		"auth": {
			{
				ApiName:   "indexUsers",
				ApiMethod: customtypes.POST,
				Method:    uc.handleIndexUsers(),
				Doc: &genericmodels.ApiDoc{
					Summary:     "Index all users into Meilisearch",
					Description: "Fetches all users from MongoDB and upserts them into the Meilisearch 'users' index. Call this to populate or refresh the search index.",
					Tags:        []string{"Search"},
					Responses: map[string]string{
						"200": "Users indexed successfully",
						"500": "Failed to fetch users or index them",
					},
				},
			},
			{
				ApiName:   "searchUsers",
				ApiMethod: customtypes.GET,
				Method:    uc.handleSearchUsers(),
				Doc: &genericmodels.ApiDoc{
					Summary:     "Search users with pagination",
					Description: "Full-text search over the Meilisearch 'users' index.",
					Tags:        []string{"Search"},
					Security:    []string{"BearerAuth"},
					QueryParams: []genericmodels.DocParam{
						{Name: "q", Type: "string", Required: false, Description: "Search text (empty returns all)", Example: "john"},
						{Name: "page", Type: "integer", Required: false, Description: "1-based page number", Example: 1},
						{Name: "limit", Type: "integer", Required: false, Description: "Results per page (default: config pageSize)", Example: 10},
						{Name: "filter", Type: "string", Required: false, Description: "Meilisearch filter expression", Example: "role=admin"},
						{Name: "sort", Type: "string", Required: false, Description: "Sort expression", Example: "createdAt:desc"},
					},
					ResponseBodies: map[string]genericmodels.DocResponse{
						"200": {Description: "Paginated search results", Body: []genericmodels.DocBodyField{
							{Name: "hits", Type: "array", Description: "Matched user documents"},
							{Name: "estimatedTotalHits", Type: "integer", Description: "Estimated total matches"},
							{Name: "page", Type: "integer", Description: "Current page"},
							{Name: "limit", Type: "integer", Description: "Page size"},
							{Name: "processingTimeMs", Type: "integer", Description: "Meilisearch processing time"},
						}},
						"500": {Description: "Search failed"},
					},
				},
			},
			{
				ApiName:   "profile",
				ApiMethod: customtypes.GET,
				Method:    uc.handleGetProfile(),
				Doc: &genericmodels.ApiDoc{
					Summary:     "Get current user profile",
					Description: "Returns the full profile of the authenticated user. Requires a valid Bearer token.",
					Tags:        []string{"Users"},
					Responses: map[string]string{
						"200": "User profile returned",
						"401": "Unauthorized — missing or invalid token",
						"404": "User not found",
					},
				},
			},
			{
				ApiName:   "logout",
				ApiMethod: customtypes.POST,
				Method:    uc.handleLogout(),
				Doc: &genericmodels.ApiDoc{
					Summary:     "Logout the current user",
					Description: "Invalidates the current session and clears the auth cookie.",
					Tags:        []string{"Users"},
					Responses: map[string]string{
						"200": "Logged out successfully",
						"401": "Unauthorized",
					},
				},
			},
		},
	}
}

// --- handlers ---

func (uc *UserController) handleRegister() gin.HandlerFunc {
	return func(c *gin.Context) {
		var req jsonmodels.RegisterRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			responses.SetResponse(c, http.StatusBadRequest, responses.BAD_REQUEST, err.Error(), nil)
			return
		}
		if err := basevalidators.GetInstance().GetValidator().Struct(req); err != nil {
			responses.SetResponse(c, http.StatusBadRequest, responses.VALIDATION_FAILED, basevalidators.GetInstance().CreateErrors(err), nil)
			return
		}

		ctx := context.Background()
		existing := keelmodels.UserInfo{}
		opts := baseinterfaces.FunctionOptions{}
		if err := uc.FindOne(ctx, uc, customtypes.M{"email": req.Email}, &existing, opts); err == nil {
			responses.SetResponse(c, http.StatusConflict, responses.EMAIL_FOUND, fmt.Errorf("email already registered"), nil)
			return
		}

		hashed, err := keelcodecommon.GenerateHashedPassword(req.Password)
		if err != nil {
			responses.SetResponse(c, http.StatusInternalServerError, responses.SERVER_ERROR, err, nil)
			return
		}

		now := time.Now().Unix()
		user := keelmodels.UserInfo{
			UserId:        xid.New().String(),
			Name:          req.Name,
			Email:         req.Email,
			Password:      hashed,
			Role:          keelmodels.UserRoleUser,
			Status:        keelmodels.UserStatusActive,
			IsVerified:    false,
			EmailVerified: false,
			PhoneVerified: false,
			Language:      "en",
			CreatedAt:     now,
			UpdatedAt:     now,
		}

		if _, err := uc.Add(ctx, uc, &user, false); err != nil {
			responses.SetResponse(c, http.StatusInternalServerError, responses.SERVER_ERROR, err, nil)
			return
		}

		user.Password = ""
		responses.SetResponse(c, http.StatusCreated, responses.REGISTER_USER_SUCCESS, nil, user)
	}
}

func (uc *UserController) handleSendOTP() gin.HandlerFunc {
	return func(c *gin.Context) {
		var req jsonmodels.SendOTPRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			responses.SetResponse(c, http.StatusBadRequest, responses.BAD_REQUEST, err.Error(), nil)
			return
		}
		if err := basevalidators.GetInstance().GetValidator().Struct(req); err != nil {
			responses.SetResponse(c, http.StatusBadRequest, responses.VALIDATION_FAILED, basevalidators.GetInstance().CreateErrors(err), nil)
			return
		}

		otp, err := keelcodecommon.GenerateOTP()
		if err != nil {
			responses.SetResponse(c, http.StatusInternalServerError, responses.SERVER_ERROR, err, nil)
			return
		}

		// Cross-controller call: UserController → SessionController.PublishHandleOTP
		sessionCtrl, err := uc.GetController(basetypes.MONGO, "session")
		if err != nil {
			responses.SetResponse(c, http.StatusInternalServerError, responses.SERVER_ERROR, err, nil)
			return
		}
		sessionController := sessionCtrl.(*sessioncontrollers.SessionController)
		sessionController.PublishHandleOTP(req.Email, otp)

		responses.SetResponse(c, http.StatusOK, responses.SENT_OTP_SUCCESS, nil, nil)
	}
}

func (uc *UserController) handleSendLargerOTP() gin.HandlerFunc {
	return func(c *gin.Context) {
		var req jsonmodels.SendOTPRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			responses.SetResponse(c, http.StatusBadRequest, responses.BAD_REQUEST, err.Error(), nil)
			return
		}
		if err := basevalidators.GetInstance().GetValidator().Struct(req); err != nil {
			responses.SetResponse(c, http.StatusBadRequest, responses.VALIDATION_FAILED, basevalidators.GetInstance().CreateErrors(err), nil)
			return
		}

		sessionCtrl, err := uc.GetController(basetypes.MONGO, "session")
		if err != nil {
			responses.SetResponse(c, http.StatusInternalServerError, responses.SERVER_ERROR, err, nil)
			return
		}
		sessionController := sessionCtrl.(*sessioncontrollers.SessionController)

		reply, err := sessionController.RequestLargerOTP(req.Email)
		if err != nil {
			responses.SetResponse(c, http.StatusInternalServerError, responses.SERVER_ERROR, err, nil)
			return
		}

		responses.SetResponse(c, http.StatusOK, responses.SENT_OTP_SUCCESS, nil, jsonmodels.LargerOTPResponse{
			Email: reply.Email,
			OTP:   reply.OTP,
		})
	}
}

func (uc *UserController) handleLogin() gin.HandlerFunc {
	return func(c *gin.Context) {
		var req jsonmodels.LoginRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			responses.SetResponse(c, http.StatusBadRequest, responses.BAD_REQUEST, err.Error(), nil)
			return
		}
		if err := basevalidators.GetInstance().GetValidator().Struct(req); err != nil {
			responses.SetResponse(c, http.StatusBadRequest, responses.VALIDATION_FAILED, basevalidators.GetInstance().CreateErrors(err), nil)
			return
		}

		ctx := context.Background()
		var user keelmodels.UserInfo
		opts := baseinterfaces.FunctionOptions{}
		if err := uc.FindOne(ctx, uc, customtypes.M{"email": req.Email}, &user, opts); err != nil {
			responses.SetResponse(c, http.StatusUnauthorized, responses.INVALID_CREDENTIAL, fmt.Errorf("invalid email or password"), nil)
			return
		}

		if !keelcodecommon.CheckPassword(user.Password, req.Password) {
			responses.SetResponse(c, http.StatusUnauthorized, responses.INVALID_CREDENTIAL, fmt.Errorf("invalid email or password"), nil)
			return
		}

		token := xid.New().String()

		// Attach userId and token to the session in cache
		if sessionRaw, ok := c.Get("session"); ok {
			session := sessionRaw.(keelmodels.Session)
			session.UserId = user.UserId
			session.Email = user.Email
			session.Token = token
			session.IsLogin = true
			_ = cache.GetCache().Set(cache.GetCacheContext(), session.SessionId+"_user_session", session.EncodeRedisData())
		}

		// Cache user info for downstream lookups
		if userBytes, err := sonic.Marshal(user); err == nil {
			_ = cache.GetCache().Set(cache.GetCacheContext(), user.UserId+"_user_info", userBytes)
		}

		user.LastLoginAt = time.Now().Unix()
		logger.Log().Info("User logged in", logger.StringField("userId", user.UserId))
		user.Password = ""
		responses.SetResponse(c, http.StatusOK, responses.LOGIN_SUCCESS, nil, jsonmodels.LoginResponse{
			Token: token,
			User:  user,
		})
	}
}

func (uc *UserController) handleGetProfile() gin.HandlerFunc {
	return func(c *gin.Context) {
		userId := c.GetString("userId")

		userInfo, err := keelcodecommon.GetInstance().GetUserInfoFromUserId(userId)
		if err == nil {
			userInfo.Password = ""
			responses.SetResponse(c, http.StatusOK, responses.USER_FOUND, nil, userInfo)
			return
		}

		// Cache miss — read from DB
		ctx := context.Background()
		var user keelmodels.UserInfo
		opts := baseinterfaces.FunctionOptions{}
		if err := uc.FindOne(ctx, uc, customtypes.M{"userId": userId}, &user, opts); err != nil {
			responses.SetResponse(c, http.StatusNotFound, responses.USER_NOT_FOUND, err, nil)
			return
		}
		user.Password = ""
		responses.SetResponse(c, http.StatusOK, responses.USER_FOUND, nil, user)
	}
}

func (uc *UserController) handleIndexUsers() gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := context.Background()

		ms := keelmeili.GetInstance()
		if ms == nil {
			responses.SetResponse(c, http.StatusInternalServerError, responses.SERVER_ERROR, fmt.Errorf("meilisearch not initialized"), nil)
			return
		}

		var users []keelmodels.UserInfo
		opts := baseinterfaces.FunctionOptions{}
		if err := uc.Find(ctx, uc, customtypes.M{}, &users, opts); err != nil {
			responses.SetResponse(c, http.StatusInternalServerError, responses.SERVER_ERROR, err, nil)
			return
		}

		// Strip passwords before indexing
		docs := make([]map[string]interface{}, 0, len(users))
		for _, u := range users {
			u.Password = ""
			docs = append(docs, map[string]interface{}{
				"userId":     u.UserId,
				"name":       u.Name,
				"email":      u.Email,
				"userName":   u.UserName,
				"phone":      u.Phone,
				"role":       u.Role,
				"status":     u.Status,
				"isVerified": u.IsVerified,
				"createdAt":  u.CreatedAt,
			})
		}

		if err := ms.AddDocuments(ctx, "users", docs); err != nil {
			responses.SetResponse(c, http.StatusInternalServerError, responses.SERVER_ERROR, err, nil)
			return
		}

		responses.SetResponse(c, http.StatusOK, responses.SUCCESS, nil, gin.H{"indexed": len(docs)})
	}
}

func (uc *UserController) handleSearchUsers() gin.HandlerFunc {
	return func(c *gin.Context) {
		ms := keelmeili.GetInstance()
		if ms == nil {
			responses.SetResponse(c, http.StatusInternalServerError, responses.SERVER_ERROR, fmt.Errorf("meilisearch not initialized"), nil)
			return
		}

		q := c.DefaultQuery("q", "")
		page := 1
		limit := configmanager.GetInstance().PageSize
		if limit <= 0 {
			limit = 10
		}
		if v := c.Query("page"); v != "" {
			fmt.Sscanf(v, "%d", &page)
		}
		if v := c.Query("limit"); v != "" {
			fmt.Sscanf(v, "%d", &limit)
		}
		if page < 1 {
			page = 1
		}

		opts := &search.SearchOptions{
			Limit:  limit,
			Offset: (page - 1) * limit,
			Filter: c.Query("filter"),
		}
		if sort := c.Query("sort"); sort != "" {
			opts.Sort = []string{sort}
		}

		result, err := ms.Search(search.GetSearchContext(), "users", q, opts)
		if err != nil {
			responses.SetResponse(c, http.StatusInternalServerError, responses.SERVER_ERROR, err, nil)
			return
		}

		responses.SetResponse(c, http.StatusOK, responses.SUCCESS, nil, gin.H{
			"hits":               result.Hits,
			"estimatedTotalHits": result.EstimatedTotalHits,
			"page":               page,
			"limit":              limit,
			"processingTimeMs":   result.ProcessingTimeMs,
		})
	}
}

func (uc *UserController) handleLogout() gin.HandlerFunc {
	return func(c *gin.Context) {
		if sessionRaw, ok := c.Get("session"); ok {
			session := sessionRaw.(keelmodels.Session)
			session.IsLogin = false
			session.UserId = ""
			session.Email = ""
			_ = cache.GetCache().Set(cache.GetCacheContext(), session.SessionId+"_user_session", session.EncodeRedisData())
		}
		responses.SetResponse(c, http.StatusOK, responses.LOGOUT_SUCCESS, nil, nil)
	}
}
