// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

// Command keys creates a fresh RSA pair for the local login demo.
// keys 命令为本地登录示例生成一对 RSA 密钥。
package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"log"
	"os"
)

func main() {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		log.Fatal(err)
	}
	pub, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		log.Fatal(err)
	}
	// Refuse to overwrite a previous run's key pair.
	// 目录已存在时退出，避免覆盖之前生成的密钥。
	if err := os.Mkdir(".local", 0700); err != nil {
		log.Fatal(err)
	}
	write(".local/private.pem", "RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(key))
	write(".local/public.pem", "PUBLIC KEY", pub)
}

func write(path, kind string, der []byte) {
	data := pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: der})
	if err := os.WriteFile(path, data, 0600); err != nil {
		log.Fatal(err)
	}
}
