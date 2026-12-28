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

// @Get("/users/{id}")
func user(c *gbl.Context, id int64) string {
	key := "gbl:demo:users:" + strconv.FormatInt(id, 10)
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
	return name
}

func main() { gbl.Run() }
