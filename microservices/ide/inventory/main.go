// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"github.com/gblgo/gbl"
	_ "github.com/gblgo/gbl/boot"
)

type Stock struct {
	Id        int64 `json:"id"`
	Available int   `json:"available"`
}

// @Get("/stock/{id}")
func stock(id int64) Stock {
	// Set the second breakpoint here to inspect the identifier sent by orders.
	// 在下一行设置第二个断点，查看订单服务传来的编号。
	return Stock{Id: id, Available: 12}
}

func main() { gbl.Run() }
