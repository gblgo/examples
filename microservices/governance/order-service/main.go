// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"context"
	"errors"
	"net/http"
	"sync"

	_ "github.com/gblgo/cloud-alibaba/nacos"
	_ "github.com/gblgo/cloud-alibaba/sentinel"
	"github.com/gblgo/cloud/client"
	_ "github.com/gblgo/contrib/observability/otel"
	_ "github.com/gblgo/contrib/observability/prometheus"
	"github.com/gblgo/gbl"
)

type User struct {
	ID        int64  `json:"id"`
	RequestID string `json:"requestId,omitempty"`
	Degraded  bool   `json:"degraded,omitempty"`
}

// @Client("user-service")
type UserClient interface {
	// @Get("/users/{id}")
	GetUser(id int64) (*User, error)
}

var users UserClient

// @BeforeRequest
func forwardID(in http.Header, out *client.Request) error {
	if id := in.Get("X-Request-Id"); id != "" {
		out.Header.Set("X-Request-Id", id)
	}
	return nil
}

func lookup(id int64) (*User, error) { return users.GetUser(id) }

func result(c *gbl.Context, id int64, u *User, err error) *User {
	switch {
	case err == nil:
		return u
	case errors.Is(err, client.ErrCircuitOpen):
		return &User{ID: id, Degraded: true}
	case errors.Is(err, context.DeadlineExceeded):
		c.AbortWithStatusString(504, "user timeout")
	default:
		c.AbortWithStatusString(502, "user unavailable")
	}
	return nil
}

// @Get("/orders/{id}/user")
func order(c *gbl.Context, id int64) *User {
	u, err := lookup(id)
	return result(c, id, u, err)
}

// Wait for the worker before writing the HTTP response.
// 等待工作协程结束后再写入 HTTP 响应。
// @Get("/async/{id}")
func async(c *gbl.Context, id int64) *User {
	var wg sync.WaitGroup
	var u *User
	var err error
	wg.Go(func() { u, err = lookup(id) })
	wg.Wait()
	return result(c, id, u, err)
}

// @Get("/limited/{id}")
func limited(id int64) int64 { return id }

func main() { gbl.Run() }
