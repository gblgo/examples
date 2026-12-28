// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"context"
	"sync"
	"testing"
)

// Repeated deliveries of one order should reserve stock only once.
// 同一订单重复投递时只应预留一次库存。
func TestDuplicateOrders(t *testing.T) {
	t.Chdir(t.TempDir())
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			if _, err := deduct(t.Context(), 42, "first", 1); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if applied, err := deduct(t.Context(), 42, "second", 2); err != nil || applied {
		t.Fatal("duplicate accepted", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := deduct(ctx, 43, "third", 1); err == nil {
		t.Fatal("canceled deduction")
	}
	st, err := readStock()
	if err != nil || st.Available != 999 || st.Orders != 1 || st.Publications != 2 || st.Deliveries != 13 || st.Redeliveries != 1 {
		t.Fatal(st, err)
	}
}
