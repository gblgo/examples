// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"net/http"
	"time"

	_ "github.com/gblgo/cloud-alibaba/nacos"
	"github.com/gblgo/gbl"
)

type User struct {
	Id       int64  `json:"id"`
	Instance string `json:"instance"`
	Trace    string `json:"trace"`
}

// Return the instance and trace identifier so callers can verify discovery and propagation.
// 返回实例和追踪标识，方便调用方检查服务发现和请求头透传。
// @Get("/users/{id}")
func getUser(c *gbl.Context, id int64) User {
	switch id {
	case 0:
		c.AbortWithStatusJSON(http.StatusUnprocessableEntity, map[string]string{"code": "INVALID_USER"})
	case -1:
		select {
		case <-c.Context().Done():
			return User{}
		case <-time.After(2 * time.Second):
		}
	}
	return User{Id: id, Instance: c.Host(), Trace: c.Header("X-Trace-Id")}
}

func main() { gbl.Run() }
