// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"errors"
	"strconv"
	"sync"

	"github.com/gblgo/cloud-alibaba/seata"
	"github.com/gblgo/gbl"
)

// Use durable, idempotent business operations in production.
// 此处用内存演示，生产环境应保证业务操作持久化且幂等。
type checkout struct{ states sync.Map }

var orders checkout

func (s *checkout) Reserve(key string) error {
	if key == "" {
		return errors.New("missing order")
	}
	if !s.states.CompareAndSwap(key, "new", "held") {
		return errors.New("order already processed")
	}
	gbl.Info("Saga reserve", "orderId", key)
	return nil
}

func (s *checkout) Pay(key string) error {
	id, err := strconv.Atoi(key)
	if err != nil || id%2 == 0 {
		return errors.New("payment declined")
	}
	s.states.CompareAndSwap(key, "held", "paid")
	gbl.Info("Saga paid", "orderId", key)
	return nil
}

func (s *checkout) Release(key string) error {
	s.states.CompareAndSwap(key, "held", "released")
	gbl.Info("Saga release", "orderId", key)
	return nil
}

// The JSON workflow selects Release when Pay fails.
// 支付失败后，JSON 状态机会调用 Release 释放库存。
// @Post("/saga/{id}")
func place(c *gbl.Context, id int) string {
	key := strconv.Itoa(id)
	if _, exists := orders.states.LoadOrStore(key, "new"); exists {
		c.AbortWithStatusString(409, "duplicate order")
	}
	instance, err := seata.StartSaga("Checkout", "", key, map[string]any{"orderId": key})
	if err != nil {
		// The SDK's in-memory store can leave compensation unconfirmed.
		// Reconcile the business record before reporting a released reservation.
		// 内存模式可能无法确认补偿状态。先核对业务记录，再返回库存已释放。
		state, _ := orders.states.Load(key)
		if instance != nil && state == "released" && !errors.Is(err, seata.ErrOutcome) {
			c.AbortWithStatusString(409, "compensated")
		}
		c.AbortWithStatusString(503, "workflow incomplete")
	}
	if state, _ := orders.states.Load(key); state != "paid" {
		c.AbortWithStatusString(503, "payment not confirmed")
	}
	return "paid"
}

func main() {
	seata.RegisterSagaService("checkout", &orders)
	gbl.Run()
}
