// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	_ "github.com/gblgo/cloud/client"
	"github.com/gblgo/gbl"
)

type Stock struct {
	ID        int64 `json:"id"`
	Available int   `json:"available"`
}

// @Client("inventory")
type Inventory interface {
	// @Get("/stock/{id}")
	Get(id int64) (*Stock, error)
}

var inventory Inventory

// @Get("/orders/{id}")
func order(c *gbl.Context, id int64) *Stock {
	// Set the first breakpoint on the client call, then continue into inventory.
	// 在下一行的客户端调用处设置第一个断点，再继续执行到库存服务。
	item, err := inventory.Get(id)
	if err != nil {
		c.AbortWithStatusString(502, "inventory unavailable")
		return nil
	}
	return item
}

func main() { gbl.Run() }
