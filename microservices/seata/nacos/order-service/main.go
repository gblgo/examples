// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"errors"
	"net/http"

	"github.com/gblgo/cloud-alibaba/seata"
	"github.com/gblgo/cloud/client"
	orm "github.com/gblgo/contrib/orm/gorm"
	"github.com/gblgo/examples/microservices/seata/internal/demo"
	"github.com/gblgo/examples/microservices/seata/nacos/internal/shop"
	"github.com/gblgo/gbl"
	"github.com/gblgo/gbl/boot/config"
	"github.com/go-sql-driver/mysql"
)

type Policy struct {
	Store        string `json:"store"`
	MinRemaining int    `yaml:"min-remaining" json:"minRemaining"`
}

var policy = config.Bind("business.order", func(p Policy) error {
	if p.Store == "" || p.MinRemaining < 0 {
		return errors.New("order requires a store and a nonnegative stock reserve")
	}
	return nil
})

// @Client("gbl-stock-service")
type StockClient interface {
	// @Get("/stock")
	Stock() (*shop.Stock, error)
	// @Post("/internal/deduct/{quantity}")
	Deduct(quantity int) (*shop.Deduction, error)
}

var inventory StockClient

// @BeforeRequest("gbl-stock-service")
func authorize(_ http.Header, out *client.Request) error {
	out.Header.Set(demo.Header, demo.Token())
	return nil
}

type Order struct {
	ID       int64 `gorm:"primaryKey;autoIncrement:false" json:"id"`
	Quantity int   `json:"quantity"`
}

func (Order) TableName() string { return "gbl_nacos_orders" }

var orders orm.BaseMapper[Order, int64]

// The demo deliberately raises this exception only after both branches
// committed locally. The handler catches it outside @GlobalTransactional.
// 两个分支在本地提交后，示例主动抛出异常，由 @GlobalTransactional 外层的处理函数捕获。
type reserveViolation struct {
	BeforeRollback *shop.Deduction `json:"beforeRollback"`
	Message        string          `json:"error"`
}

// @GlobalTransactional
func placeOrder(id int64, quantity int) (*shop.Deduction, error) {
	rules := policy()
	if err := orders.Insert(&Order{ID: id, Quantity: quantity}); err != nil {
		return nil, err
	}
	result, err := inventory.Deduct(quantity)
	if err != nil {
		return nil, err
	}
	if result == nil || result.XID == "" || result.XID != seata.XID() {
		return nil, errors.New("missing or mismatched branch XID")
	}
	branch, err := shop.ReadBranch(result.XID, "mall_order")
	if err != nil {
		return nil, err
	}
	if result.StockBranch.Database != "mall_product" || result.StockBranch.ID == "" || result.StockBranch.ID == branch.ID {
		return nil, errors.New("expected separate order and stock AT branches")
	}
	result.OrderBranch = &branch
	if result.Remaining < rules.MinRemaining {
		panic(reserveViolation{BeforeRollback: result, Message: "stock reserve would be breached"})
	}
	return result, nil
}

// @Get("/config")
func configuration() Policy { return policy() }

// @Get("/stock")
func stock(c *gbl.Context) *shop.Stock {
	s, err := inventory.Stock()
	if err != nil {
		c.AbortWithStatusString(503, "stock service unavailable")
	}
	return s
}

// @Get("/orders/{id}")
func lookup(c *gbl.Context, id int64) *Order {
	o, err := orders.GetByID(id)
	if err != nil {
		c.AbortWithStatusString(503, "database unavailable")
	}
	if o == nil {
		c.AbortWithStatusString(404, "order not found")
	}
	return o
}

// @Post("/orders/{id}/{quantity}")
func place(c *gbl.Context, id int64, quantity int) *shop.Deduction {
	if id <= 0 || quantity <= 0 || quantity > 1000000 {
		c.AbortWithStatusString(400, "invalid order")
	}
	defer func() {
		if v := recover(); v != nil {
			if failure, ok := v.(reserveViolation); ok {
				c.AbortWithStatusJSON(409, failure)
			}
			panic(v)
		}
	}()
	result, err := placeOrder(id, quantity)
	if err == nil {
		return result
	}
	var remote *client.StatusError
	var sqlErr *mysql.MySQLError
	switch {
	case errors.Is(err, seata.ErrOutcome):
		c.AbortWithStatusString(503, "transaction outcome unconfirmed")
	case errors.As(err, &remote) && remote.StatusCode == 409:
		c.AbortWithStatusString(409, "insufficient stock")
	case errors.As(err, &sqlErr) && sqlErr.Number == 1062:
		c.AbortWithStatusString(409, "duplicate order")
	default:
		c.AbortWithStatusString(503, "order unavailable")
	}
	return nil
}

func main() {
	gbl.Use(shop.LocalOnly)
	gbl.Run()
}
