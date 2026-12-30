// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/gblgo/contrib/cache/redis"
	"github.com/gblgo/gbl"
)

// Keep the example's keys separate from application data.
// 示例键使用独立前缀，避免混入业务数据。
func userKey(id int64) string {
	return "gbl:demo:users:" + strconv.FormatInt(id, 10)
}

// @Get("/users/{id}")
func user(c *gbl.Context, id int64) string {
	// Get follows the selected read policy. Set always writes to a primary.
	// Get 遵循配置的读取策略，Set 始终写主节点。
	key := userKey(id)
	cached, err := redis.Get(key)
	if err == nil {
		return cached
	}
	// Only a cache miss should trigger a refill.
	// 仅在缓存未命中时回填，单独处理连接等其他错误。
	if !errors.Is(err, redis.Nil) {
		c.AbortWithStatusString(http.StatusServiceUnavailable, "cache unavailable")
	}
	name := "user-" + strconv.FormatInt(id, 10)
	if err := redis.Set(key, name, time.Minute); err != nil {
		c.AbortWithStatusString(http.StatusServiceUnavailable, "cache unavailable")
	}
	gbl.Info("Redis cache filled", "userId", id)
	return name
}

// @Get("/users/{id}/primary")
func primary(c *gbl.Context, id int64) string {
	// Check the primary immediately after a write or deletion without refilling.
	// 写入或删除后立即查主节点，未命中时不回填。
	value, err := redis.GetPrimary(userKey(id))
	if errors.Is(err, redis.Nil) {
		c.AbortWithStatusString(http.StatusNotFound, "cache miss")
	}
	if err != nil {
		c.AbortWithStatusString(http.StatusServiceUnavailable, "cache unavailable")
	}
	return value
}

// @Delete("/users/{id}")
func evict(c *gbl.Context, id int64) string {
	// Delete only the example's cache entry and return the removal count.
	// 仅删除示例缓存，返回实际删除的键数。
	n, err := redis.Del(userKey(id))
	if err != nil {
		c.AbortWithStatusString(http.StatusServiceUnavailable, "cache unavailable")
	}
	return strconv.FormatInt(n, 10)
}

func main() { gbl.Run() }
