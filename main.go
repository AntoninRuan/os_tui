package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/AntoninRuan/os_tui/internal/cloud"
	"github.com/AntoninRuan/os_tui/internal/demo"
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
	fake := flag.Bool("demo", false, "use an in-memory fake cloud")
	flag.Parse()

	if *fake {
		s := demo.Start()
		defer s.Close()
		opts.Cloud, opts.NoCache = "demo", true
		opts.Clouds = func() ([]string, error) { return []string{"demo"}, nil }
		opts.Load = func(_, region string) (*cloud.Config, error) { return s.Config(region), nil }
	}
	if err := ui.Run(opts); err != nil {
		fmt.Fprintln(os.Stderr, "ostui:", err)
		os.Exit(1)
	}
}
