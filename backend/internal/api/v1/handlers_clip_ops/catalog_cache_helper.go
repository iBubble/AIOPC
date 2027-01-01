package handlers_clip_ops

import (
	"os"
	"sync"
)

const maxCatalogCacheEntries = 64

type catalogCacheItem struct {
	mtime int64
	size  int64
	data  any
}

var catalogFileCache = struct {
	sync.RWMutex
	entries map[string]catalogCacheItem
	order   []string
}{
	entries: make(map[string]catalogCacheItem, 16),
}

// loadCachedCatalog 读取并解析静态目录 JSON 文件，基于文件 mtime 与 size 维护读写锁缓存，消除高并发重复读盘与反序列化开销。
func loadCachedCatalog[T any](path string, parser func([]byte) (T, bool)) (T, bool) {
	var zero T
	if path == "" {
		return zero, false
	}
	st, err := os.Stat(path)
	if err != nil || st.IsDir() {
		return zero, false
	}
	mtime := st.ModTime().UnixNano()
	size := st.Size()

	catalogFileCache.RLock()
	if item, ok := catalogFileCache.entries[path]; ok && item.mtime == mtime && item.size == size {
		if typed, typeOK := item.data.(T); typeOK {
			catalogFileCache.RUnlock()
			return typed, true
		}
	}
	catalogFileCache.RUnlock()

	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return zero, false
	}
	parsed, ok := parser(raw)
	if !ok {
		return zero, false
	}

	catalogFileCache.Lock()
	if _, exists := catalogFileCache.entries[path]; !exists {
		if len(catalogFileCache.order) >= maxCatalogCacheEntries {
			evict := catalogFileCache.order[0]
			catalogFileCache.order = catalogFileCache.order[1:]
			delete(catalogFileCache.entries, evict)
		}
		catalogFileCache.order = append(catalogFileCache.order, path)
	}
	catalogFileCache.entries[path] = catalogCacheItem{mtime: mtime, size: size, data: parsed}
	catalogFileCache.Unlock()
	return parsed, true
}

// cloneStringAnyMap 对静态目录缓存返回的单条记录做浅拷贝，防止调用方就地修改字段污染全局缓存。
func cloneStringAnyMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	cp := make(map[string]any, len(src)+2)
	for k, v := range src {
		cp[k] = v
	}
	return cp
}
