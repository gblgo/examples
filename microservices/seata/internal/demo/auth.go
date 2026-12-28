// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package demo

import (
	"errors"
	"strings"

	"github.com/gblgo/gbl/boot/config"
)

// Header carries the service credential separately from the transaction identifier.
// Header 指定服务凭据的请求头，凭据和事务标识分开传递。
const Header = "X-Branch-Token"

// Token reads the shared credential from the latest validated configuration.
// Token 从最新通过校验的配置中读取共享凭据。
var Token = config.Bind("business.branch-token", func(value string) error {
	if len(value) < 24 || strings.TrimSpace(value) != value {
		return errors.New("set GBL_BUSINESS_BRANCH_TOKEN to a random service credential of at least 24 characters")
	}
	return nil
})
