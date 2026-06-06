package common

import (
	"fmt"
	"sync"

	"keel-code/models/keelmodels"

	"github.com/glodb/keel/settings/cachesettings/cache"
)

type Common struct {
}

var getInstance = sync.OnceValue(func() *Common {
	instance := &Common{}
	return instance
})

// Singleton. Returns a single object of Utils
func GetInstance() *Common {
	return getInstance()
}

func (u *Common) versionOrdinal(version string) string {
	// ISO/IEC 14651:2011
	const maxByte = 1<<8 - 1
	vo := make([]byte, 0, len(version)+8)
	j := -1
	for i := 0; i < len(version); i++ {
		b := version[i]
		if '0' > b || b > '9' {
			vo = append(vo, b)
			j = -1
			continue
		}
		if j == -1 {
			vo = append(vo, 0x00)
			j = len(vo) - 1
		}
		if vo[j] == 1 && vo[j+1] == '0' {
			vo[j+1] = b
			continue
		}
		if vo[j]+1 > maxByte {
			return ""
		}
		vo = append(vo, b)
		vo[j]++
	}
	return string(vo)
}

func (u *Common) CompareVersions(savedVersion, passedVersion string) bool {
	if savedVersion == "" {
		return true
	}

	latestVersion, appVersion := u.versionOrdinal(savedVersion), u.versionOrdinal(passedVersion)
	return appVersion >= latestVersion
}

func (u *Common) GetUserInfoFromCache(uiVal any, ok bool) (keelmodels.UserInfo, error) {
	var userInfo keelmodels.UserInfo
	if ui, ok2 := uiVal.(keelmodels.UserInfo); ok2 {
		userInfo = ui
	} else {
		// responses.SetResponse(c, http.StatusUnauthorized, responses.USER_NOT_LOGGED_IN, "unable to determine user from context", nil)
		return userInfo, fmt.Errorf("unable to determine user from context")
	}

	return userInfo, nil
}

// GetUserInfoFromCache gets user info from cache
func (cs *Common) GetUserInfoFromUserId(userId string) (*keelmodels.UserInfo, error) {
	userData, err := cache.GetCache().Get(cache.GetCacheContext(), fmt.Sprintf("%s_user_info", userId))
	if err != nil {
		return nil, err
	}
	if len(userData) == 0 {
		return nil, fmt.Errorf("user info not found in cache")
	}

	var userInfo keelmodels.UserInfo
	userInfo.DecodeRedisData(userData)
	return &userInfo, nil
}

func (u *Common) UpdateUserInfo(userInfo *keelmodels.UserInfo) error {
	cache.GetCache().Set(cache.GetCacheContext(), fmt.Sprintf("%s_user_info", userInfo.UserId), userInfo.EncodeRedisData())
	return nil
}
