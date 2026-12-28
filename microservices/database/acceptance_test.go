// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

//go:build gbl_acceptance

package main

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/gblgo/gbl"
	"github.com/gblgo/gbl/boot"
)

// Exercise the generated mapper against a real database.
// 使用真实数据库验证生成的 Mapper。
func TestMapperOverlay(t *testing.T) {
	if basic == nil || users == nil || custom == nil {
		t.Fatal("missing CLI overlay")
	}
	t.Setenv("GBL_SERVER_PORT", "0")
	t.Setenv("GBL_DATASOURCE_DRIVER", "sqlite3")
	t.Setenv("GBL_DATASOURCE_DSN", ":memory:")
	done := make(chan struct{})
	go func() { defer close(done); gbl.Run() }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		if err := gbl.Shutdown(ctx); err != nil {
			t.Error(err)
		}
		select {
		case <-done:
		case <-ctx.Done():
			t.Error("shutdown timeout")
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	for {
		if _, ok, err := boot.Health(ctx); ok && err == nil {
			break
		}
		select {
		case <-time.After(10 * time.Millisecond):
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	if err := initSchema(); err != nil {
		t.Fatal(err)
	}
	check := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Run("BaseMapper", func(t *testing.T) {
		check(t, basic.Insert(&User{ID: 1, Name: "first"}))
		check(t, users.InsertBatch([]User{{ID: 3, Name: "third"}, {ID: 2, Name: "second"}}))
		check(t, users.UpdateByID(&User{ID: 1, Name: ""}))
		all, err := users.List()
		check(t, err)
		if len(all) != 3 || all[0].Name != "" || all[2].ID != 3 {
			t.Fatal(all)
		}
		page, err := basic.Page(2, 2)
		check(t, err)
		if len(page) != 1 || page[0].ID != 3 {
			t.Fatal(page)
		}
		for _, p := range [][2]int{{0, 1}, {1, 0}, {math.MaxInt, 2}} {
			if _, err := users.Page(p[0], p[1]); err == nil {
				t.Fatal("invalid page", p)
			}
		}
		check(t, users.DeleteByID(1))
		u, err := users.GetByID(1)
		check(t, err)
		if u != nil {
			t.Fatal(u)
		}
		n, err := basic.Count()
		check(t, err)
		if n != 2 {
			t.Fatal(n)
		}
	})
	t.Run("SQL", func(t *testing.T) {
		name := "O'Reilly' OR 1=1 --"
		u, err := rename(2, name)
		check(t, err)
		if u == nil || u.Name != name {
			t.Fatal(u)
		}
		list, err := users.FindByName(name)
		check(t, err)
		if len(list) != 1 || list[0].ID != 2 {
			t.Fatal(list)
		}
		list, err = users.FindByName("nobody")
		check(t, err)
		if list == nil || len(list) != 0 {
			t.Fatal("expected empty slice")
		}
		if one := custom.One(2); one == nil || one.Name != name {
			t.Fatal(one)
		}
		check(t, custom.Remove(3))
		if custom.One(3) != nil || custom.Total() != 1 {
			t.Fatal("delete or scalar query failed")
		}
	})
	t.Run("handled_error_commits", func(t *testing.T) {
		ok, err := acceptDuplicate()
		check(t, err)
		if u := custom.One(10); !ok || u == nil || u.Name != "accepted" {
			t.Fatal(u)
		}
	})
	t.Run("returned_error_rolls_back", func(t *testing.T) {
		if returnFailure() == nil || custom.One(11) != nil {
			t.Fatal("expected rollback")
		}
	})
	for _, tc := range []struct {
		name string
		id   int64
		run  func()
	}{
		{"manual_panic", 12, manualRollback}, {"no_error_mapper", 13, automaticRollback},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var caught any
			func() { defer func() { caught = recover() }(); tc.run() }()
			if _, ok := caught.(error); !ok || custom.One(tc.id) != nil {
				t.Fatal("expected driver panic and rollback", caught)
			}
		})
	}
	t.Run("nested_savepoint", func(t *testing.T) {
		if nested() != 1 || custom.One(11) != nil || custom.One(14).Name != "saved" {
			t.Fatal("savepoint rollback affected outer transaction")
		}
	})
}
