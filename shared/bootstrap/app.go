package bootstrap

import (
	"github.com/suprt/trading/shared/grpcServer"
	"go.uber.org/fx"
	"go.uber.org/zap"
)

func NewApp(opts Options) *fx.App { //TODO: передавать значения на прямую

	return fx.New(
		fx.Provide(func() grpcServer.Addr {
			return grpcServer.Addr(opts.Addr)
		}),
		fx.Provide(func() grpcServer.MaxRecvMsgSize {
			return grpcServer.MaxRecvMsgSize(opts.MaxRecvMsgSize)
		}),
		fx.Provide(func() grpcServer.MaxSendMsgSize {
			return grpcServer.MaxSendMsgSize(opts.MaxSendMsgSize)
		}),
		fx.Provide(func() *zap.Logger {
			return opts.Log
		}),
		fx.StartTimeout(opts.StartTimeout),
		fx.StopTimeout(opts.StopTimeout),
		fx.Provide(grpcServer.New),
		fx.Options(opts.Modules...))
}
