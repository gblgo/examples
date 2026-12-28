// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Opt-in test against an isolated local Nacos server. See the example README.
// 按需运行此测试，使用隔离的本地 Nacos 服务。启动方法见示例 README。
package acceptance

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/common/constant"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
)

type processLog struct {
	data     bytes.Buffer
	rejected atomic.Bool
}

func (l *processLog) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte("stock requires a warehouse")) {
		l.rejected.Store(true)
	}
	return l.data.Write(p)
}

func TestStage3(t *testing.T) {
	address := os.Getenv("GBL_E2E_NACOS")
	if address == "" {
		t.Skip("set GBL_E2E_NACOS to a dedicated local test server")
	}
	host, port, err := net.SplitHostPort(address)
	p, portErr := strconv.ParseUint(port, 10, 16)
	if err != nil || host != "127.0.0.1" || portErr != nil || p == 0 || p > 64535 {
		t.Fatal("expected 127.0.0.1:port")
	}
	group := fmt.Sprintf("GBL_TEST_%d", time.Now().UnixNano())
	tmp := t.TempDir()
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	param := vo.NacosClientParam{ClientConfig: &constant.ClientConfig{
		TimeoutMs: 5000, LogDir: tmp, CacheDir: tmp, LogLevel: "warn", NotLoadCacheAtStart: true, UpdateCacheWhenEmpty: true,
		Username: os.Getenv("GBL_CLOUD_NACOS_USERNAME"), Password: os.Getenv("GBL_CLOUD_NACOS_PASSWORD"),
	}, ServerConfigs: []constant.ServerConfig{{IpAddr: host, Port: p}}}
	center, err := clients.NewConfigClient(param)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(center.CloseClient)
	key := vo.ConfigParam{DataId: "inventory-service.yaml", Group: group, Type: "yaml"}
	t.Cleanup(func() {
		if ok, err := center.DeleteConfig(key); err != nil || !ok {
			t.Errorf("delete test document %s: %v", group, err)
		}
	})
	publish := func(quantity int) {
		t.Helper()
		doc := key
		doc.Content = fmt.Sprintf("gbl:\n  business:\n    stock:\n      available: %d\n      warehouse: west\n      enabled: true\n", quantity)
		if ok, err := center.PublishConfig(doc); err != nil || !ok {
			t.Fatalf("publish: %v", err)
		}
	}
	publish(42)
	naming, err := clients.NewNamingClient(param)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(naming.CloseClient)

	env := []string{}
	for _, s := range os.Environ() {
		if !strings.HasPrefix(s, "GBL_") || strings.HasPrefix(s, "GBL_CLOUD_NACOS_USERNAME=") || strings.HasPrefix(s, "GBL_CLOUD_NACOS_PASSWORD=") {
			env = append(env, s)
		}
	}
	env = append(env, "GBL_CLOUD_NACOS_SERVER_ADDR="+address, "GBL_CLOUD_NACOS_DISCOVERY_GROUP="+group, "GBL_CLOUD_NACOS_CONFIG_GROUP="+group)
	binDir := os.Getenv("GBL_E2E_BIN")
	cli := os.Getenv("GBL_E2E_CLI")
	if cli == "" {
		cli = "gbl"
	}
	java := os.Getenv("GBL_E2E_JAVA")
	if java == "" {
		java = "java"
	}
	built := map[string]string{}
	logs := map[string]*processLog{}
	start := func(service string, settings ...string) string {
		t.Helper()
		ln, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := ln.Addr().String()
		_, port, _ := net.SplitHostPort(addr)
		defer ln.Close()
		dir := filepath.Join(root, service)
		var cmd *exec.Cmd
		if service == "spring-cloud-service" {
			jar := filepath.Join(dir, "target", "spring-cloud-service.jar")
			if _, err := os.Stat(jar); err != nil {
				t.Fatal("build spring-cloud-service with mvn package first")
			}
			cmd = exec.Command(java, "-Xmx384m", "-XX:ActiveProcessorCount=4", "-Duser.home="+tmp, "-jar", jar, "--server.port="+port)
			dir = tmp
		} else {
			name := service
			if runtime.GOOS == "windows" {
				name += ".exe"
			}
			exe := filepath.Join(binDir, name)
			if binDir == "" {
				exe = filepath.Join(tmp, name)
				if built[service] == "" {
					build := exec.Command(cli, "build", "-o", exe, ".")
					build.Dir = dir
					if out, err := build.CombinedOutput(); err != nil {
						t.Fatalf("build %s: %v %s", service, err, out)
					}
					built[service] = exe
				}
			}
			cmd = exec.Command(exe)
		}
		cmd.Dir = dir
		cmd.Env = append(append([]string{}, env...), "GBL_SERVER_PORT="+port, "LOCALAPPDATA="+tmp, "XDG_CACHE_HOME="+tmp)
		cmd.Env = append(cmd.Env, settings...)
		var log processLog
		logs["http://"+addr] = &log
		cmd.Stdout = &log
		cmd.Stderr = &log
		ln.Close()
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			if t.Failed() {
				s := log.data.String()
				t.Logf("%s: %s", service, s[max(0, len(s)-1500):])
			}
		})
		return "http://" + addr
	}
	local := start("inventory-service", "GBL_CLOUD_NACOS_DISCOVERY_ENABLED=false", "GBL_CLOUD_NACOS_SERVER_ADDR=invalid")
	only := start("inventory-service", "GBL_CLOUD_NACOS_DISCOVERY_ENABLED=false", "GBL_CLOUD_NACOS_CONFIG_ENABLED=true")
	both := start("inventory-service", "GBL_PROFILES_ACTIVE=remote", "GBL_BUSINESS_STOCK_WAREHOUSE=fixed")
	user := start("user-service")
	order := start("order-service")
	spring := start("spring-cloud-service")
	check := func(path string, status int, want map[string]any, timeout time.Duration) {
		t.Helper()
		end := time.Now().Add(timeout)
		for {
			var got map[string]any
			code := 0
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
			if err != nil {
				cancel()
				t.Fatal(err)
			}
			req.Header.Set("X-Trace-Id", "stage3")
			res, err := http.DefaultClient.Do(req)
			if err == nil {
				code = res.StatusCode
				err = json.NewDecoder(res.Body).Decode(&got)
				res.Body.Close()
			}
			cancel()
			matches := err == nil && code == status
			for k, v := range want {
				if got[k] != v {
					matches = false
				}
			}
			if matches {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("%s: wanted %d %v, got %d %v (%v)", path, status, want, code, got, err)
			}
			time.Sleep(150 * time.Millisecond)
		}
	}
	const wait = 35 * time.Second
	stock := func(url string, n float64, warehouse string) {
		t.Helper()
		check(url+"/stock", 200, map[string]any{"available": n, "warehouse": warehouse, "enabled": true}, wait)
	}
	stock(local, 10, "local")
	stock(only, 42, "west")
	stock(both, 42, "fixed")
	list, err := naming.SelectAllInstances(vo.SelectAllInstancesParam{ServiceName: "inventory-service", GroupName: group})
	if err != nil || len(list) != 1 || fmt.Sprintf("http://%s:%d", list[0].Ip, list[0].Port) != both {
		t.Fatalf("unexpected inventory registrations: %+v %v", list, err)
	}
	t.Log("PASS local, discovery only, config only and combined startup")
	publish(73)
	stock(only, 73, "west")
	stock(both, 73, "fixed")
	publish(-5)
	end := time.Now().Add(wait)
	for !logs[only].rejected.Load() || !logs[both].rejected.Load() {
		if time.Now().After(end) {
			t.Fatal("inventory did not observe and reject the invalid document")
		}
		time.Sleep(100 * time.Millisecond)
	}
	check(only+"/stock", 200, map[string]any{"available": 73.0}, 0)
	check(both+"/stock", 200, map[string]any{"available": 73.0}, 0)
	publish(88)
	stock(only, 88, "west")
	stock(both, 88, "fixed")
	stock(local, 10, "local")
	t.Log("PASS initial config, refresh, rejected invalid update, recovery and environment precedence")
	for _, tc := range []struct{ url, instance, dir string }{
		{order, "spring-cloud-service", "Go to Java"},
		{spring, strings.TrimPrefix(user, "http://"), "Java to Go"},
	} {
		check(tc.url+"/interop/42", 200, map[string]any{"id": 42.0, "instance": tc.instance, "trace": "stage3"}, wait)
		check(tc.url+"/interop/0", 422, map[string]any{"code": "INVALID_USER"}, 0)
		started := time.Now()
		check(tc.url+"/interop/-1", 504, map[string]any{"code": "UPSTREAM_TIMEOUT"}, 0)
		if elapsed := time.Since(started); elapsed >= 2*time.Second {
			t.Errorf("%s deadline took %s", tc.dir, elapsed)
		}
		t.Logf("PASS %s: 200 + trace, 422 business error, 504 after %s", tc.dir, time.Since(started).Round(time.Millisecond))
	}
	// Nacos picks randomly. Wait for both instances without assuming any order.
	// Nacos 随机选择实例，等待两个实例都被选中，不限定顺序。
	checkUser := func(endpoint string) {
		check(order+"/orders/42/user", 200, map[string]any{
			"id": 42.0, "instance": strings.TrimPrefix(endpoint, "http://"), "trace": "stage3",
		}, wait)
	}
	checkUser(user)
	other := start("user-service")
	checkUser(other)
	checkUser(user)
	t.Log("PASS Nacos SDK selected both Go instances after a membership update")
}
