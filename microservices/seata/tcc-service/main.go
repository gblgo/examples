// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"context"
	"errors"
	"strconv"
	"sync"

	"github.com/gblgo/cloud-alibaba/seata"
	"github.com/gblgo/gbl"
)

// Only the order reference travels to phase two. Keep sensitive data local.
// 只有订单引用会传到第二阶段，敏感数据保留在本地。
type reservation struct {
	OrderId string `tccParam:"orderId"`
}

// This single-process demo keeps terminal states for duplicate callbacks.
// Production services need durable, shared reservations and unique keys.
// 单进程示例保留终态以应对重复回调。生产环境需使用持久化的共享记录和唯一键。
// @TCC("inventory.reserve")
type inventory struct {
	states sync.Map
}

// Key reservations by branch so a retry cannot cancel a different transaction.
// 按分支标识保存预留，避免重试时撤销其他事务的记录。
func (i *inventory) Prepare(ctx context.Context, params any) (bool, error) {
	key := params.(reservation).OrderId
	_, loaded := i.states.LoadOrStore(seata.CurrentAction(ctx).BranchId, "held")
	gbl.Info("TCC prepare", "orderId", key)
	return !loaded, nil
}

func (i *inventory) Commit(_ context.Context, b *seata.BusinessActionContext) (bool, error) {
	key, ok := b.ActionContext["orderId"].(string)
	if !ok {
		return false, errors.New("missing order reference")
	}
	i.states.CompareAndSwap(b.BranchId, "held", "sold")
	value, _ := i.states.Load(b.BranchId)
	gbl.Info("TCC confirm", "orderId", key)
	return value == "sold", nil
}

func (i *inventory) Rollback(_ context.Context, b *seata.BusinessActionContext) (bool, error) {
	key, ok := b.ActionContext["orderId"].(string)
	if !ok {
		return false, errors.New("missing order reference")
	}
	i.states.LoadOrStore(b.BranchId, "released")
	i.states.CompareAndSwap(b.BranchId, "held", "released")
	gbl.Info("TCC cancel", "orderId", key)
	value, _ := i.states.Load(b.BranchId)
	return value == "released", nil
}

var declined = errors.New("payment declined")

// Even order numbers simulate a payment failure after the reservation.
// 偶数订单模拟预留库存后支付失败。
// @GlobalTransactional
func checkout(id int) error {
	if err := seata.Try("inventory.reserve", reservation{strconv.Itoa(id)}); err != nil {
		return err
	}
	if id%2 == 0 {
		return declined
	}
	return nil
}

// @Post("/tcc/{id}")
func place(c *gbl.Context, id int) string {
	if err := checkout(id); err != nil {
		if errors.Is(err, declined) && !errors.Is(err, seata.ErrOutcome) {
			c.AbortWithStatusString(409, "cancelled")
		}
		c.AbortWithStatusString(503, "transaction unavailable")
	}
	return "confirmed"
}

func main() { gbl.Run() }
