// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"context"
	"errors"
	"net/http"

	"github.com/gblgo/cloud-alibaba/rocketmq"
	"github.com/gblgo/examples/microservices/rocketmq/events"
	"github.com/gblgo/gbl"
	"github.com/gblgo/gbl/boot/config"
)

// Demo switch for the failure between the local commit and broker ACK.
// 模拟本地提交成功后、向消息代理确认之前发生故障。
var failAfterCommit = config.Bind[bool]("business.fail-after-commit", nil)

// @Consumer("GBL_Orders")
func reserve(ctx context.Context, order events.Order) error {
	meta, _ := rocketmq.FromContext(ctx)
	applied, err := deduct(ctx, order.Id, order.Publication, meta.Attempt)
	if err != nil {
		return err
	}
	// A repeated delivery can be acknowledged without another stock deduction.
	// 重复投递可以正常确认，日志中的 applied=false 表示没有再次扣减库存。
	gbl.Info("Stock event processed", "orderId", order.Id, "attempt", meta.Attempt, "applied", applied)
	if applied && failAfterCommit() {
		return errors.New("demo: lost acknowledgment after commit")
	}
	return nil
}

// @Get("/stock")
func stock(c *gbl.Context) Stock {
	current, err := readStock()
	if err != nil {
		c.AbortWithStatusString(http.StatusServiceUnavailable, "stock unavailable")
	}
	return current
}

func main() { gbl.Run() }
