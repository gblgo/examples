// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"crypto/rand"
	"net/http"
	"strconv"

	"github.com/gblgo/cloud-alibaba/rocketmq"
	"github.com/gblgo/examples/microservices/rocketmq/events"
	"github.com/gblgo/gbl"
)

// @Post("/orders/{id}")
func place(c *gbl.Context, id int64) string {
	if id <= 0 {
		c.AbortWithStatusString(http.StatusBadRequest, "invalid order")
	}
	// Keep the order identifier stable and identify each publication separately.
	// 订单编号保持不变，每次发布使用独立的标识。
	event := events.Order{Id: id, Publication: rand.Text()}
	if err := rocketmq.Send("GBL_Orders", strconv.FormatInt(id, 10), event); err != nil {
		c.AbortWithStatusString(http.StatusServiceUnavailable, "order publication unconfirmed")
	}
	return "published"
}

func main() { gbl.Run() }
