// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"crypto/subtle"
	"errors"

	"github.com/gblgo/cloud-alibaba/seata"
	_ "github.com/gblgo/contrib/orm/gorm/mysql"
	"github.com/gblgo/examples/microservices/seata/internal/demo"
	"github.com/gblgo/gbl"
)

var insufficient = errors.New("insufficient stock")

// @Mapper
type StockMapper interface {
	// @Update("UPDATE inventory SET available = available - @quantity WHERE id = @id AND available >= @quantity")
	Deduct(id int64, quantity int) (int64, error)
}

var inventory StockMapper

// @Transactional
func deductStock(quantity int) error {
	n, err := inventory.Deduct(1, quantity)
	if err == nil && n == 0 {
		return insufficient
	}
	return err
}

// @Post("/internal/deduct/{quantity}")
func deduct(c *gbl.Context, quantity int) string {
	if subtle.ConstantTimeCompare([]byte(c.Header(demo.Header)), []byte(demo.Token())) != 1 {
		c.AbortWithStatusString(403, "forbidden")
	}
	if quantity <= 0 || seata.XID() == "" {
		c.AbortWithStatusString(400, "quantity and XID required")
	}
	err := deductStock(quantity)
	if errors.Is(err, insufficient) {
		c.AbortWithStatusString(409, "insufficient stock")
	}
	if err != nil {
		c.AbortWithStatusString(503, "stock unavailable")
	}
	return "deducted"
}

func main() { gbl.Run() }
