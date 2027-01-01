package handlers_avatar_audio

import (
	"os"
	"sync"
)

const maxAvatarCatalogCacheEntries = 64

type avatarCatalogCacheItem struct {
	mtime int64
	size  int64
	data  any
}

var avatarCatalogFileCache = struct {
	sync.RWMutex
	entries map[string]avatarCatalogCacheItem
	order   []string
}{
	entries: make(map[string]avatarCatalogCacheItem, 16),
}

// loadCachedAvatarCatalog 基于文件 mtime 与 size 使用读写锁缓存静态 JSON 目录，消除重复读盘与反序列化开销。
func loadCachedAvatarCatalog[T any](path string, parser func([]byte) (T, bool)) (T, bool) {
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

	avatarCatalogFileCache.RLock()
	if item, ok := avatarCatalogFileCache.entries[path]; ok && item.mtime == mtime && item.size == size {
		if typed, typeOK := item.data.(T); typeOK {
			avatarCatalogFileCache.RUnlock()
			return typed, true
		}
	}
	avatarCatalogFileCache.RUnlock()

	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return zero, false
	}
	parsed, ok := parser(raw)
	if !ok {
		return zero, false
	}

	avatarCatalogFileCache.Lock()
	if _, exists := avatarCatalogFileCache.entries[path]; !exists {
		if len(avatarCatalogFileCache.order) >= maxAvatarCatalogCacheEntries {
			evict := avatarCatalogFileCache.order[0]
			avatarCatalogFileCache.order = avatarCatalogFileCache.order[1:]
			delete(avatarCatalogFileCache.entries, evict)
		}
		avatarCatalogFileCache.order = append(avatarCatalogFileCache.order, path)
	}
	avatarCatalogFileCache.entries[path] = avatarCatalogCacheItem{mtime: mtime, size: size, data: parsed}
	avatarCatalogFileCache.Unlock()
	return parsed, true
}
