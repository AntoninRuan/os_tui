package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/AntoninRuan/os_tui/internal/cloud"
	"github.com/AntoninRuan/os_tui/internal/ui"
)

func main() {
	opts := ui.Options{Clouds: cloud.Clouds, Load: cloud.Load}
	flag.StringVar(&opts.Cloud, "cloud", os.Getenv("OS_CLOUD"), "cloud of clouds.yaml (default: $OS_CLOUD)")
	flag.StringVar(&opts.Region, "region", "", "region (default: the cloud's one)")
	flag.BoolVar(&opts.NoCache, "no-cache", false, "do not cache the token in the kernel keyring")
	flag.BoolVar(&opts.ReadOnly, "readonly", false, "refuse every change")
	flag.BoolVar(&opts.Admin, "admin", false, "show the admin resources and fields even without the admin role")
	flag.DurationVar(&opts.Refresh, "refresh", 30*time.Second, "auto-refresh interval, 0 to disable")
	flag.Parse()

	if err := ui.Run(opts); err != nil {
		fmt.Fprintln(os.Stderr, "ostui:", err)
		os.Exit(1)
	}
}
