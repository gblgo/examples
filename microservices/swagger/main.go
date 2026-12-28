// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	_ "github.com/gblgo/contrib/swagger"
	"github.com/gblgo/gbl"
)

// Field descriptions and typed examples do not require json tags.
// 字段说明和示例值都不依赖 json 标签。
type Quote struct {
	Sku      string `doc:"商品编码" example:"tea"`
	Quantity int    `doc:"商品数量" example:"2"`
}

type User struct {
	Id       int64  `doc:"用户编号" example:"1001"`
	Username string `doc:"用户名" example:"张三"`
	Active   bool   `doc:"是否启用" example:"true"`
}

// @Operation("查询商品")
// @Description("按商品编号和语言查询商品。")
// @Tag("商品")
// @Param("id", "商品编号", "42")
// @Param("locale", "语言", "zh")
// @Response(200, "查询成功")
// @Get("/products/:id")
func product(id int64, locale string) map[string]any {
	// The path supplies id and the query string supplies locale.
	// id 来自路径，locale 来自查询字符串。
	return map[string]any{"id": id, "locale": locale}
}

// @Operation("预览报价")
// @Tag("商品")
// @Param("quantity", "本次报价的商品数量")
// @Response(400, "请求体格式错误")
// @Post("/quotes")
func quote(input Quote) map[string]any {
	return map[string]any{"sku": input.Sku, "quantity": input.Quantity}
}

// @Operation("预览用户")
// @Tag("用户")
// @Post("/users/preview")
func preview(input User) User {
	// Echo the input without persisting the user.
	// 直接返回解析后的用户，不写入数据库。
	return input
}

// @Hidden
// @Get("/health")
func health() string { return "ok" }

func main() { gbl.Run() }
