// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"crypto/subtle"
	"errors"

	"github.com/gblgo/cloud-alibaba/seata"
	"github.com/gblgo/examples/microservices/seata/internal/demo"
	"github.com/gblgo/examples/microservices/seata/nacos/internal/shop"
	"github.com/gblgo/gbl"
	"github.com/gblgo/gbl/boot/config"
)

type Settings struct {
	Warehouse string `json:"warehouse"`
}

// Apply inventory settings only after validation succeeds.
// 库存配置通过校验后才生效。
var settings = config.Bind("business.inventory", func(s Settings) error {
	if s.Warehouse == "" {
		return errors.New("warehouse is required")
	}
	return nil
})

// @Mapper
type StockMapper interface {
	// @Select("SELECT available FROM gbl_nacos_stock WHERE id = @id")
	Available(id int64) (*int, error)
	// @Update("UPDATE gbl_nacos_stock SET available = available - @quantity WHERE id = @id AND available >= @quantity")
	Deduct(id int64, quantity int) (int64, error)
}

var stock StockMapper
var insufficient = errors.New("insufficient stock")

func available() (int, error) {
	n, err := stock.Available(1)
	if err != nil {
		return 0, err
	}
	if n == nil {
		return 0, errors.New("stock row missing")
	}
	return *n, nil
}

// @Transactional
func deductStock(quantity int) (int, error) {
	n, err := stock.Deduct(1, quantity)
	if err != nil {
		return 0, err
	}
	if n != 1 {
		return 0, insufficient
	}
	return available()
}

// @Get("/config")
func configuration() Settings { return settings() }

// @Get("/stock")
func current(c *gbl.Context) shop.Stock {
	n, err := available()
	if err != nil {
		c.AbortWithStatusString(503, "stock unavailable")
	}
	return shop.Stock{Available: n, Warehouse: settings().Warehouse, Instance: c.Host()}
}

// @Post("/internal/deduct/{quantity}")
func deduct(c *gbl.Context, quantity int) shop.Deduction {
	if subtle.ConstantTimeCompare([]byte(c.Header(demo.Header)), []byte(demo.Token())) != 1 {
		c.AbortWithStatusString(403, "forbidden")
	}
	xid := seata.XID()
	if quantity <= 0 || quantity > 1000000 || xid == "" {
		c.AbortWithStatusString(400, "valid quantity and XID required")
	}
	n, err := deductStock(quantity)
	if errors.Is(err, insufficient) {
		c.AbortWithStatusString(409, insufficient.Error())
	}
	if err != nil {
		c.AbortWithStatusString(503, "stock unavailable")
	}
	branch, err := shop.ReadBranch(xid, "mall_product")
	if err != nil {
		c.AbortWithStatusString(503, "stock branch not confirmed")
	}
	return shop.Deduction{Remaining: n, XID: xid, StockBranch: branch}
}

func main() {
	gbl.Use(shop.LocalOnly)
	gbl.Run()
}
