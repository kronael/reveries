package common

import (
	"math"
	"reflect"
	"sync"
)

type LRUCache[V any, K ~string] struct {
	keyFn     func(V) K
	loadCache func(V, func(error, V))
	lruSize   int
	cache     map[K]V
	keys      []K
	mutex     sync.Mutex
}

func NewLRUCache[V any, K ~string](
	keyFn func(V) K,
	loadCache func(V, func(error, V)),
	lruSize int,
) *LRUCache[V, K] {
	return &LRUCache[V, K]{
		keyFn: keyFn, loadCache: loadCache, lruSize: lruSize,
		cache: make(map[K]V),
	}
}

func (cache *LRUCache[V, K]) GetItem(item V, callback func(error, V)) {
	key := cache.keyFn(item)
	cache.mutex.Lock()
	if data, ok := cache.cache[key]; ok && jsTruthy(data) {
		cache.update(key)
		cache.mutex.Unlock()
		callback(nil, data)
		return
	}
	cache.mutex.Unlock()
	cache.loadCache(item, func(err error, data V) {
		if err != nil {
			var zero V
			callback(err, zero)
			return
		}
		cache.mutex.Lock()
		cache.cache[key] = data
		cache.update(key)
		cache.mutex.Unlock()
		callback(nil, data)
	})
}

func (cache *LRUCache[V, K]) Clear() {
	cache.mutex.Lock()
	defer cache.mutex.Unlock()
	clear(cache.cache)
	cache.keys = cache.keys[:0]
}

func (cache *LRUCache[V, K]) update(key K) {
	index := -1
	for i, candidate := range cache.keys {
		if candidate == key {
			index = i
			break
		}
	}
	if index > 0 {
		cache.keys = append(cache.keys[:index], cache.keys[index+1:]...)
	} else if index < 0 && len(cache.keys) >= cache.lruSize && len(cache.keys) > 0 {
		drop := cache.keys[len(cache.keys)-1]
		cache.keys = cache.keys[:len(cache.keys)-1]
		delete(cache.cache, drop)
	}
	if index != 0 {
		cache.keys = append([]K{key}, cache.keys...)
	}
}

func jsTruthy(value any) bool {
	if value == nil {
		return false
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Bool:
		return reflected.Bool()
	case reflect.String:
		return reflected.Len() != 0
	case reflect.Float32, reflect.Float64:
		number := reflected.Float()
		return number != 0 && !math.IsNaN(number)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return reflected.Int() != 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return reflected.Uint() != 0
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map,
		reflect.Pointer, reflect.Slice:
		return !reflected.IsNil()
	default:
		return true
	}
}
