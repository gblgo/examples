// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Run only with dedicated local RocketMQ resources. See ../README.md.
// 仅使用专用的本地 RocketMQ 资源运行，具体步骤见 ../README.md。
package acceptance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type stats struct{ Available, Orders, Publications, Deliveries, Redeliveries int }

func start(t *testing.T, dir, name, bin, proxy string) (string, func()) {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	cfg, err := os.ReadFile(filepath.Join("..", name, "application.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "application.yaml"), cfg, 0600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	cmd := exec.Command(filepath.Join(bin, name))
	cmd.Dir = dir
	log := new(bytes.Buffer)
	cmd.Stdout = log
	cmd.Stderr = log
	stop := filepath.Join(dir, fmt.Sprintf("stop-%d", port))
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(kv), "GBL_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, fmt.Sprintf("GBL_SERVER_PORT=%d", port), "GBL_CLOUD_ROCKETMQ_ENDPOINT="+proxy,
		"GBL_BUSINESS_FAIL_AFTER_COMMIT=true", "CHECK_STOP="+stop, "rocketmq.client.logRoot="+dir,
		"rocketmq.client.logLevel=warn")
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	stopped := false
	shutdown := func() {
		if stopped {
			return
		}
		stopped = true
		_ = os.WriteFile(stop, nil, 0600)
		if runtime.GOOS != "windows" {
			_ = cmd.Process.Signal(os.Interrupt)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			<-done
			if runtime.GOOS != "windows" || os.Getenv("GBL_VERIFY_DRAIN") == "1" {
				t.Error("shutdown timeout", name)
			}
		}
		if t.Failed() {
			t.Logf("%s: %.1600s", name, log.String())
		}
	}
	t.Cleanup(shutdown)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	for until := time.Now().Add(17 * time.Second); time.Now().Before(until); {
		select {
		case err := <-done:
			stopped = true
			t.Fatalf("%s failed to start: %v %.1800s", name, err, log.String())
		default:
		}
		if conn, err := net.DialTimeout("tcp", addr, 150*time.Millisecond); err == nil {
			conn.Close()
			return "http://" + addr, shutdown
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("startup timeout", name)
	return "", nil
}

func TestRocketMQ(t *testing.T) {
	bin, proxy := os.Getenv("GBL_ROCKETMQ_BIN"), os.Getenv("GBL_ROCKETMQ_TEST_PROXY")
	if bin == "" || proxy == "" {
		t.Skip("set GBL_ROCKETMQ_BIN and GBL_ROCKETMQ_TEST_PROXY for an isolated test cluster")
	}
	host, _, err := net.SplitHostPort(proxy)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		t.Fatal("use a dedicated loopback proxy")
	}
	bin, err = filepath.Abs(bin)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	stock, stop := start(t, dir, "stock-service", bin, proxy)
	order, _ := start(t, t.TempDir(), "order-service", bin, proxy)
	httpClient := &http.Client{Timeout: 12 * time.Second}
	t.Cleanup(httpClient.CloseIdleConnections)
	publish := func() {
		t.Helper()
		res, err := httpClient.Post(order+"/orders/87", "application/json", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 {
			t.Fatalf("publish: %d %s", res.StatusCode, data)
		}
	}
	read := func() stats {
		t.Helper()
		res, err := httpClient.Get(stock + "/stock")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var st stats
		if err = json.NewDecoder(res.Body).Decode(&st); err != nil {
			t.Fatal(err)
		}
		return st
	}
	wait := func(want, published int) {
		t.Helper()
		var got stats
		for until := time.Now().Add(40 * time.Second); time.Now().Before(until); {
			got = read()
			if got.Deliveries >= want && got.Publications == published {
				if got.Available != 999 || got.Orders != 1 {
					t.Fatalf("duplicate deduction: %+v", got)
				}
				t.Logf("stock %+v", got)
				return
			}
			time.Sleep(200 * time.Millisecond)
		}
		t.Fatalf("expected %d deliveries, got %+v", want, got)
	}
	if st := read(); st.Available != 1000 || st.Orders != 0 {
		t.Fatalf("unclean test environment: %+v", st)
	}
	publish()
	wait(1, 1)
	wait(2, 1)
	if read().Redeliveries == 0 {
		t.Fatal("expected broker redelivery")
	}
	stop()
	stock, _ = start(t, dir, "stock-service", bin, proxy)
	prior := read()
	if prior.Orders != 1 || prior.Available != 999 {
		t.Fatal("lost reservation after restart")
	}
	publish()
	wait(prior.Deliveries+1, 2)
	// Allow a complete invisibility window and the broker's retry delay.
	// 为完整的消息不可见时间和代理端的重试延迟留出时间。
	final := read()
	time.Sleep(17 * time.Second)
	if again := read(); again != final {
		t.Fatalf("unexpected delivery after successful ACK: %+v -> %+v", final, again)
	}
	t.Log("broker retry and duplicate publication after restart consumed one stock unit")
}
