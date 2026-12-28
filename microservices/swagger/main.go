// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	_ "github.com/gblgo/contrib/swagger"
	"github.com/gblgo/gbl"
)

// JSON tags define field names in both the HTTP body and the OpenAPI schema.
// JSON 标签同时决定 HTTP 消息体与 OpenAPI 模型中的字段名。
type Quote struct {
	SKU      string `json:"sku"`
	Quantity int    `json:"quantity"`
}

// @Get("/products/:id")
func product(id int64, locale string) map[string]any {
	// The route supplies id and the query string supplies locale.
	// id 从路由路径读取，locale 从查询字符串读取。
	return map[string]any{"id": id, "locale": locale}
}

// @Post("/quotes")
func quote(input Quote) Quote { return input }

func main() { gbl.Run() }
