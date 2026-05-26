package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/liuchao/website-mapping-cli/internal/mdns"
	"github.com/liuchao/website-mapping-cli/internal/output"
	"github.com/liuchao/website-mapping-cli/internal/rangeutil"
)

func main() {
	ipFlag := flag.String("ip", "", "IP range: CIDR (192.168.1.0/24) or range (192.168.1.1-192.168.1.254)")
	portFlag := flag.String("port", "*", "Port range: 80,443 or 1-1024 or 5000-5010 or *")
	ifaceFlag := flag.String("iface", "", "Network interface name (optional)")
	timeoutFlag := flag.Duration("timeout", 8*time.Second, "Per-query timeout")
	warnLarge := flag.Bool("allow-large-range", false, "Allow IP ranges larger than /20 for unicast sweep")
	jsonFlag := flag.Bool("json", false, "Output JSON (default: text banner format)")
	flag.Parse()

	if *ipFlag == "" {
		fmt.Fprintln(os.Stderr, "Usage: wmap -ip <CIDR|start-end> [-port <ports>] [-iface eth0]")
		flag.PrintDefaults()
		os.Exit(2)
	}

	ipr, err := rangeutil.ParseIPRange(*ipFlag)
	if err != nil {
		fatal(err)
	}
	pr, err := rangeutil.ParsePortRange(*portFlag)
	if err != nil {
		fatal(err)
	}
	if !*warnLarge {
		if c := ipr.Count(); c > 1024 {
			fmt.Fprintf(os.Stderr, "warning: %d IPs; unicast sweep may be slow. Use -allow-large-range to skip this check.\n", c)
		}
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	sc, err := mdns.NewScanner(mdns.Options{
		IPRange:     ipr,
		PortRange:   pr,
		Iface:       *ifaceFlag,
		Timeout:     *timeoutFlag,
		Concurrency: 48,
	})
	if err != nil {
		fatal(err)
	}
	defer sc.Close()

	fmt.Fprintf(os.Stderr, "scanning mDNS on %s ports %s ...\n", *ipFlag, *portFlag)
	result, err := sc.Run(ctx)
	if err != nil && ctx.Err() == nil {
		fatal(err)
	}

	if *jsonFlag {
		if err := output.FormatJSON(os.Stdout, result); err != nil {
			fatal(err)
		}
	} else {
		if err := output.FormatText(os.Stdout, result); err != nil {
			fatal(err)
		}
	}
	fmt.Fprintf(os.Stderr, "found %d service(s)\n", len(result.Services))
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
