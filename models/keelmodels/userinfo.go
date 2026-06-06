package keelmodels

import (
	"time"

	"github.com/bytedance/sonic"
)

// UserStatus represents the lifecycle state of a user account.
type UserStatus string

const (
	UserStatusActive   UserStatus = "active"
	UserStatusInactive UserStatus = "inactive"
	UserStatusBanned   UserStatus = "banned"
)

// UserRole represents the permission level of a user.
type UserRole string

const (
	UserRoleAdmin     UserRole = "admin"
	UserRoleModerator UserRole = "moderator"
	UserRoleUser      UserRole = "user"
)

type UserInfo struct {
	// --- identity ---
	SessionId string `json:"sessionId" bson:"-"`
	UserId    string `json:"userId"    bson:"userId"`
	Name      string `json:"name"      bson:"name"`
	Email     string `json:"email"     bson:"email"`
	UserName  string `json:"userName"  bson:"userName"`
	Phone     string `json:"phone"     bson:"phone"`
	Password  string `json:"password,omitempty" bson:"password"`

	// --- account state ---
	Status        UserStatus `json:"status"        bson:"status"`
	Role          UserRole   `json:"role"          bson:"role"`
	IsVerified    bool       `json:"isVerified"    bson:"isVerified"`
	EmailVerified bool       `json:"emailVerified" bson:"emailVerified"`
	PhoneVerified bool       `json:"phoneVerified" bson:"phoneVerified"`

	// --- profile ---
	About       string `json:"about"       bson:"about"`
	AvatarUrl   string `json:"avatarUrl"   bson:"avatarUrl"`
	DateOfBirth int64  `json:"dateOfBirth" bson:"dateOfBirth"`
	Gender      string `json:"gender"      bson:"gender"`
	Language    string `json:"language"    bson:"language"`
	Timezone    string `json:"timezone"    bson:"timezone"`

	// --- location ---
	UserLat     float64 `json:"userLat"     bson:"userLat"`
	UserLng     float64 `json:"userLng"     bson:"userLng"`
	UserAddress string  `json:"userAddress" bson:"userAddress"`
	UserCity    string  `json:"userCity"    bson:"userCity"`
	UserCountry string  `json:"userCountry" bson:"userCountry"`
	UserRadius  int     `json:"userRadius"  bson:"userRadius"`

	// --- timestamps ---
	LastLoginAt int64 `json:"lastLoginAt" bson:"lastLoginAt"`
	CreatedAt   int64 `json:"createdAt"   bson:"createdAt"`
	UpdatedAt   int64 `json:"updatedAt"   bson:"updatedAt"`
	DeletedAt   int64 `json:"deletedAt"   bson:"deletedAt"`
	IsDeleted   bool  `json:"isDeleted"   bson:"isDeleted"`
}

func (ui *UserInfo) GetQuery() map[string]interface{} {
	return map[string]interface{}{"userId": ui.UserId}
}

func (ui *UserInfo) GetUpdate() map[string]interface{} {
	return map[string]interface{}{
		"name":          ui.Name,
		"email":         ui.Email,
		"userName":      ui.UserName,
		"phone":         ui.Phone,
		"password":      ui.Password,
		"status":        ui.Status,
		"role":          ui.Role,
		"isVerified":    ui.IsVerified,
		"emailVerified": ui.EmailVerified,
		"phoneVerified": ui.PhoneVerified,
		"about":         ui.About,
		"avatarUrl":     ui.AvatarUrl,
		"dateOfBirth":   ui.DateOfBirth,
		"gender":        ui.Gender,
		"language":      ui.Language,
		"timezone":      ui.Timezone,
		"userLat":       ui.UserLat,
		"userLng":       ui.UserLng,
		"userAddress":   ui.UserAddress,
		"userCity":      ui.UserCity,
		"userCountry":   ui.UserCountry,
		"userRadius":    ui.UserRadius,
		"lastLoginAt":   ui.LastLoginAt,
		"updatedAt":     time.Now().Unix(),
	}
}

func (ui *UserInfo) MapData(data map[string]interface{}) {
	str := func(m map[string]interface{}, key string) string {
		if v, ok := m[key]; ok {
			if s, ok := v.(string); ok {
				return s
			}
		}
		return ""
	}
	i64 := func(m map[string]interface{}, key string) int64 {
		if v, ok := m[key]; ok {
			switch n := v.(type) {
			case int64:
				return n
			case float64:
				return int64(n)
			}
		}
		return 0
	}
	boolVal := func(m map[string]interface{}, key string) bool {
		if v, ok := m[key]; ok {
			if b, ok := v.(bool); ok {
				return b
			}
		}
		return false
	}

	ui.UserId        = str(data, "userId")
	ui.Name          = str(data, "name")
	ui.Email         = str(data, "email")
	ui.UserName      = str(data, "userName")
	ui.Phone         = str(data, "phone")
	ui.Password      = str(data, "password")
	ui.Status        = UserStatus(str(data, "status"))
	ui.Role          = UserRole(str(data, "role"))
	ui.IsVerified    = boolVal(data, "isVerified")
	ui.EmailVerified = boolVal(data, "emailVerified")
	ui.PhoneVerified = boolVal(data, "phoneVerified")
	ui.About         = str(data, "about")
	ui.AvatarUrl     = str(data, "avatarUrl")
	ui.DateOfBirth   = i64(data, "dateOfBirth")
	ui.Gender        = str(data, "gender")
	ui.Language      = str(data, "language")
	ui.Timezone      = str(data, "timezone")
	ui.UserAddress   = str(data, "userAddress")
	ui.UserCity      = str(data, "userCity")
	ui.UserCountry   = str(data, "userCountry")
	ui.LastLoginAt   = i64(data, "lastLoginAt")
	ui.CreatedAt     = i64(data, "createdAt")
	ui.UpdatedAt     = i64(data, "updatedAt")
	ui.IsDeleted     = boolVal(data, "isDeleted")
	ui.DeletedAt     = i64(data, "deletedAt")
	if v, ok := data["userLat"]; ok {
		if f, ok := v.(float64); ok {
			ui.UserLat = f
		}
	}
	if v, ok := data["userLng"]; ok {
		if f, ok := v.(float64); ok {
			ui.UserLng = f
		}
	}
	if v, ok := data["userRadius"]; ok {
		switch n := v.(type) {
		case int:
			ui.UserRadius = n
		case float64:
			ui.UserRadius = int(n)
		}
	}
}

func (ui *UserInfo) CleanUp() {
	ui.Password = ""
}

func (ts *UserInfo) EncodeRedisData() []byte {
	buf, _ := sonic.Marshal(ts)
	return buf
}

func (ts *UserInfo) DecodeRedisData(data []byte) {
	sonic.Unmarshal(data, &ts)
}
