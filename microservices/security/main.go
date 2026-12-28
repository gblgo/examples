// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"crypto/subtle"
	"net"
	"os"

	_ "github.com/gblgo/contrib/security/casbin"
	"github.com/gblgo/contrib/security/jwt"
	"github.com/gblgo/gbl"
)

type Credentials struct {
	User     string `json:"user"`
	Password string `json:"password"`
}

type Token struct {
	Token string `json:"token"`
}

type Order struct {
	ID     int64  `json:"id"`
	Reader string `json:"reader"`
}

// @Post("/login")
func login(c *gbl.Context, in Credentials) Token {
	// Only the two demo accounts can sign in. Unset passwords disable the account.
	// 仅允许两个示例账号登录，未设置密码的账号无法使用。
	var expected string
	switch in.User {
	case "alice":
		expected = os.Getenv("DEMO_ALICE_PASSWORD")
	case "bob":
		expected = os.Getenv("DEMO_BOB_PASSWORD")
	}
	if expected == "" || subtle.ConstantTimeCompare([]byte(in.Password), []byte(expected)) != 1 {
		c.AbortWithStatusString(401, "invalid credentials")
		return Token{}
	}
	token, err := jwt.Sign(in.User)
	if err != nil {
		c.AbortWithStatusString(500, "token issuance failed")
		return Token{}
	}
	return Token{Token: token}
}

// @Get("/orders/:id")
func order(id int64) Order {
	// Casbin has already checked this subject against the route and method.
	// 进入这里时，Casbin 已按路由和请求方法检查过该用户的权限。
	return Order{ID: id, Reader: jwt.Subject()}
}

// Limit the demo to direct loopback requests. Do not put it behind a proxy.
// 示例仅允许本机回环直连，请勿通过反向代理对外暴露。
func localOnly(c *gbl.Context) {
	host, _, err := net.SplitHostPort(c.RemoteAddr())
	if err != nil || !net.ParseIP(host).IsLoopback() {
		c.AbortWithStatusString(403, "local demo only")
	}
}

func main() {
	gbl.Use(localOnly)
	gbl.Run()
}
