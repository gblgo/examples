// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"context"
	"errors"
	"net/http"
	"time"

	_ "github.com/gblgo/cloud-alibaba/nacos"
	"github.com/gblgo/cloud/client"
	"github.com/gblgo/gbl"
)

type User struct {
	Id       int64  `json:"id"`
	Instance string `json:"instance"`
	Trace    string `json:"trace"`
}

// Use the registered service name so discovery can select an instance.
// 通过注册的服务名调用，让服务发现组件选择实例。
// @Client("user-service")
type UserClient interface {
	// @Get("/users/{id}")
	GetUser(id int64) (*User, error)
}

var users UserClient

// @Client("spring-cloud-service")
type SpringClient interface {
	// @Get("/users/{id}")
	GetUser(ctx context.Context, id int64) (*User, error)
}

var spring SpringClient

// Forward the trace identifier across both Go and Java calls.
// 调用 Go 和 Java 服务时都透传追踪标识。
// @BeforeRequest
func beforeRequest(in http.Header, out *client.Request) error {
	if trace := in.Get("X-Trace-Id"); trace != "" {
		out.Header.Set("X-Trace-Id", trace)
	}
	return nil
}

// @Get("/orders/{id}/user")
func orderUser(c *gbl.Context, id int64) *User {
	user, err := loadUser(id)
	if err != nil {
		c.AbortWithStatusString(http.StatusServiceUnavailable, "user service unavailable")
	}
	return user
}

func loadUser(id int64) (*User, error) {
	return users.GetUser(id)
}

// @Get("/interop/{id}")
func callSpring(c *gbl.Context, id int64) *User {
	ctx, cancel := context.WithTimeout(c.Context(), 800*time.Millisecond)
	defer cancel()
	user, err := spring.GetUser(ctx, id)
	if err == nil {
		return user
	}
	var status *client.StatusError
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		c.AbortWithStatusJSON(http.StatusGatewayTimeout, map[string]string{"code": "UPSTREAM_TIMEOUT"})
	case errors.As(err, &status) && status.StatusCode == http.StatusUnprocessableEntity:
		c.AbortWithStatusJSON(status.StatusCode, map[string]string{"code": "INVALID_USER"})
	default:
		c.AbortWithStatusJSON(http.StatusBadGateway, map[string]string{"code": "UPSTREAM_ERROR"})
	}
	return nil
}

func main() { gbl.Run() }
