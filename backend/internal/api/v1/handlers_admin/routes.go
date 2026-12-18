package handlers_admin

import (
	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/go-chi/chi/v5"
)

// RegisterRoutes 注册企业级管理后台全部接口路由（最小骨架，待 Wave 2 实现填充）。
func RegisterRoutes(r chi.Router, d *common.Deps) {
	// 最小占位实现：Wave 2 将在此挂载 /admin/* 管理端接口与细粒度 RBAC 权限校验
}
