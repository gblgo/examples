// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Opt-in test with a dedicated local Apache Seata Server and MySQL 8.
// 按需运行此测试，使用专用的本地 Apache Seata Server 和 MySQL 8。
package acceptance

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
)

func database(t *testing.T, role string) (*sql.DB, string) {
	t.Helper()
	cfg, err := mysql.ParseDSN(os.Getenv("GBL_SEATA_TEST_DSN"))
	if err != nil || cfg.Net != "tcp" || cfg.DBName != "" || !strings.HasPrefix(cfg.Addr, "127.0.0.1:") {
		t.Fatal("expected dedicated loopback MySQL DSN without schema")
	}
	admin, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { admin.Close() })
	var suffix [6]byte
	rand.Read(suffix[:])
	name := "gblseata" + role + hex.EncodeToString(suffix[:])
	if _, err = admin.Exec("CREATE DATABASE " + name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP DATABASE " + name); err != nil {
			t.Error(err)
		}
	})
	cfg.DBName = name
	cfg.ParseTime = true
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, file := range []string{"undo_log.sql", role + "-service/schema.sql"} {
		data, err := os.ReadFile(filepath.Join("..", file))
		if err != nil {
			t.Fatal(err)
		}
		for stmt := range strings.SplitSeq(string(data), ";") {
			if strings.TrimSpace(stmt) == "" {
				continue
			}
			if _, err = db.Exec(stmt); err != nil {
				t.Fatal(err)
			}
		}
	}
	return db, cfg.FormatDSN()
}

func launch(t *testing.T, role, dsn, token, stockPort string) (string, func()) {
	t.Helper()
	dir := t.TempDir()
	name := role + "-service"
	for _, file := range []string{"seata.yaml", "application.yaml"} {
		data, err := os.ReadFile(filepath.Join("..", name, file))
		if err != nil {
			t.Fatal(err)
		}
		data = bytes.ReplaceAll(data, []byte("127.0.0.1:8091"), []byte(os.Getenv("GBL_SEATA_TC")))
		if role == "order" {
			data = bytes.ReplaceAll(data, []byte("port: 9832"), []byte("port: "+stockPort))
		}
		if err = os.WriteFile(filepath.Join(dir, file), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	_, port, _ := net.SplitHostPort(addr)
	l.Close()
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	cmd := exec.Command(filepath.Join(os.Getenv("GBL_SEATA_BIN"), name))
	cmd.Dir = dir
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(kv), "GBL_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, "GBL_SERVER_PORT="+port, "GBL_DATASOURCE_DSN="+dsn, "GBL_BUSINESS_BRANCH_TOKEN="+token)
	var log bytes.Buffer
	cmd.Stdout = &log
	cmd.Stderr = &log
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { _ = cmd.Wait(); close(done) }()
	t.Cleanup(func() {
		if runtime.GOOS != "windows" {
			_ = cmd.Process.Signal(os.Interrupt)
		} else {
			_ = cmd.Process.Kill()
		}
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
		if t.Failed() {
			output := strings.ReplaceAll(log.String(), token, "[token]")
			if cfg, err := mysql.ParseDSN(dsn); err == nil && cfg.Passwd != "" {
				output = strings.ReplaceAll(output, cfg.Passwd, "[password]")
			}
			if len(output) > 2300 {
				output = output[len(output)-2300:]
			}
			t.Log(role, output)
		}
	})
	for until := time.Now().Add(18 * time.Second); time.Now().Before(until); {
		select {
		case <-done:
			t.Fatal(role, "exited on startup")
		default:
		}
		if c, err := net.DialTimeout("tcp", addr, 100*time.Millisecond); err == nil {
			c.Close()
			return "http://" + addr, func() {
				if err := cmd.Process.Kill(); err != nil {
					t.Fatal(err)
				}
				<-done
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal(role, "startup timeout")
	return "", nil
}

func TestSeataAT(t *testing.T) {
	if os.Getenv("GBL_SEATA_BIN") == "" || os.Getenv("GBL_SEATA_TEST_DSN") == "" || os.Getenv("GBL_SEATA_TC") == "" {
		t.Skip("set GBL_SEATA_BIN, GBL_SEATA_TEST_DSN and GBL_SEATA_TC")
	}
	host, port, err := net.SplitHostPort(os.Getenv("GBL_SEATA_TC"))
	if err != nil || host != "127.0.0.1" {
		t.Fatal("expected loopback Seata server")
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		t.Fatal("invalid TC port")
	}
	orders, orderDSN := database(t, "order")
	stock, stockDSN := database(t, "stock")
	token := rand.Text()
	stockURL, _ := launch(t, "stock", stockDSN, token, "")
	cl := &http.Client{Timeout: 20 * time.Second}
	var calls atomic.Int32
	var loseReply atomic.Bool
	var twoBranches atomic.Bool
	written := make(chan struct{}, 1)
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		xid := r.Header.Get("TX_XID")
		if xid == "" || xid == "external" {
			t.Error("missing or spoofed XID")
			http.Error(w, "bad xid", 400)
			return
		}
		req, _ := http.NewRequestWithContext(r.Context(), r.Method, stockURL+r.URL.Path, nil)
		req.Header = r.Header.Clone()
		resp, err := cl.Do(req)
		if err != nil {
			http.Error(w, "upstream unavailable", 503)
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode == 200 {
			for _, db := range []*sql.DB{orders, stock} {
				var n int
				err = db.QueryRow("SELECT COUNT(*) FROM undo_log WHERE xid=? AND log_status=0", xid).Scan(&n)
				if err != nil || n != 1 {
					t.Errorf("missing AT undo record for shared XID, count=%d error=%v", n, err)
				}
			}
			twoBranches.Store(true)
			if r.URL.Path == "/internal/deduct/4" {
				written <- struct{}{}
				select {
				case <-r.Context().Done():
				case <-time.After(6 * time.Second):
				}
				return
			}
			if loseReply.Load() {
				http.Error(w, "simulated loss after both local commits", 503)
				return
			}
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
	}))
	t.Cleanup(relay.Close)
	_, p, _ := net.SplitHostPort(relay.Listener.Addr().String())
	orderURL, crash := launch(t, "order", orderDSN, token, p)
	post := func(url string, code int, headers map[string]string) {
		t.Helper()
		req, _ := http.NewRequest("POST", url, nil)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		res, err := cl.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != code {
			t.Fatalf("POST %s: got %d %.160s, want %d", url, res.StatusCode, b, code)
		}
	}
	verify := func(count, available int) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
		defer cancel()
		var actual, left, log1, log2 int
		for ctx.Err() == nil {
			for _, q := range []struct {
				db  *sql.DB
				sql string
				dst *int
			}{
				{orders, "SELECT COUNT(*) FROM purchase_order", &actual},
				{stock, "SELECT available FROM inventory WHERE id=1", &left},
				{orders, "SELECT COUNT(*) FROM undo_log WHERE log_status=0", &log1},
				{stock, "SELECT COUNT(*) FROM undo_log WHERE log_status=0", &log2},
			} {
				if err := q.db.QueryRowContext(ctx, q.sql).Scan(q.dst); err != nil {
					t.Fatal(err)
				}
			}
			if actual == count && left == available && log1 == 0 && log2 == 0 {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		t.Fatalf("orders=%d stock=%d undo logs=%d,%d, want %d,%d,0,0", actual, left, log1, log2, count, available)
	}
	post(stockURL+"/internal/deduct/1", 403, nil)
	post(stockURL+"/internal/deduct/1", 400, map[string]string{"X-Branch-Token": token})
	verify(0, 10)
	post(orderURL+"/orders/1/2", 200, map[string]string{"TX_XID": "external"})
	verify(1, 8)
	if !twoBranches.Load() {
		t.Fatal("no shared XID")
	}
	t.Log("committed both MySQL branches with one server-issued XID")
	post(orderURL+"/orders/2/9", 409, nil)
	verify(1, 8)
	t.Log("insufficient stock rolled back the order")
	twoBranches.Store(false)
	loseReply.Store(true)
	post(orderURL+"/orders/3/3", 503, nil)
	verify(1, 8)
	if !twoBranches.Load() {
		t.Fatal("failed before the second local commit")
	}
	t.Log("failed HTTP response after both local commits rolled back both databases")
	loseReply.Store(false)
	before := calls.Load()
	post(orderURL+"/orders/1/2", 409, nil)
	if calls.Load() != before {
		t.Fatal("duplicate request deducted stock")
	}
	verify(1, 8)
	t.Logf("duplicate order left inventory unchanged, %d downstream requests", calls.Load())

	if os.Getenv("GBL_SEATA_TEST_PANIC") == "1" {
		twoBranches.Store(false)
		post(orderURL+"/test/abort/5/1", 409, nil)
		if !twoBranches.Load() {
			t.Fatal("panic test did not commit both branches")
		}
		verify(1, 8)
		t.Log("Mapper panic rolled back both databases and preserved the driver error")
	}

	// Interrupt the TM after both local commits but before it can decide.
	// Only the real TC can time out the global transaction and roll it back.
	// 两个本地事务提交后，在 TM 作出决议前将其中断，由真实 TC 在全局事务超时后执行回滚。
	done := make(chan error, 1)
	go func() {
		resp, err := cl.Post(orderURL+"/orders/4/4", "", nil)
		if resp != nil {
			resp.Body.Close()
		}
		done <- err
	}()
	select {
	case <-written:
		crash()
	case <-time.After(8 * time.Second):
		t.Fatal("did not reach both local commits")
	}
	if err := <-done; err == nil {
		t.Fatal("request unexpectedly completed before crash")
	}
	var count, left int
	if err := orders.QueryRow("SELECT COUNT(*) FROM purchase_order").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if err := stock.QueryRow("SELECT available FROM inventory WHERE id=1").Scan(&left); err != nil {
		t.Fatal(err)
	}
	if count != 2 || left != 4 {
		t.Fatalf("expected unconfirmed local writes, orders=%d, stock=%d", count, left)
	}
	launch(t, "order", orderDSN, token, p)
	verify(1, 8)
	t.Log("after TM crash and restart Seata Server timed out the transaction and restored both databases")
}
