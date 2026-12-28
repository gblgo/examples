// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gblgo/examples/microservices/seata/nacos/internal/shop"
	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
)

const orderURL = "http://127.0.0.1:9851"
const stockURL = "http://127.0.0.1:9852"

var httpClient = &http.Client{Timeout: 30 * time.Second, Transport: &http.Transport{Proxy: nil}}

func request(t *testing.T, method, path string, code int, want any) string {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, path, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 4096))
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != code {
		t.Fatalf("%s %s returned %d: %s, wanted %d", method, path, res.StatusCode, body, code)
	}
	if want != nil {
		if err := json.Unmarshal(body, want); err != nil {
			t.Fatal(err)
		}
	}
	return string(body)
}

func readStock(t *testing.T) shop.Stock {
	t.Helper()
	var s shop.Stock
	request(t, "GET", orderURL+"/stock", 200, &s)
	if s.Instance != "127.0.0.1:9852" {
		t.Fatalf("unexpected discovery target %q", s.Instance)
	}
	return s
}

// These tests use the running demo and never stop the services.
// 测试复用已启动的示例服务，结束后保留服务进程。
func TestConfigAndDiscovery(t *testing.T) {
	if os.Getenv("GBL_NACOS_DEMO_E2E") != "1" {
		t.Skip("requires the running Nacos demo")
	}
	t.Chdir("../..")
	if err := run("status"); err != nil {
		t.Fatal(err)
	}
	center, err := clients.NewConfigClient(params(t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	defer center.CloseClient()
	key := vo.ConfigParam{DataId: "gbl-stock-service.yaml", Group: group, Type: "yaml"}
	original, err := center.GetConfig(key)
	if err != nil {
		t.Fatal(err)
	}
	seed, err := os.ReadFile("config/" + key.DataId)
	if err != nil || original != string(seed) {
		t.Fatal("only run against the original stock demo configuration")
	}
	changed := strings.Replace(original, "warehouse: shanghai", "warehouse: shanghai-north", 1)
	if changed == original {
		t.Fatal("unexpected seed")
	}
	// Use Nacos CAS so concurrent edits in the console are never overwritten.
	// 通过 Nacos 的 CAS 更新配置，避免覆盖控制台中的并发修改。
	replace := func(from, to string) error {
		change := key
		change.Content = to
		change.CasMd5 = fmt.Sprintf("%x", md5.Sum([]byte(from)))
		ok, err := center.PublishConfig(change)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("Nacos rejected the update to %s", key.DataId)
		}
		return nil
	}
	wait := func(warehouse string) {
		t.Helper()
		for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); {
			var cfg struct{ Warehouse string }
			request(t, "GET", stockURL+"/config", 200, &cfg)
			if cfg.Warehouse == warehouse && readStock(t).Warehouse == warehouse {
				return
			}
			time.Sleep(150 * time.Millisecond)
		}
		t.Fatalf("no refresh to %s", warehouse)
	}
	wait("shanghai")
	if err = replace(original, changed); err != nil {
		t.Fatal(err)
	}
	restored := false
	defer func() {
		if !restored {
			if err := replace(changed, original); err != nil {
				t.Error(err)
			}
		}
	}()
	wait("shanghai-north")
	if err = replace(changed, original); err != nil {
		t.Fatal(err)
	}
	restored = true
	wait("shanghai")
	t.Log("Nacos hot reload verified directly and through @Client: shanghai -> shanghai-north -> shanghai")
}

func assertBranches(t *testing.T, receipt shop.Deduction, expected int) {
	t.Helper()
	order, stock := receipt.OrderBranch, receipt.StockBranch
	if receipt.XId == "" || receipt.Remaining != expected || order == nil ||
		order.Database != "mall_order" || stock.Database != "mall_product" ||
		order.Id == "" || stock.Id == "" || order.Id == stock.Id {
		t.Fatalf("missing cross-database AT evidence: %+v, order=%+v", receipt, order)
	}
	t.Logf("XID=%s mall_order branch=%s mall_product branch=%s remaining before decision=%d",
		receipt.XId, order.Id, stock.Id, receipt.Remaining)
}

func TestTransactions(t *testing.T) {
	if os.Getenv("GBL_NACOS_DEMO_E2E") != "1" {
		t.Skip("requires the running Nacos demo")
	}
	var rules struct {
		Store        string
		MinRemaining int
	}
	request(t, "GET", orderURL+"/config", 200, &rules)
	start := readStock(t).Available
	if rules.Store != "mall-demo" || rules.MinRemaining != 2 || start < 4 {
		t.Fatal("expected the demo policy and at least 4 units")
	}
	id := time.Now().UnixMilli()
	path := func(n int64) string { return fmt.Sprintf("%s/orders/%d", orderURL, n) }
	place := func(n int64, q int) string { return fmt.Sprintf("%s/%d", path(n), q) }
	request(t, "POST", stockURL+"/internal/deduct/1", 403, nil)
	var receipt shop.Deduction
	request(t, "POST", place(id, 2), 200, &receipt)
	assertBranches(t, receipt, start-2)
	var saved struct {
		Id       int64
		Quantity int
	}
	request(t, "GET", path(id), 200, &saved)
	left := start - 2
	if saved.Id != id || saved.Quantity != 2 || receipt.XId == "" || receipt.Remaining != left || readStock(t).Available != left {
		t.Fatal("inconsistent commit")
	}
	t.Logf("committed order %d, two services shared XID, stock %d -> %d", id, start, left)
	for _, tc := range []struct {
		n     int64
		q     int
		cause string
	}{
		{id, 2, "duplicate order"},
		{id + 1, left + 1, "insufficient stock"},
		{id + 2, left - 1, "stock reserve would be breached"},
	} {
		got := request(t, "POST", place(tc.n, tc.q), 409, nil)
		if !strings.Contains(got, tc.cause) {
			t.Fatalf("expected %s, got %s", tc.cause, got)
		}
		if tc.n == id+2 {
			var failure struct {
				BeforeRollback shop.Deduction `json:"beforeRollback"`
			}
			if err := json.Unmarshal([]byte(got), &failure); err != nil {
				t.Fatal(err)
			}
			assertBranches(t, failure.BeforeRollback, 1)
			if failure.BeforeRollback.XId == receipt.XId {
				t.Fatal("reused XID across independent orders")
			}
		}
		if tc.n != id {
			request(t, "GET", path(tc.n), 404, nil)
		}
		if current := readStock(t).Available; current != left {
			t.Fatalf("after %s, stock=%d, want %d", tc.cause, current, left)
		}
		t.Logf("order %d: %s, HTTP 409, stock %d", tc.n, tc.cause, left)
	}
}
