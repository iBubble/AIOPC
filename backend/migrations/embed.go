package migrations

import "embed"

// FS 内嵌所有 SQL 迁移脚本，支持单二进制零外部依赖自动建表。
//
//go:embed *.sql
var FS embed.FS
