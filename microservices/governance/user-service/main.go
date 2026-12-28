// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"time"

	_ "github.com/gblgo/contrib/observability/otel"
	_ "github.com/gblgo/contrib/observability/prometheus"
	"github.com/gblgo/gbl"
)

type User struct {
	ID        int64  `json:"id"`
	RequestID string `json:"requestId,omitempty"`
}

// Use ID 0 for a slow response and -1 for a retryable error.
// 用 ID 0 模拟慢响应，用 -1 模拟可重试的错误。
// @Get("/users/{id}")
func find(c *gbl.Context, id int64) User {
	switch id {
	case 0:
		select {
		case <-time.After(2 * time.Second):
		case <-c.Context().Done():
			return User{}
		}
	case -1:
		c.AbortWithStatusString(503, "try again")
	}
	return User{ID: id, RequestID: c.Header("X-Request-Id")}
}

func main() { gbl.Run() }
