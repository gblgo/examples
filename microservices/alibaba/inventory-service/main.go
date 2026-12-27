// Copyright 2026-present lutme. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package main

import (
	"errors"

	_ "github.com/gblgo/cloud-alibaba/nacos"
	"github.com/gblgo/gbl"
	"github.com/gblgo/gbl/boot/config"
)

type Stock struct {
	Available int    `json:"available"`
	Warehouse string `json:"warehouse"`
	Enabled   bool   `json:"enabled"`
}

var stock = config.Bind("business.stock", func(s Stock) error {
	if s.Available < 0 || s.Warehouse == "" {
		return errors.New("stock requires a warehouse and a nonnegative quantity")
	}
	return nil
})

// @Get("/stock")
func inventory() Stock { return stock() }

func main() { gbl.Run() }
