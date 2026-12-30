package infra

import (
	"fmt"
	"strings"
	"sync"

	"github.com/casbin/casbin/v2"
	"github.com/casbin/casbin/v2/model"
	gormadapter "github.com/casbin/gorm-adapter/v3"
	"github.com/touwaeriol/StudyFlow/backend/internal/dto"
	"gorm.io/gorm"
)

const rbacModelText = `
[request_definition]
r = sub, obj, act

[policy_definition]
p = sub, obj, act

[role_definition]
g = _, _

[policy_effect]
e = some(where (p.eft == allow))

[matchers]
m = (g(r.sub, p.sub) || r.sub == p.sub) && (keyMatch2(r.obj, p.obj) || keyMatch(r.obj, p.obj)) && (r.act == p.act || p.act == "*")
`

type CasbinService struct {
	Enforcer *casbin.Enforcer
	mu       sync.RWMutex
}

func InitCasbin(db *gorm.DB) (*CasbinService, error) {
	adapter, err := gormadapter.NewAdapterByDB(db)
	if err != nil {
		return nil, fmt.Errorf("create casbin gorm adapter failed: %w", err)
	}
	m, err := model.NewModelFromString(rbacModelText)
	if err != nil {
		return nil, fmt.Errorf("parse casbin model failed: %w", err)
	}
	enforcer, err := casbin.NewEnforcer(m, adapter)
	if err != nil {
		return nil, fmt.Errorf("create casbin enforcer failed: %w", err)
	}
	if err := enforcer.LoadPolicy(); err != nil {
		return nil, fmt.Errorf("load casbin policy failed: %w", err)
	}

	svc := &CasbinService{Enforcer: enforcer}
	if err := svc.seedDefaultPolicies(); err != nil {
		return nil, err
	}
	return svc, nil
}

func (s *CasbinService) seedDefaultPolicies() error {
	defaults := [][]string{
		// Admin full access (admin console + previewing student endpoints)
		{"admin", "/api/v1/*", "*"},
		// Student scoped access
		{"student", "/api/v1/auth/*", "*"},
		{"student", "/api/v1/taxonomy/*", "GET"},
		{"student", "/api/v1/student/*", "*"},
		{"student", "/api/v1/mistakes*", "*"},
		{"student", "/api/v1/clusters/*", "GET"},
		{"student", "/api/v1/papers*", "GET"},
		{"student", "/api/v1/questions*", "GET"},
		{"student", "/api/v1/practice/*", "*"},
		{"student", "/api/v1/memory/*", "*"},
		{"student", "/api/v1/agent/*", "*"},
	}

	for _, rule := range defaults {
		has, err := s.Enforcer.HasPolicy(rule[0], rule[1], rule[2])
		if err != nil {
			return err
		}
		if !has {
			// Casbin Enforcer has AutoSave=true by default, persisting directly via adapter.AddPolicy
			if _, err := s.Enforcer.AddPolicy(rule[0], rule[1], rule[2]); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *CasbinService) Enforce(role, path, method string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Enforcer.Enforce(role, path, strings.ToUpper(method))
}

func (s *CasbinService) ListPolicies() []dto.CasbinPolicyDTO {
	s.mu.RLock()
	defer s.mu.RUnlock()
	raw, err := s.Enforcer.GetPolicy()
	if err != nil {
		return []dto.CasbinPolicyDTO{}
	}
	out := make([]dto.CasbinPolicyDTO, 0, len(raw))
	for _, p := range raw {
		if len(p) >= 3 {
			out = append(out, dto.CasbinPolicyDTO{
				Role:   p[0],
				Path:   p[1],
				Method: p[2],
			})
		}
	}
	return out
}

func (s *CasbinService) AddPolicy(role, path, method string) ([]dto.CasbinPolicyDTO, error) {
	s.mu.Lock()
	role = strings.TrimSpace(role)
	path = strings.TrimSpace(path)
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		method = "*"
	}
	_, err := s.Enforcer.AddPolicy(role, path, method)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return s.ListPolicies(), nil
}

func (s *CasbinService) RemovePolicy(role, path, method string) ([]dto.CasbinPolicyDTO, error) {
	role = strings.TrimSpace(role)
	path = strings.TrimSpace(path)
	method = strings.ToUpper(strings.TrimSpace(method))
	if role == "admin" && path == "/api/v1/*" && method == "*" {
		return nil, fmt.Errorf("禁止移除管理员核心根权限策略 (admin -> /api/v1/*)")
	}
	s.mu.Lock()
	_, err := s.Enforcer.RemovePolicy(role, path, method)
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return s.ListPolicies(), nil
}

func (s *CasbinService) PolicyCount() int {
	return len(s.ListPolicies())
}
