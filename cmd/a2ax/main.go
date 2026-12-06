package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ariacompute/a2ax"
)

const wellKnownAgentCardPath = "/.well-known/agent-card.json"

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}

	switch args[0] {
	case "validate":
		return runValidate(args[1:], stdout, stderr)
	case "serve":
		return runServe(args[1:], stdout, stderr)
	case "invoke":
		return runInvoke(args[1:], stdout, stderr)
	case "-h", "--help", "help":
		usage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n", args[0])
		usage(stderr)
		return 2
	}
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: a2ax <command> [options]")
	fmt.Fprintln(w, "commands:")
	fmt.Fprintln(w, "  validate  load and validate configuration")
	fmt.Fprintln(w, "  serve     start the A2A gateway")
	fmt.Fprintln(w, "  invoke    call the configured upstream directly")
	fmt.Fprintln(w, "options:")
	fmt.Fprintln(w, "  --config PATH    declarative config (default a2ax.yml)")
	fmt.Fprintln(w, "  --env-file PATH  credential values (default .env; empty means process env only)")
	fmt.Fprintln(w, "  --addr ADDR      override server.listen")
	fmt.Fprintln(w, "  --public-url URL override agent.public_url")
}

func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

func runValidate(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("validate", stderr)
	configPath := fs.String("config", "a2ax.yml", "declarative config path")
	envFile := fs.String("env-file", ".env", "credential values file")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg, err := a2ax.LoadConfig(*configPath, *envFile)
	if err != nil {
		fmt.Fprintf(stderr, "configuration error: %v\n", err)
		return 1
	}
	if _, err := a2ax.NewUpstream(cfg.Upstream); err != nil {
		fmt.Fprintf(stderr, "upstream error: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "configuration OK\nagent: %s\nupstream: %s\n", cfg.Agent.Name, cfg.Upstream.Type)
	return 0
}

func runServe(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("serve", stderr)
	configPath := fs.String("config", "a2ax.yml", "declarative config path")
	envFile := fs.String("env-file", ".env", "credential values file")
	addr := fs.String("addr", "", "override server.listen")
	publicURL := fs.String("public-url", "", "override agent.public_url")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg, err := a2ax.LoadConfig(*configPath, *envFile)
	if err != nil {
		fmt.Fprintf(stderr, "configuration error: %v\n", err)
		return 1
	}
	if *addr != "" {
		cfg.Server.Addr = *addr
	}
	if *publicURL != "" {
		cfg.Agent.PublicURL = *publicURL
	}

	gateway, err := a2ax.NewGateway(cfg)
	if err != nil {
		fmt.Fprintf(stderr, "gateway error: %v\n", err)
		return 1
	}

	cardURL, err := url.JoinPath(cfg.Agent.PublicURL, wellKnownAgentCardPath)
	if err != nil {
		fmt.Fprintf(stderr, "invalid public URL: %v\n", err)
		return 1
	}
	rpcURL, err := url.JoinPath(cfg.Agent.PublicURL, cfg.Server.JSONRPCPath)
	if err != nil {
		fmt.Fprintf(stderr, "invalid public URL: %v\n", err)
		return 1
	}

	server := &http.Server{
		Addr:              cfg.Server.Addr,
		Handler:           gateway.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	serverErr := make(chan error, 1)
	go func() {
		serverErr <- server.ListenAndServe()
	}()

	fmt.Fprintf(stdout, "A2A agent card: %s\nJSON-RPC endpoint: %s\n", cardURL, rpcURL)

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)

	select {
	case err := <-serverErr:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintf(stderr, "server error: %v\n", err)
			return 1
		}
		return 0
	case <-signals:
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			fmt.Fprintf(stderr, "shutdown error: %v\n", err)
			return 1
		}
		return 0
	}
}

func runInvoke(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet("invoke", stderr)
	configPath := fs.String("config", "a2ax.yml", "declarative config path")
	envFile := fs.String("env-file", ".env", "credential values file")
	text := fs.String("text", "", "prompt text")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if strings.TrimSpace(*text) == "" {
		fmt.Fprintln(stderr, "--text is required")
		return 2
	}

	cfg, err := a2ax.LoadConfig(*configPath, *envFile)
	if err != nil {
		fmt.Fprintf(stderr, "configuration error: %v\n", err)
		return 1
	}
	adapter, err := a2ax.NewUpstream(cfg.Upstream)
	if err != nil {
		fmt.Fprintf(stderr, "upstream error: %v\n", err)
		return 1
	}
	response, err := a2ax.CallUpstream(context.Background(), adapter, a2ax.UpstreamRequest{Prompt: *text})
	if err != nil {
		fmt.Fprintf(stderr, "upstream error: %v\n", err)
		return 1
	}

	fmt.Fprintln(stdout, response.Text)
	return 0
}
