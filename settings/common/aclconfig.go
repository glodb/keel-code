package common

import (
	"sync"
	"time"

	"github.com/glodb/keel/settings/configmanager"
	configmodels "github.com/glodb/keel/settings/configmanager/configmodels"
	"github.com/glodb/keel/settings/utilsdatatypes"
)

// AclConfig holds the pre-built ACL, API-role, and open-API maps derived from
// the raw config map. Build it once at startup; middleware reads it read-only.
type AclConfig struct {
	// OpenApis maps API path → allowed HTTP methods (no auth required).
	OpenApis map[string]*utilsdatatypes.Set[string]
	// ApiRoles maps API path → set of roles that may call it.
	ApiRoles map[string]*utilsdatatypes.Set[string]
	// AllowedUnvalidatedApis maps API path → allowed HTTP methods for unvalidated sessions.
	AllowedUnvalidatedApis map[string]*utilsdatatypes.Set[string]
	// Acl maps role → (api path → allowed HTTP methods).
	Acl map[string]map[string]*utilsdatatypes.Set[string]
	// RateLimit is the fully initialised rate-limit config.
	RateLimit configmodels.RateLimitConfig
}

var getAclConfig = sync.OnceValue(func() *AclConfig {
	cfg := configmanager.GetInstance()
	ac := &AclConfig{
		OpenApis:               make(map[string]*utilsdatatypes.Set[string]),
		ApiRoles:               make(map[string]*utilsdatatypes.Set[string]),
		AllowedUnvalidatedApis: make(map[string]*utilsdatatypes.Set[string]),
		Acl:                    make(map[string]map[string]*utilsdatatypes.Set[string]),
	}

	// Build OpenApis and ApiRoles from "openApis": { "path": {"methods": [...], "roles": [...]} }
	if rawOpenApis, ok := cfg.GetMapOK("openApis"); ok {
		for path, v := range rawOpenApis {
			entry, ok := v.(map[string]interface{})
			if !ok {
				continue
			}
			if roles, ok := entry["roles"].([]interface{}); ok {
				roleSet := utilsdatatypes.NewSet[string]()
				for _, r := range roles {
					if s, ok := r.(string); ok {
						roleSet.Add(s)
					}
				}
				ac.ApiRoles[path] = roleSet
			}
			if methods, ok := entry["methods"].([]interface{}); ok {
				methodSet := utilsdatatypes.NewSet[string]()
				for _, m := range methods {
					if s, ok := m.(string); ok {
						methodSet.Add(s)
					}
				}
				ac.OpenApis[path] = methodSet
			}
		}
	}

	// Build AllowedUnvalidatedApis from "allowUnvalidatedApis": { "path": ["GET", ...] }
	if rawUnval, ok := cfg.GetMapOK("allowUnvalidatedApis"); ok {
		for path, v := range rawUnval {
			methods, ok := v.([]interface{})
			if !ok {
				continue
			}
			s := utilsdatatypes.NewSet[string]()
			for _, m := range methods {
				if str, ok := m.(string); ok {
					s.Add(str)
				}
			}
			ac.AllowedUnvalidatedApis[path] = s
		}
	}

	// Build Acl from "acl": { "role": { "path": ["GET", ...] } }
	if rawAcl, ok := cfg.GetMapOK("acl"); ok {
		for role, v := range rawAcl {
			pathMap, ok := v.(map[string]interface{})
			if !ok {
				continue
			}
			ac.Acl[role] = make(map[string]*utilsdatatypes.Set[string])
			for path, mv := range pathMap {
				methods, ok := mv.([]interface{})
				if !ok {
					continue
				}
				s := utilsdatatypes.NewSet[string]()
				for _, m := range methods {
					if str, ok := m.(string); ok {
						s.Add(str)
					}
				}
				ac.Acl[role][path] = s
			}
		}
	}

	// Build RateLimit from "rateLimit" map.
	if rl, ok := cfg.GetMapOK("rateLimit"); ok {
		if enabled, ok := rl["enabled"].(bool); ok {
			ac.RateLimit.Enabled = enabled
		}
		if windowData, ok := rl["windowData"].(string); ok {
			ac.RateLimit.WindowData = windowData
			if d, err := time.ParseDuration(windowData); err == nil {
				ac.RateLimit.Window = d
			} else {
				ac.RateLimit.Window = 60 * time.Second
			}
		} else {
			ac.RateLimit.Window = 60 * time.Second
		}
		if maxReq, ok := rl["maxRequests"].(float64); ok {
			ac.RateLimit.MaxRequests = int(maxReq)
		}
		if keyPrefix, ok := rl["keyPrefix"].(string); ok {
			ac.RateLimit.KeyPrefix = keyPrefix
		}
		if skipPaths, ok := rl["skipPaths"].([]interface{}); ok {
			for _, p := range skipPaths {
				if s, ok := p.(string); ok {
					ac.RateLimit.SkipPaths = append(ac.RateLimit.SkipPaths, s)
				}
			}
		}
		if skipMethods, ok := rl["skipMethods"].([]interface{}); ok {
			for _, m := range skipMethods {
				if s, ok := m.(string); ok {
					ac.RateLimit.SkipMethods = append(ac.RateLimit.SkipMethods, s)
				}
			}
		}
	}
	ac.RateLimit.Init()

	return ac
})

// GetAclConfig returns the singleton ACL configuration built from the raw config map.
func GetAclConfig() *AclConfig {
	return getAclConfig()
}
