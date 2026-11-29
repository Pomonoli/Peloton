package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// newHealthcheckCmd probes the running server from its shell-free image.
func newHealthcheckCmd() *cobra.Command {
	var baseURL string
	var ready bool
	cmd := &cobra.Command{
		Use:   "healthcheck",
		Short: "Check the local server's liveness or readiness",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			base := baseURL
			if base == "" {
				var err error
				base, err = localHealthcheckURL()
				if err != nil {
					return err
				}
			}
			path := "/healthz"
			var out io.Writer
			if ready {
				path = "/readyz"
				out = cmd.OutOrStdout()
			}
			return runHealthcheck(cmd.Context(), base, path, out)
		},
	}
	cmd.Flags().StringVar(&baseURL, "base-url", "", "Origin to probe, defaults to the local HTTP listener")
	cmd.Flags().BoolVar(&ready, "ready", false, "Probe readiness and print dependency status")
	return cmd
}

func runHealthcheck(ctx context.Context, base, path string, out io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+path, nil)
	if err != nil {
		return err
	}
	client := &http.Client{
		Transport: &http.Transport{}, // Always probe directly, even with HTTP_PROXY set.
		Timeout:   5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	defer client.CloseIdleConnections()
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s probe failed: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if out != nil {
		if _, err := io.Copy(out, io.LimitReader(resp.Body, 4096)); err != nil {
			return err
		}
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned HTTP %d", path, resp.StatusCode)
	}
	return nil
}

func localHealthcheckURL() (string, error) {
	addr := os.Getenv("CAIRN_HTTP_ADDR")
	if addr == "" {
		addr = "0.0.0.0:8080"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", fmt.Errorf("healthcheck: invalid CAIRN_HTTP_ADDR: %w", err)
	}
	switch host {
	case "", "0.0.0.0":
		host = "127.0.0.1"
	case "::":
		host = "::1"
	}
	scheme := "http"
	if os.Getenv("CAIRN_HTTP_TLS_CERT_FILE") != "" {
		scheme = "https"
	}
	return scheme + "://" + net.JoinHostPort(host, port), nil
}
