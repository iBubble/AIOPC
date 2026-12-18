package handlers_admin

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/ai-opc/opc-server/internal/api/common"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// resHasDB 判断数据库连接池是否已就绪。
func resHasDB(d *common.Deps) bool {
	return d != nil && d.DB != nil && d.DB.Pool != nil
}

// resRequireDB 校验数据库可用性，不可用时返回 50301 降级错误。
func resRequireDB(w http.ResponseWriter, d *common.Deps) bool {
	if resHasDB(d) {
		return true
	}
	common.Error(w, http.StatusServiceUnavailable, common.CodeUnavailable, "数据库未连接，当前处于只读降级模式")
	return false
}

// resParsePagination 复用公共分页提取逻辑。
func resParsePagination(r *http.Request) (int, int) {
	return common.ParsePagination(r)
}

// resStr 将任意基础值安全转为去首尾空格的字符串。
func resStr(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

// resFirstStr 从 map 中按候选键依次提取第一个非空字符串。
func resFirstStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s := resStr(m[k]); s != "" {
			return s
		}
	}
	return ""
}

// resJSONOr 安全反序列化 JSONB 字节切片，失败或空时返回默认值。
func resJSONOr[T any](raw []byte, fallback T) T {
	if len(raw) == 0 {
		return fallback
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		return fallback
	}
	return out
}

// resMarshalJSON 安全序列化任意对象为 JSON 字符串。
func resMarshalJSON(v any, fallback string) string {
	if v == nil {
		return fallback
	}
	raw, err := json.Marshal(v)
	if err != nil || len(raw) == 0 || string(raw) == "null" {
		return fallback
	}
	return string(raw)
}

// resNormStaticURL 将磁盘相对资源路径标准化为浏览器可访问 URL。
func resNormStaticURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "/") {
		return s
	}
	if strings.HasPrefix(s, "output/") {
		return "/" + s
	}
	return "/output/" + strings.TrimLeft(s, "/")
}

// resSlicePage 对内存切片进行安全分页截取。
func resSlicePage[T any](items []T, page, size int) ([]T, int64) {
	total := int64(len(items))
	start := (page - 1) * size
	if start > len(items) {
		start = len(items)
	}
	end := start + size
	if end > len(items) {
		end = len(items)
	}
	return items[start:end], total
}

// resResolveAssetFile 按多候选目录定位 assets 下只读种子 JSON 文件。
func resResolveAssetFile(d *common.Deps, subDir, fileName string) string {
	candidates := []string{}
	if d != nil && d.Config != nil && d.Config.AssetsDir != "" {
		candidates = append(candidates, filepath.Join(d.Config.AssetsDir, subDir, fileName))
	}
	candidates = append(candidates,
		filepath.Join("assets", subDir, fileName),
		filepath.Join("..", "assets", subDir, fileName),
		filepath.Join("..", "..", "..", "..", "assets", subDir, fileName),
		filepath.Join("..", "..", "..", "..", "..", "assets", subDir, fileName),
	)
	for _, p := range candidates {
		clean := filepath.Clean(p)
		if st, err := os.Stat(clean); err == nil && !st.IsDir() {
			return clean
		}
	}
	return ""
}

// resIsNoRows 判断是否 PostgreSQL 未命中记录错误。
func resIsNoRows(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}

// resIsUniqueErr 判断是否 PostgreSQL 唯一索引冲突错误 (23505)。
func resIsUniqueErr(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
