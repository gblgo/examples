// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Command demo seeds only the two example documents and checks registration.
// Run from the nacos example root, using the same credentials as both services.
// 在 nacos 示例根目录使用与两个服务相同的凭据运行 demo，仅写入两份示例配置并检查服务注册。
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/nacos-group/nacos-sdk-go/v2/clients"
	"github.com/nacos-group/nacos-sdk-go/v2/common/constant"
	"github.com/nacos-group/nacos-sdk-go/v2/vo"
)

const group = "GBL_TX_DEMO"

var services = []string{"gbl-order-service", "gbl-stock-service"}

func params(dir string) vo.NacosClientParam {
	return vo.NacosClientParam{ClientConfig: &constant.ClientConfig{
		Username: os.Getenv("GBL_CLOUD_NACOS_USERNAME"), Password: os.Getenv("GBL_CLOUD_NACOS_PASSWORD"),
		NotLoadCacheAtStart: true, DisableUseSnapShot: true, UpdateCacheWhenEmpty: true,
		TimeoutMs: 5000, LogLevel: "warn", LogDir: dir, CacheDir: dir,
	}, ServerConfigs: []constant.ServerConfig{{IpAddr: "127.0.0.1", Port: 8848, GrpcPort: 9848}}}
}

func run(mode string) error {
	dir, err := os.MkdirTemp("", "gbl-nacos-demo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	p := params(dir)
	center, err := clients.NewConfigClient(p)
	if err != nil {
		return err
	}
	defer center.CloseClient()
	naming, err := clients.NewNamingClient(p)
	if err != nil {
		return err
	}
	defer naming.CloseClient()
	for i, name := range services {
		key := vo.ConfigParam{DataId: name + ".yaml", Group: group, Type: "yaml"}
		want, err := os.ReadFile(filepath.Join("config", key.DataId))
		if err != nil {
			return err
		}
		current, err := center.GetConfig(key)
		if err != nil {
			return err
		}
		hosts, err := naming.SelectAllInstances(vo.SelectAllInstancesParam{ServiceName: name, GroupName: group})
		if err != nil {
			return err
		}
		if mode == "publish" && current == "" {
			if len(hosts) > 0 {
				return fmt.Errorf("refusing to initialize config for an existing service %s", name)
			}
			key.Content = string(want)
			ok, err := center.PublishConfig(key)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("publication rejected for %s", name)
			}
			fmt.Println("published", group, key.DataId)
			for limit := time.Now().Add(8 * time.Second); time.Now().Before(limit); {
				current, err = center.GetConfig(key)
				if err != nil {
					return err
				}
				if current == key.Content {
					break
				}
				time.Sleep(150 * time.Millisecond)
			}
			if current != key.Content {
				return errors.New("content mismatch after publication")
			}
		}
		if current == "" {
			return fmt.Errorf("missing %s in %s", key.DataId, group)
		}
		fmt.Printf("read %s in %s, matches local YAML: %t, instances: %d\n", key.DataId, group, current == string(want), len(hosts))
		if mode == "status" {
			healthy := false
			for _, h := range hosts {
				fmt.Printf("%s %s:%d healthy=%t enabled=%t weight=%v\n", name, h.Ip, h.Port, h.Healthy, h.Enable, h.Weight)
				if h.Healthy && h.Enable && h.Weight > 0 && h.Ip == "127.0.0.1" && h.Port == uint64(9851+i) {
					healthy = true
				}
			}
			if !healthy {
				return fmt.Errorf("expected healthy local instance for %s", name)
			}
		}
	}
	return nil
}

func main() {
	if len(os.Args) != 2 || os.Args[1] != "publish" && os.Args[1] != "status" {
		fmt.Fprintln(os.Stderr, "usage: go run ./cmd/demo publish|status")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
