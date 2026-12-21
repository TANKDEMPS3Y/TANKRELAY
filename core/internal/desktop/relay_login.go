package desktop

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/armanlife/arman-vpn-client/core/internal/service"
)

// RunRelayLogin has the app's stdin lifetime, without any VPN desktop hooks.
func RunRelayLogin(paths service.DataPaths) error {
	d, err := service.NewDaemon(paths, false)
	if err != nil {
		return err
	}
	stop := newStopRequest()
	d.ExitApp = func() { stop.request("login window closed") }
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	go watchParent(os.Stdin, func() { stop.request("login parent exited") })
	done := make(chan error, 1)
	go func() { done <- d.RunRelayLogin() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	case <-stop.ch:
	}
	d.ShutdownRelayLogin()
	return <-done
}
