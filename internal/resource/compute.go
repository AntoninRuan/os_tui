package resource

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type body = map[string]any

func computeKinds() []*Kind {
	return []*Kind{
		{
			Name: "server", Title: "Servers", Aliases: []string{"s", "srv", "vm", "instance", "instances"}, Group: "Compute",
			Service: "compute", Path: "/servers", ListPath: "/servers/detail", ListKey: "servers",
			AllProjects: map[string][]string{"all_tenants": {"1"}},
			Columns: []Column{
				nameOf("server"),
				status("status"),
				{Title: "TASK", Value: func(o Object, _ Resolver) string { return o.Str("OS-EXT-STS:task_state") }},
				{Title: "ADDRESSES", Value: serverAddresses},
				{Title: "FLAVOR", Ref: "flavor", Value: serverFlavor},
				{Title: "IMAGE", Ref: "image", Value: func(o Object, r Resolver) string {
					if id := o.Str("image.id"); id != "" {
						return Name(r, "image", id)
					}
					return "(volume)"
				}},
				attr("ZONE", "OS-EXT-AZ:availability_zone"),
				age("created"),
				detail("KEYPAIR", "key_name"),
				detail("HOST", "OS-EXT-SRV-ATTR:host"),
				detail("FAULT", "fault.message"),
			},
			Links: []Link{
				{Label: "Ports", Kind: "port", Match: sameID("id", "device_id")},
				{Label: "Volumes", Kind: "volume", Match: func(p, c Object) bool {
					for _, a := range c.Objects("attachments") {
						if a.Str("server_id") == p.Str("id") {
							return true
						}
					}
					return false
				}},
				{Label: "Networks", Kind: "network", Match: func(p, c Object) bool {
					_, ok := p.Get("addresses").(map[string]any)[c.Str("name")]
					return ok
				}},
			},
			Actions: []Action{
				{Key: "s", Label: "start", Enabled: statusIn("SHUTOFF"), Request: serverAction("os-start", nil)},
				{Key: "S", Label: "stop", Confirm: true, Enabled: statusIn("ACTIVE", "ERROR"), Request: serverAction("os-stop", nil)},
				{Key: "b", Label: "reboot (soft)", Confirm: true, Enabled: statusIn("ACTIVE"),
					Request: serverAction("reboot", body{"type": "SOFT"})},
				{Key: "B", Label: "reboot (hard)", Confirm: true, Danger: true, Request: serverAction("reboot", body{"type": "HARD"})},
				{Key: "v", Label: "console log", Request: serverAction("os-getConsoleOutput", body{"length": 500}),
					Output: func(o Object) string { s, _ := o.Get("output").(string); return s }},
				{Key: "V", Label: "VNC console URL", Enabled: statusIn("ACTIVE"),
					Request: func(o Object) Request {
						return post("compute", "/servers/"+o.Str("id")+"/remote-consoles", "remote_console",
							body{"protocol": "vnc", "type": "novnc"})
					},
					Output: func(o Object) string { return o.Str("remote_console.url") }},
				{Key: "i", Label: "create an image", Form: serverImageForm},
			},
			Create: serverForm, CreateKey: "server", Deletable: true, Touches: []string{"port", "volume"},
		},
		{
			Name: "flavor", Title: "Flavors", Aliases: []string{"fl"}, Group: "Compute",
			Service: "compute", Path: "/flavors", ListPath: "/flavors/detail", ListKey: "flavors",
			Columns: []Column{
				nameOf("flavor"), attr("VCPUS", "vcpus"),
				{Title: "RAM", Value: func(o Object, _ Resolver) string { return mebibytes(o.Str("ram")) },
					Sort: func(o Object) string { return o.Str("ram") }},
				attr("DISK GB", "disk"), attr("EPHEMERAL", "OS-FLV-EXT-DATA:ephemeral"),
				yesNo("PUBLIC", "os-flavor-access:is_public"),
			},
			Links: []Link{{Label: "Servers", Kind: "server", Match: sameID("name", "flavor.original_name")}},
		},
		{
			Name: "keypair", Title: "Keypairs", Aliases: []string{"key", "keys", "kp"}, Group: "Compute",
			Service: "compute", Path: "/os-keypairs", ListKey: "keypairs", Unwrap: "keypair", IDKey: "name",
			Columns: []Column{nameOf("keypair"), attr("TYPE", "type"), attr("FINGERPRINT", "fingerprint")},
			Links:   []Link{{Label: "Servers", Kind: "server", Match: sameID("name", "key_name")}},
			Create:  keypairForm, CreateKey: "keypair", Deletable: true,
		},
		{
			Name: "zone", Title: "Availability zones", Hidden: true,
			Service: "compute", Path: "/os-availability-zone", ListKey: "availabilityZoneInfo",
			IDKey: "zoneName", NameKey: "zoneName",
		},
	}
}

func serverAddresses(o Object, _ Resolver) string {
	nets, _ := o.Get("addresses").(map[string]any)
	var fixed, floating []string
	for _, l := range nets {
		addrs, _ := l.([]any)
		for _, a := range addrs {
			m, _ := a.(map[string]any)
			ip := Text(m["addr"])
			if m["OS-EXT-IPS:type"] == "floating" {
				floating = append(floating, ip)
			} else {
				fixed = append(fixed, ip)
			}
		}
	}
	// IPv4 first: the column may be cut.
	order := func(l []string) {
		sort.Slice(l, func(i, j int) bool {
			a, b := strings.Contains(l[i], ":"), strings.Contains(l[j], ":")
			if a != b {
				return b
			}
			return l[i] < l[j]
		})
	}
	order(fixed)
	order(floating)
	return strings.Join(append(floating, fixed...), " ")
}

func serverFlavor(o Object, r Resolver) string {
	if n := o.Str("flavor.original_name"); n != "" {
		return n
	}
	return Name(r, "flavor", o.Str("flavor.id"))
}

func statusIn(want ...string) func(Object) bool {
	return func(o Object) bool {
		for _, w := range want {
			if strings.EqualFold(o.Str("status"), w) {
				return true
			}
		}
		return false
	}
}

func serverAction(name string, arg any) func(Object) Request {
	return func(o Object) Request {
		return Request{Method: "POST", Service: "compute", Path: "/servers/" + o.Str("id") + "/action", Body: body{name: arg}}
	}
}

func serverImageForm(o Object) *Form {
	return &Form{
		Title:  "Image from server " + o.Str("name"),
		Fields: []Field{{Key: "name", Label: "Image name", Required: true, Default: o.Str("name") + "-snapshot"}},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("server image create", n("server", o.Str("id"))).opt("--name", v["name"])
		}),
		Submit: func(v Values) (Request, error) {
			return serverAction("createImage", body{"name": v["name"]})(o), nil
		},
	}
}

func flavorHint(o Object) string {
	return fmt.Sprintf("%s vCPU · %s · %s GB", o.Str("vcpus"), mebibytes(o.Str("ram")), o.Str("disk"))
}

func serverForm() *Form {
	return &Form{
		Title: "New server",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "flavor", Label: "Flavor", Type: Select, Kind: "flavor", Required: true, Hint: flavorHint},
			{Key: "image", Label: "Image", Type: Select, Kind: "image", Required: true, Filter: statusIn("active"),
				Hint: func(o Object) string { return o.Str("visibility") + " · " + Bytes(o.Str("size")) }},
			{Key: "networks", Label: "Networks", Type: Multi, Kind: "network", Required: true,
				Help: "One port is created on each selected network."},
			{Key: "keypair", Label: "Keypair", Type: Select, Kind: "keypair"},
			{Key: "groups", Label: "Security groups", Type: Multi, Kind: "secgroup", Help: "Empty: the project's default group."},
			{Key: "zone", Label: "Availability zone", Type: Select, Kind: "zone", Help: "Empty: chosen by the scheduler."},
			{Key: "boot", Label: "Boot disk", Type: Select, Options: []string{"local", "volume"}, Default: "local", Required: true,
				Help: "local: the flavor's disk. volume: a new volume created from the image."},
			{Key: "size", Label: "Volume size (GB)", Default: "20", Required: true, Visible: when("boot", "volume"), Validate: intBetween(1, 1<<20)},
			{Key: "keep", Label: "Keep the volume", Type: Bool, Visible: when("boot", "volume"), Help: "Keep it when the server is deleted."},
			{Key: "count", Label: "Count", Default: "1", Required: true, Validate: intBetween(1, 100)},
			{Key: "userdata", Label: "User data file", Help: "Path of a cloud-init file."},
		},
		CLI: serverCLI,
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"], "flavorRef": v["flavor"]}
			if v["boot"] == "volume" {
				b["block_device_mapping_v2"] = []any{body{
					"boot_index": 0, "source_type": "image", "uuid": v["image"], "destination_type": "volume",
					"volume_size": v.Int("size"), "delete_on_termination": !v.Bool("keep"),
				}}
			} else {
				b["imageRef"] = v["image"]
			}
			var nets, groups []any
			for _, id := range v.List("networks") {
				nets = append(nets, body{"uuid": id})
			}
			b["networks"] = nets
			for _, id := range v.List("groups") {
				groups = append(groups, body{"name": id})
			}
			if groups != nil {
				b["security_groups"] = groups
			}
			if n := v.Int("count"); n > 1 {
				b["min_count"], b["max_count"] = n, n
			}
			set(b, v, "key_name", "keypair", "availability_zone", "zone")
			if p := v["userdata"]; p != "" {
				data, err := readFile(p)
				if err != nil {
					return Request{}, err
				}
				b["user_data"] = base64.StdEncoding.EncodeToString(data)
			}
			return post("compute", "/servers", "server", b), nil
		},
	}
}

func keypairForm() *Form {
	return &Form{
		Title: "Import a public key",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "file", Label: "Public key file", Required: true, Default: "~/.ssh/id_ed25519.pub"},
		},
		CLI: keypairCLI,
		Submit: func(v Values) (Request, error) {
			data, err := readFile(v["file"])
			if err != nil {
				return Request{}, err
			}
			key := strings.TrimSpace(string(data))
			if strings.Contains(key, "PRIVATE KEY") || strings.Contains(key, "\n") || !strings.Contains(key, " ") {
				return Request{}, fmt.Errorf("%s is not an OpenSSH public key", v["file"])
			}
			return post("compute", "/os-keypairs", "keypair", body{"name": v["name"], "type": "ssh", "public_key": key}), nil
		},
	}
}

func readFile(p string) ([]byte, error) {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		p = filepath.Join(home, rest)
	}
	return os.ReadFile(p)
}
