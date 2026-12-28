// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"context"
	"encoding/binary"
	"errors"
	"strconv"
	"sync"
	"time"

	bolt "go.etcd.io/bbolt"
)

const initialStock = 1000

type Stock struct {
	Available    int    `json:"available"`
	Orders       int    `json:"orders"`
	Publications int    `json:"publications"`
	Deliveries   uint64 `json:"deliveries"`
	Redeliveries uint64 `json:"redeliveries"`
}

var dbLock sync.Mutex

// This single-instance demo opens the file for one operation at a time.
// A replicated stock service needs one shared transactional datastore.
// 单实例示例每次操作单独打开文件。多副本库存服务需要共享支持事务的数据存储。
func withDB(write bool, fn func(*bolt.Tx) error) error {
	dbLock.Lock()
	defer dbLock.Unlock()
	db, err := bolt.Open("stock.db", 0600, &bolt.Options{Timeout: time.Second})
	if err != nil {
		return err
	}
	defer db.Close()
	if write {
		return db.Update(fn)
	}
	return db.View(fn)
}

func readStock() (Stock, error) {
	var st Stock
	err := withDB(false, func(tx *bolt.Tx) error {
		if b := tx.Bucket([]byte("orders")); b != nil {
			st.Orders = b.Stats().KeyN
			st.Deliveries = b.Sequence()
			if pubs := tx.Bucket([]byte("publications")); pubs != nil {
				st.Publications = pubs.Stats().KeyN
			}
			if attempts := tx.Bucket([]byte("retries")); attempts != nil {
				st.Redeliveries = attempts.Sequence()
			}
		}
		st.Available = initialStock - st.Orders
		return nil
	})
	return st, err
}

// A reservation consumes exactly one unit. Its primary key is the order
// identifier, so the deduplication record and stock movement are the same write.
// 每次预留消耗一个库存单位。以订单编号作为主键，一次写入同时完成去重和扣减。
func deduct(ctx context.Context, id int64, publication string, attempt int32) (bool, error) {
	if id <= 0 || publication == "" {
		return false, errors.New("invalid order event")
	}
	applied := false
	err := withDB(true, func(tx *bolt.Tx) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		b, err := tx.CreateBucketIfNotExists([]byte("orders"))
		if err != nil {
			return err
		}
		n, err := b.NextSequence()
		if err != nil {
			return err
		}
		// Count producer submissions separately from transport retries.
		// 将生产者主动提交的次数与传输层重试次数分开统计。
		pubs, err := tx.CreateBucketIfNotExists([]byte("publications"))
		if err != nil {
			return err
		}
		if err = pubs.Put([]byte(publication), []byte{1}); err != nil {
			return err
		}
		if attempt > 1 {
			retries, err := tx.CreateBucketIfNotExists([]byte("retries"))
			if err != nil {
				return err
			}
			if _, err = retries.NextSequence(); err != nil {
				return err
			}
		}
		key := []byte(strconv.FormatInt(id, 10))
		if b.Get(key) != nil {
			return nil
		}
		if b.Stats().KeyN >= initialStock {
			return errors.New("out of stock")
		}
		applied = true
		return b.Put(key, binary.BigEndian.AppendUint64(nil, n))
	})
	return applied && err == nil, err
}
