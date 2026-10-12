package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	gallerycast "github.com/reveries-gallery/reveries/go/internal/cast"
)

func runCastCLI(ctx context.Context, invocation cliInvocation, runtime cliRuntime) error {
	serverURL := stringValue(invocation.values["serverUrl"], "")
	if serverURL == "" {
		return fmt.Errorf("cast requires --server-url")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{
		MinVersion: tls.VersionTLS12,
		// The caller explicitly controls certificate verification with --insecure.
		InsecureSkipVerify: boolValue(invocation.values["insecure"], false), //nolint:gosec
	}
	client := &http.Client{Timeout: 30 * time.Second, Transport: transport}
	media, err := gallerycast.GalleryMedia(ctx, serverURL, stringValue(invocation.values["query"], ""), int(numberValue(invocation.values["maxPreviewSize"], 1920)), boolValue(invocation.values["reverse"], false), client)
	if err != nil {
		return &cliExitError{Code: 1, Err: err}
	}
	var proxy *gallerycast.Proxy
	if boolValue(invocation.values["proxy"], true) {
		proxy, media, err = gallerycast.NewProxy(gallerycast.ProxyOptions{
			ServerURL: serverURL,
			Host:      stringValue(invocation.values["proxyIp"], ""),
			Port:      int(numberValue(invocation.values["port"], 38891)),
			Insecure:  boolValue(invocation.values["insecure"], false),
		}, media)
		if err != nil {
			return &cliExitError{Code: 1, Err: err}
		}
		defer func() { _ = proxy.Close() }()
		if _, err := fmt.Fprintf(runtime.out, "serving cast media at %s\n", proxy.BaseURL); err != nil {
			return err
		}
	}
	address := runtime.env["REVERIES_CAST_ADDRESS"]
	name := address
	if address == "" {
		device, err := gallerycast.Discover(ctx, 10*time.Second)
		if err != nil {
			return &cliExitError{Code: 1, Err: err}
		}
		address = net.JoinHostPort(device.Host, strconv.Itoa(device.Port))
		name = device.Name
	}
	if _, err := fmt.Fprintf(runtime.out, "casting %d entries to %s\n", len(media), name); err != nil {
		return err
	}
	delay := time.Duration(numberValue(invocation.values["delay"], 5) * float64(time.Second))
	player := gallerycast.Player{Address: address}
	if proxy != nil {
		err = playWithCastProxy(ctx, proxy, func(playCtx context.Context) error {
			return player.Play(playCtx, media, delay, boolValue(invocation.values["random"], false))
		})
	} else {
		err = player.Play(ctx, media, delay, boolValue(invocation.values["random"], false))
	}
	if err != nil {
		return &cliExitError{Code: 1, Err: err}
	}
	return nil
}

func playWithCastProxy(
	ctx context.Context,
	proxy *gallerycast.Proxy,
	play func(context.Context) error,
) error {
	playCtx, cancelPlay := context.WithCancel(ctx)
	defer cancelPlay()
	serveErrors := make(chan error, 1)
	go func() {
		serveErrors <- proxy.Serve()
		cancelPlay()
	}()
	playErr := play(playCtx)
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
	shutdownErr := proxy.Shutdown(shutdownCtx)
	cancelShutdown()
	serveErr := <-serveErrors
	if serveErr != nil {
		return serveErr
	}
	return errors.Join(playErr, shutdownErr)
}
