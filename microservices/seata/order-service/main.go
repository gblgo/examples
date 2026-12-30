// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"errors"
	"net/http"

	"github.com/gblgo/cloud-alibaba/seata"
	"github.com/gblgo/cloud/client"
	_ "github.com/gblgo/contrib/orm/gorm/mysql"
	_ "github.com/gblgo/contrib/orm/gorm/postgres"
	"github.com/gblgo/examples/microservices/seata/internal/demo"
	"github.com/gblgo/gbl"
	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5/pgconn"
)

// @Client("stock-service")
type StockClient interface {
	// @Post("/internal/deduct/{quantity}")
	Deduct(quantity int) error
}

var stock StockClient

// @BeforeRequest
func authorize(_ http.Header, out *client.Request) error {
	if out.Service == "stock-service" {
		out.Header.Set(demo.Header, demo.Token())
	}
	return nil
}

// Seata Go's PostgreSQL AT parser expects simple, unquoted identifiers.
// Seata Go 的 PostgreSQL AT 解析器要求使用不带引号的简单标识符。
// @Mapper
type OrderMapper interface {
	// @Insert("INSERT INTO purchase_order (id, quantity) VALUES (@id, @quantity)")
	Insert(id int64, quantity int) error
}

var orders OrderMapper

// @Transactional
func insertOrder(id int64, quantity int) error {
	return orders.Insert(id, quantity)
}

// Coordinate the order and the remote stock deduction under one XID.
// 用同一个 XID 协调本地下单与远程扣减库存。
// @GlobalTransactional(timeout="15s")
func placeOrder(id int64, quantity int) error {
	if err := insertOrder(id, quantity); err != nil {
		return err
	}
	return stock.Deduct(quantity)
}

// @Post("/orders/{id}/{quantity}")
func place(c *gbl.Context, id int64, quantity int) string {
	if id <= 0 || quantity <= 0 {
		c.AbortWithStatusString(400, "invalid order")
	}
	err := placeOrder(id, quantity)
	if err == nil {
		return "committed"
	}
	var status *client.StatusError
	var dbErr *mysql.MySQLError
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, seata.ErrOutcome):
		c.AbortWithStatusString(503, "transaction outcome unconfirmed")
	case errors.As(err, &status) && status.StatusCode == 409:
		c.AbortWithStatusString(409, "insufficient stock")
	case errors.As(err, &dbErr) && dbErr.Number == 1062, errors.As(err, &pgErr) && pgErr.Code == "23505":
		c.AbortWithStatusString(409, "duplicate order")
	default:
		c.AbortWithStatusString(503, "order unavailable")
	}
	return ""
}

func main() { gbl.Run() }
