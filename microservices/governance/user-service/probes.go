// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build gbl_deploy

package main

import (
	"context"
	"net/http"
	"time"

	"github.com/gblgo/gbl"
	"github.com/gblgo/gbl/boot"
)

// A dependency outage should not trigger a liveness restart.
// 依赖不可用时，存活探针仍应成功，避免触发服务重启。
// @Get("/livez")
func live() string { return "ok" }

// @Get("/readyz")
func ready(c *gbl.Context) string {
	ctx, cancel := context.WithTimeout(c.Context(), time.Second)
	defer cancel()
	if _, ready, err := boot.Health(ctx); err != nil || !ready {
		c.AbortWithStatusString(http.StatusServiceUnavailable, "not ready")
	}
	return "ready"
}
