// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Build the workspace CLI natively, then cross-compile both demo services.
// Run with go run ./build from the deploy directory.
// 在 deploy 目录执行 go run ./build，先为本机构建工作区 CLI，再交叉编译两个示例服务。
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func run(dir, bin string, env []string, args ...string) error {
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), env...)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s in %s: %w", bin, dir, err)
	}
	return nil
}

func build(arch string) error {
	if arch != "amd64" && arch != "arm64" {
		return fmt.Errorf("unsupported Linux architecture %q", arch)
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	if _, err = os.Stat("Dockerfile"); err != nil {
		return fmt.Errorf("run from governance/deploy: %w", err)
	}
	temp, err := os.MkdirTemp("", "gbl-deploy-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	cli := filepath.Join(temp, "gbl")
	if runtime.GOOS == "windows" {
		cli += ".exe"
	}
	if err := run("../../../../cli", "go", nil, "build", "-o", cli, "./cmd/gbl"); err != nil {
		return err
	}
	out := filepath.Join(dir, "bin")
	if err := os.MkdirAll(out, 0755); err != nil {
		return err
	}
	env := []string{"GOOS=linux", "GOARCH=" + arch, "CGO_ENABLED=0"}
	for _, name := range []string{"user-service", "order-service"} {
		fmt.Printf("Building %s for linux/%s\n", name, arch)
		if err := run("../"+name, cli, env, "build", "-tags=gbl_deploy", "-trimpath", "-ldflags=-s -w", "-o", filepath.Join(out, name), "."); err != nil {
			return err
		}
	}
	return run(".", "go", env, "build", "-trimpath", "-ldflags=-s -w", "-o", filepath.Join(out, "check"), "./check")
}

func main() {
	arch := flag.String("arch", runtime.GOARCH, "Linux target architecture (amd64 or arm64)")
	flag.Parse()
	if err := build(*arch); err != nil {
		log.Fatal(err)
	}
}
