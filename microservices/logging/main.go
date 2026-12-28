// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	_ "github.com/gblgo/contrib/logging/zap"
	"github.com/gblgo/gbl"
)

// @Get("/orders/{id}")
func order(id int64) string {
	// Named fields let the logger redact email without hiding the order identifier.
	// 使用独立字段记录邮箱和订单编号，方便日志组件只对邮箱脱敏。
	gbl.Info("Order requested", "orderId", id, "email", "reader@example.invalid")
	return "ok"
}

func main() { gbl.Run() }
