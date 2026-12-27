package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
)

const protocolVersion = 1

func main() {
	if err := run(); err != nil {
		log.Printf("fatal %v", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := parseRuntimeConfig(os.Args[1:], os.LookupEnv)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Println("usage: ai-draw-backend -data-dir <dir> -token <token> [-port <0|1024-65535>]")
			return nil
		}
		return err
	}

	dirLock, err := acquireDataDirLock(cfg.DataDir)
	if err != nil {
		return err
	}
	defer func() { _ = dirLock.Close() }()

	direct, err := newDirectServer(cfg.Token, cfg.DataDir)
	if err != nil {
		return err
	}
	defer direct.dispose()

	bindAddr := fmt.Sprintf("127.0.0.1:%d", cfg.Port)
	listener, err := net.Listen("tcp", bindAddr)
	if err != nil {
		return fmt.Errorf("failed to bind local websocket %s: %w", bindAddr, err)
	}

	server := &http.Server{Handler: direct}

	addr := listener.Addr().(*net.TCPAddr)
	if err := writeReady(addr.Port); err != nil {
		_ = listener.Close()
		return err
	}
	log.Printf("ready {\"url\":\"ws://127.0.0.1:%d\"}", addr.Port)

	return server.Serve(listener)
}

func writeReady(port int) error {
	ready := map[string]any{
		"type": "ready",
		"ipc": map[string]any{
			"mode":            "direct",
			"transport":       "local-websocket",
			"url":             fmt.Sprintf("ws://127.0.0.1:%d", port),
			"protocolVersion": protocolVersion,
		},
	}
	line, err := json.Marshal(ready)
	if err != nil {
		return fmt.Errorf("marshal ready frame failed: %w", err)
	}
	fmt.Println(string(line))
	return nil
}
