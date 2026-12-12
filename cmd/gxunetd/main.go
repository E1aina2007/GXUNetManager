package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/E1aina2007/GXUNetManager/internal/control"
	"github.com/E1aina2007/GXUNetManager/internal/daemon"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	endpoint, err := control.UserEndpoint()
	if err != nil {
		return err
	}
	// 先取得用户独占的本机端点，避免两个服务同时开始检测
	listener, err := endpoint.Listen()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return daemon.Serve(ctx, listener)
}
