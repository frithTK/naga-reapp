package main

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"flag"

	"restore/core/apple"
	"restore/core/devices"
	"restore/core/env"
	"restore/core/rpc"
	"restore/core/service"
)

func main() {
	ipatool := flag.String("ipatool", "", "path to ipatool")
	ios := flag.String("ios", "", "path to go-ios")
	logFile := flag.String("log-file", "", "core log file")
	flag.Parse()

	paths := env.Resolve(*ipatool, *ios, *logFile)
	logger, closer, err := env.OpenLogger(paths.LogFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "log: %v\n", err)
	}
	if closer != nil {
		defer closer.Close()
	}

	accounts, err := env.LoadAccounts("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "accounts: %v\n", err)
		accounts = &env.Accounts{Slots: map[string]env.Slot{}, KeychainPassphrase: "restore-local-keychain"}
	}

	logger.Info("naga-core starting",
		"version", rpc.Version,
		"ipatool", paths.Ipatool,
		"ios", paths.IOS,
		"log", paths.LogFile,
		"keyring", service.KeyringNote(),
	)

	_ = os.MkdirAll(paths.IPADir, 0o700)
	_ = os.MkdirAll(paths.IconsDir, 0o700)
	_ = os.MkdirAll(paths.MetaDir, 0o700)
	_ = os.MkdirAll(filepath.Dir(paths.LogFile), 0o700)

	srv := rpc.NewServer(logger)
	storeQ := rpc.NewSerial(time.Second)
	iosQ := rpc.NewSerial(0)

	ap := apple.New(paths.Ipatool, accounts.KeychainPassphrase, logger, storeQ, srv.Emit, paths)
	dev := &devices.Client{Bin: paths.IOS, Log: logger, Queue: iosQ, Emit: srv.Emit, IPADir: paths.IPADir}
	service.New(paths, accounts, srv, ap, dev)

	if err := srv.Serve(os.Stdin, os.Stdout); err != nil {
		logger.Error("serve", "err", err)
		os.Exit(1)
	}
}
