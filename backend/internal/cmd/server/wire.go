//go:build wireinject
// +build wireinject

package main

import (
	"github.com/go-kratos/kratos/v3"
	"github.com/google/wire"
	kratosedu "github.com/liujitcn/kratos-edu/backend"
	"github.com/liujitcn/kratos-kit/bootstrap"
)

// NewApp 通过项目根包的 ProviderSet 创建独立应用。
func NewApp(ctx *bootstrap.Context) (*kratos.App, func(), error) {
	panic(wire.Build(kratosedu.ProviderSet))
}
