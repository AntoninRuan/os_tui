package resource

import (
	"regexp"
	"strconv"
	"strings"
)

// Command is the openstack CLI equivalent of a form.
type Command struct {
	verb string
	// compute is the microversion to ask for: the CLI defaults to 2.1.
	compute string
	opts    []string
	args    []string
}

// Namer gives what designates an object on the command line: its name when it
// is unique, its ID otherwise.
type Namer func(kind, id string) string

func command(verb string, args ...string) *Command { return &Command{verb: verb, args: args} }

// opt adds options from pairs of flag and value, without the empty ones.
func (c *Command) opt(pairs ...string) *Command {
	for i := 0; i+1 < len(pairs); i += 2 {
		if pairs[i+1] != "" {
			c.opts = append(c.opts, pairs[i]+" "+quote(pairs[i+1]))
		}
	}
	return c
}

func (c *Command) flag(name string, on bool) *Command {
	if on {
		c.opts = append(c.opts, name)
	}
	return c
}

// Render writes the command for a shell, on several lines when it is long.
func (c *Command) Render(global ...string) string {
	head := "openstack"
	for _, g := range global {
		head += " " + quote(g)
	}
	if c.compute != "" {
		head += " --os-compute-api-version " + c.compute
	}
	parts := append([]string{head + " " + c.verb}, c.opts...)
	var args []string
	for _, a := range c.args {
		args = append(args, quote(a))
	}
	parts = append(parts, strings.Join(args, " "))
	if line := strings.Join(parts, " "); len(line) <= 80 {
		return line
	}
	return strings.Join(parts, " \\\n    ")
}

var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

func quote(s string) string {
	if rest, ok := strings.CutPrefix(s, "~/"); ok {
		return "~/" + quote(rest)
	}
	if shellSafe.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// CLIName implements Namer over the loaded objects of a kind.
func (k *Kind) CLIName(id string, all []Object) string {
	name := ""
	for _, o := range all {
		if k.IDOf(o) == id {
			name = k.rawName(o)
		}
	}
	n := 0
	for _, o := range all {
		if k.rawName(o) == name {
			n++
		}
	}
	if name == "" || n != 1 {
		return id
	}
	return name
}

func serverCLI(v Values, n Namer) []*Command {
	c := command("server create", v["name"]).opt("--flavor", n("flavor", v["flavor"]))
	switch {
	case v["boot"] != "volume":
		c.opt("--image", n("image", v["image"]))
	case v.Bool("keep"):
		c.opt("--image", n("image", v["image"]), "--boot-from-volume", v["size"])
	default:
		c.opt("--block-device", "uuid="+v["image"]+",source_type=image,destination_type=volume,boot_index=0,volume_size="+
			v["size"]+",delete_on_termination=true")
	}
	for _, id := range v.List("networks") {
		c.opt("--network", n("network", id))
	}
	c.opt("--key-name", v["keypair"])
	for _, id := range v.List("groups") {
		c.opt("--security-group", n("secgroup", id))
	}
	c.opt("--availability-zone", v["zone"], "--user-data", v["userdata"])
	if v.Int("count") > 1 {
		c.opt("--min", v["count"], "--max", v["count"])
	}
	c.opt("--description", v["description"], "--server-group", v["servergroup"])
	for _, p := range v.List("properties") {
		c.opt("--property", p)
	}
	for _, t := range v.List("tags") {
		c.opt("--tag", t)
	}
	c.flag("--use-config-drive", v.Bool("configdrive")).opt("--host", v["host"], "--hypervisor-hostname", v["hypervisor"])
	for _, h := range v.List("hints") {
		c.opt("--hint", h)
	}
	switch {
	case v["host"] != "" || v["hypervisor"] != "":
		c.compute = "2.74"
	case v["tags"] != "":
		c.compute = "2.52"
	case v["description"] != "":
		c.compute = "2.19"
	}
	return []*Command{c}
}

func keypairCLI(v Values, _ Namer) []*Command {
	return []*Command{command("keypair create", v["name"]).opt("--public-key", v["file"])}
}

func subnetCommand(v Values, n Namer, name, network string) *Command {
	c := command("subnet create", name).opt("--network", network, "--subnet-range", v["cidr"])
	if strings.Contains(v["cidr"], ":") {
		c.opt("--ip-version", "6")
	}
	c.opt("--gateway", v["gateway"]).flag("--no-dhcp", !v.Bool("dhcp"))
	for _, ip := range v.List("dns") {
		c.opt("--dns-nameserver", ip)
	}
	for _, p := range v.List("pools") {
		a, z, _ := strings.Cut(p, "-")
		c.opt("--allocation-pool", "start="+strings.TrimSpace(a)+",end="+strings.TrimSpace(z))
	}
	return c.opt("--project", n("project", v["project"]))
}

func networkCLI(v Values, n Namer) []*Command {
	out := []*Command{command("network create", v["name"]).
		opt("--mtu", v["mtu"], "--provider-network-type", v["provider"], "--provider-physical-network", v["physical"],
			"--provider-segment", v["segment"]).
		flag("--external", v.Bool("external")).flag("--share", v.Bool("shared")).opt("--project", n("project", v["project"]))}
	if v["cidr"] != "" {
		out = append(out, subnetCommand(v, n, v["name"]+"-subnet", v["name"]))
	}
	return out
}

func subnetCLI(v Values, n Namer) []*Command {
	return []*Command{subnetCommand(v, n, v["name"], n("network", v["network"]))}
}

func portCLI(v Values, n Namer) []*Command {
	c := command("port create", v["name"]).opt("--network", n("network", v["network"]))
	if v["ip"] != "" {
		c.opt("--fixed-ip", "ip-address="+v["ip"])
	}
	for _, id := range v.List("groups") {
		c.opt("--security-group", n("secgroup", id))
	}
	c.opt("--host", v["host"], "--device-owner", v["device"], "--project", n("project", v["project"]))
	return []*Command{c}
}

func routerCLI(v Values, n Namer) []*Command {
	return []*Command{command("router create", v["name"]).opt("--external-gateway", n("network", v["gateway"])).
		flag("--distributed", v["distributed"] == "true").flag("--centralized", v["distributed"] == "false").
		flag("--ha", v["ha"] == "true").flag("--no-ha", v["ha"] == "false").opt("--project", n("project", v["project"]))}
}

func routerGatewayCLI(o Object) func(Values, Namer) []*Command {
	return func(v Values, n Namer) []*Command {
		router := n("router", o.Str("id"))
		if v["network"] == "" {
			return []*Command{command("router unset", router).flag("--external-gateway", true)}
		}
		return []*Command{command("router set", router).opt("--external-gateway", n("network", v["network"]))}
	}
}

func floatingCLI(v Values, n Namer) []*Command {
	return []*Command{command("floating ip create", n("network", v["network"])).
		opt("--port", n("port", v["port"]), "--floating-ip-address", v["address"], "--project", n("project", v["project"]),
			"--description", v["description"])}
}

func secgroupCLI(v Values, n Namer) []*Command {
	return []*Command{command("security group create", v["name"]).opt("--description", v["description"], "--project", n("project", v["project"]))}
}

func secruleCLI(v Values, n Namer) []*Command {
	c := command("security group rule create", n("secgroup", v["group"])).
		flag("--"+v["direction"], true).opt("--ethertype", v["ethertype"], "--protocol", v["protocol"])
	if v["ports"] != "" {
		lo, hi, _ := portRange(v["ports"])
		c.opt("--dst-port", strconv.Itoa(lo)+":"+strconv.Itoa(hi))
	}
	return []*Command{c.opt("--remote-ip", v["remote"], "--remote-group", n("secgroup", v["remotegroup"]), "--description", v["description"])}
}

func volumeCLI(v Values, n Namer) []*Command {
	return []*Command{command("volume create", v["name"]).opt("--size", v["size"], "--type", n("volumetype", v["type"]),
		"--image", n("image", v["image"]), "--snapshot", n("snapshot", v["snapshot"]), "--availability-zone", v["zone"])}
}

func snapshotCLI(v Values, n Namer) []*Command {
	return []*Command{command("volume snapshot create", v["name"]).
		opt("--volume", n("volume", v["volume"]), "--description", v["description"])}
}

// oneCommand is for the forms acting on an object.
func oneCommand(f func(Values, Namer) *Command) func(Values, Namer) []*Command {
	return func(v Values, n Namer) []*Command { return []*Command{f(v, n)} }
}
