// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Opt-in cross-process test. The two executables must be built by the GBL CLI.
// 按需运行跨进程测试，两个可执行文件都必须由 GBL CLI 构建。
package acceptance

import (
	"bytes"
	"encoding/hex"
	"fmt"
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
	"sync"
	"testing"
	"time"

	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/common/constant"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	pb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

type receiver struct {
	mu    sync.Mutex
	spans map[string][]*pb.Span
}

func (r *receiver) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	var batch collector.ExportTraceServiceRequest
	data, err := io.ReadAll(http.MaxBytesReader(w, req.Body, 4<<20))
	if req.URL.Path != "/v1/traces" || err != nil || proto.Unmarshal(data, &batch) != nil {
		w.WriteHeader(400)
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, rs := range batch.ResourceSpans {
		var service string
		for _, a := range rs.GetResource().GetAttributes() {
			if a.Key == "service.name" {
				service = a.Value.GetStringValue()
			}
		}
		for _, ss := range rs.ScopeSpans {
			r.spans[service] = append(r.spans[service], ss.Spans...)
		}
	}
	w.Header().Set("Content-Type", "application/x-protobuf")
	w.WriteHeader(200)
}

func (r *receiver) connected(traceId, route string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	var in, out, peer *pb.Span
	for service, batch := range r.spans {
		for _, s := range batch {
			if hex.EncodeToString(s.TraceId) != traceId {
				continue
			}
			switch {
			case service == "order-service" && s.Kind == pb.Span_SPAN_KIND_SERVER && s.Name == "GET "+route:
				in = s
			case service == "order-service" && s.Kind == pb.Span_SPAN_KIND_CLIENT:
				out = s
			case service == "user-service" && s.Kind == pb.Span_SPAN_KIND_SERVER && s.Name == "GET /users/{id}":
				peer = s
			}
		}
	}
	return in != nil && out != nil && peer != nil && hex.EncodeToString(in.ParentSpanId) == "0123456789abcdef" && bytes.Equal(in.SpanId, out.ParentSpanId) && bytes.Equal(out.SpanId, peer.ParentSpanId)
}

func eventually(t *testing.T, label string, check func() bool) {
	t.Helper()
	until := time.Now().Add(12 * time.Second)
	for time.Now().Before(until) {
		if check() {
			return
		}
		time.Sleep(80 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", label)
}

func port(t *testing.T) string {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}

type output struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.data.Write(p)
}
func (o *output) String() string { o.mu.Lock(); defer o.mu.Unlock(); return o.data.String() }

func launch(t *testing.T, bin, name string, replace *strings.Replacer, env ...string) *output {
	t.Helper()
	yml, err := os.ReadFile(filepath.Join("..", name, "application.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err = os.WriteFile(filepath.Join(dir, "application.yaml"), []byte(replace.Replace(string(yml))), 0600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	stop := filepath.Join(dir, "stop")
	cmd := exec.Command(filepath.Join(bin, name))
	cmd.Dir = dir
	log := new(output)
	cmd.Stdout = log
	cmd.Stderr = log
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(kv), "GBL_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, "CHECK_STOP="+stop)
	cmd.Env = append(cmd.Env, env...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	t.Cleanup(func() {
		_ = os.WriteFile(stop, nil, 0600)
		if runtime.GOOS != "windows" {
			_ = cmd.Process.Signal(os.Interrupt)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("%s exited: %v", name, err)
			}
		case <-time.After(1500 * time.Millisecond):
			_ = cmd.Process.Kill()
			<-done
		}
		if t.Failed() {
			t.Logf("%s: %.1300s", name, log.String())
		}
	})
	return log
}

// Only an explicitly supplied loopback test server is eligible for configuration writes.
// 只允许向显式指定的本机回环测试服务器写入配置。
func rules(t *testing.T, address string) ([]string, func(int)) {
	host, p, err := net.SplitHostPort(address)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		t.Fatal("GBL_E2E_NACOS must be a loopback test server")
	}
	n, err := strconv.ParseUint(p, 10, 16)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	center, err := clients.NewConfigClient(vo.NacosClientParam{
		ClientConfig:  &constant.ClientConfig{TimeoutMs: 5000, LogDir: dir, CacheDir: dir, LogLevel: "warn", NotLoadCacheAtStart: true},
		ServerConfigs: []constant.ServerConfig{{IpAddr: host, Port: n}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(center.CloseClient)
	key := vo.ConfigParam{DataId: "order-governance.yaml", Group: fmt.Sprintf("GBL_STAGE4_%d", time.Now().UnixNano()), Type: "yaml"}
	publish := func(qps int) {
		doc := key
		doc.Content = fmt.Sprintf("gbl:\n  cloud:\n    sentinel:\n      inbound:\n        - {method: GET, route: \"/limited/{id}\", qps: %d}\n", qps)
		if ok, err := center.PublishConfig(doc); err != nil || !ok {
			t.Fatalf("publish: %v", err)
		}
	}
	publish(1)
	t.Cleanup(func() {
		if ok, err := center.DeleteConfig(key); err != nil || !ok {
			t.Errorf("cleanup: %v", err)
		}
	})
	return []string{"GBL_CLOUD_NACOS_CONFIG_ENABLED=true", "GBL_CLOUD_NACOS_SERVER_ADDR=" + address, "GBL_CLOUD_NACOS_CONFIG_GROUP=" + key.Group}, publish
}

func TestStage4(t *testing.T) {
	bin := os.Getenv("GBL_STAGE4_BIN")
	if bin == "" {
		t.Skip("set GBL_STAGE4_BIN to the directory with both CLI-built services")
	}
	bin, err := filepath.Abs(bin)
	if err != nil {
		t.Fatal(err)
	}
	r := &receiver{spans: make(map[string][]*pb.Span)}
	server := httptest.NewServer(r)
	t.Cleanup(server.Close)
	order, user, metrics, peerMetrics := port(t), port(t), port(t), port(t)
	replace := strings.NewReplacer("9811", order, "9812", user, "9911", metrics, "9912", peerMetrics, "http://127.0.0.1:4318", server.URL)
	var env []string
	var publish func(int)
	if addr := os.Getenv("GBL_E2E_NACOS"); addr != "" {
		env, publish = rules(t, addr)
	}
	launch(t, bin, "user-service", replace)
	log := launch(t, bin, "order-service", replace, env...)
	client := &http.Client{Timeout: 3 * time.Second}
	t.Cleanup(client.CloseIdleConnections)
	get := func(port, path, traceId string) (int, string) {
		req, err := http.NewRequest("GET", "http://127.0.0.1:"+port+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Request-Id", "order-123")
		if traceId != "" {
			req.Header.Set("traceparent", "00-"+traceId+"-0123456789abcdef-01")
		}
		res, err := client.Do(req)
		if err != nil {
			return 0, err.Error()
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, string(data)
	}
	for _, p := range []string{order, user} {
		eventually(t, "HTTP startup", func() bool { status, _ := get(p, "/ready-test", ""); return status == 404 })
	}
	check := func(path, traceId string, status int, part string) {
		t.Helper()
		got, body := get(order, path, traceId)
		if got != status || !strings.Contains(body, part) {
			t.Fatalf("%s got %d %.250s, want %d %s", path, got, body, status, part)
		}
	}
	const syncId = "11111111111111111111111111111111"
	const asyncId = "22222222222222222222222222222222"
	check("/orders/77341/user", syncId, 200, "order-123")
	check("/async/77342", asyncId, 200, "order-123")
	eventually(t, "OTLP parent IDs", func() bool { return r.connected(syncId, "/orders/{id}/user") && r.connected(asyncId, "/async/{id}") })
	t.Log("OTLP server -> client -> server, synchronous and WaitGroup.Go")
	check("/limited/101", "", 200, "101")
	check("/limited/102", "", 429, "")
	check("/orders/0/user", "", 504, "timeout")
	check("/orders/0/user", "", 504, "timeout")
	check("/orders/44/user", "", 200, "\"degraded\":true")
	time.Sleep(1100 * time.Millisecond)
	check("/orders/45/user", "", 200, "order-123")
	check("/orders/46/user", "", 200, "order-123")
	check("/orders/-1/user", "", 502, "unavailable")
	t.Log("429, two timeouts, open circuit, recovery and safe retry")
	status, body := get(metrics, "/metrics", "")
	for _, expected := range []string{"gbl_http_duration_seconds_count", "gbl_http_response_bytes_total", "route=\"/orders/{id}/user\"", "status=\"429\"", "status=\"504\"", "gbl_http_blocked_total", "gbl_http_retries_total", "route=\"<unmatched>\""} {
		if status != 200 || !strings.Contains(body, expected) {
			t.Errorf("missing metric %s", expected)
		}
	}
	if strings.Contains(body, "/77341") || strings.Contains(body, "/77342") || strings.Contains(body, "order-123") {
		t.Error("unbounded labels")
	}
	_, peer := get(peerMetrics, "/metrics", "")
	if !strings.Contains(peer, "route=\"/users/{id}\"") {
		t.Error("missing peer metrics")
	}
	check("/metrics", "", 404, "")
	t.Log("Prometheus templates, response size, statuses, blocks and retries")
	if publish != nil {
		publish(1000)
		eventually(t, "live limit update", func() bool {
			a, _ := get(order, "/limited/1", "")
			b, _ := get(order, "/limited/2", "")
			return a == 200 && b == 200
		})
		publish(0)
		eventually(t, "invalid config rejection", func() bool { return strings.Contains(log.String(), "keeping previous configuration") })
		check("/limited/3", "", 200, "3")
		check("/limited/4", "", 200, "4")
		publish(1)
		eventually(t, "restored limit", func() bool { code, _ := get(order, "/limited/5", ""); return code == 429 })
		t.Log("Nacos live limit 1 -> 1000, rejected 0, restored 1")
	}
}
