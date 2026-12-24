package resource

import (
	"slices"
	"strings"
	"testing"
)

func TestDeclarations(t *testing.T) {
	seen := map[string]string{}
	for _, k := range Kinds {
		for _, n := range append([]string{k.Name}, k.Aliases...) {
			if o := seen[n]; o != "" {
				t.Errorf("%q names both %s and %s", n, o, k.Name)
			}
			seen[n] = k.Name
		}
		var kinds []string
		kinds = append(append(kinds, k.Refs()...), k.Touches...)
		for _, l := range k.Links {
			kinds = append(kinds, l.Kind)
		}
		if k.Open != "" && !slices.ContainsFunc(k.Links, func(l Link) bool { return l.Label == k.Open }) {
			t.Errorf("%s opens an unknown link", k.Name)
		}
		if k.Creatable() {
			for _, f := range formOf(k).Fields {
				if f.Kind != "" {
					kinds = append(kinds, f.Kind)
				}
				if (f.Type == Select || f.Type == Multi) && f.Kind == "" && f.Options == nil {
					t.Errorf("%s: field %s has no choices", k.Name, f.Key)
				}
			}
		}
		for _, n := range kinds {
			if ByName(n) == nil {
				t.Errorf("%s: unknown kind %q", k.Name, n)
			}
		}
	}
}

func TestSubnetBody(t *testing.T) {
	v := Values{"name": "a", "network": "n", "cidr": "10.0.0.0/24", "gateway": "none", "dhcp": "true", "pools": "10.0.0.10-10.0.0.20"}
	r, errs, err := subnetForm().Build(v)
	if err != nil || len(errs) > 0 {
		t.Fatal(err, errs)
	}
	s := r.Body["subnet"].(body)
	if gw, ok := s["gateway_ip"]; !ok || gw != nil {
		t.Errorf("gateway_ip must be null, got %v", s)
	}
	if s["ip_version"] != 4 || len(s["allocation_pools"].([]any)) != 1 {
		t.Errorf("body: %v", s)
	}
}

func TestBootFromVolume(t *testing.T) {
	v := Values{"name": "a", "flavor": "f", "image": "i", "networks": "n", "count": "1", "boot": "volume", "size": "30"}
	r, errs, err := serverForm().Build(v)
	if err != nil || len(errs) > 0 {
		t.Fatal(err, errs)
	}
	s := r.Body["server"].(body)
	bdm := s["block_device_mapping_v2"].([]any)[0].(body)
	if s["imageRef"] != nil || bdm["volume_size"] != 30 || bdm["delete_on_termination"] != true {
		t.Errorf("body: %v", s)
	}
}

func TestCleanDropsEscapes(t *testing.T) {
	if got := Clean("a\x1b[31mb\x1b]52;c;eA==\x07c\u009bd"); got != "abc d" && got != "abcd" {
		t.Errorf("got %q", got)
	}
}

func TestCommands(t *testing.T) {
	name := func(_, id string) string { return id }
	for _, c := range []struct {
		form *Form
		v    Values
		want string
	}{
		{serverForm(), Values{"name": "a b", "flavor": "f", "image": "i", "networks": "n1,n2", "count": "1", "boot": "local", "userdata": "~/x y"},
			"openstack server create --flavor f --image i --network n1 --network n2 --user-data ~/'x y' 'a b'"},
		{serverForm(), Values{"name": "a", "flavor": "f", "image": "i", "networks": "n", "count": "2", "boot": "volume", "size": "30"},
			"openstack server create --flavor f --block-device uuid=i,source_type=image,destination_type=volume,boot_index=0," +
				"volume_size=30,delete_on_termination=true --network n --min 2 --max 2 a"},
		{subnetForm(), Values{"name": "a", "network": "n", "cidr": "10.0.0.0/24", "gateway": "none", "dhcp": "false"},
			"openstack subnet create --network n --subnet-range 10.0.0.0/24 --gateway none --no-dhcp a"},
		{secruleForm(), Values{"group": "g", "direction": "ingress", "ethertype": "IPv4", "protocol": "tcp", "ports": "22"},
			"openstack security group rule create --ingress --ethertype IPv4 --protocol tcp --dst-port 22:22 g"},
		{routerGatewayForm(Object{"id": "r"}), Values{}, "openstack router unset --external-gateway r"},
		{portForm(), Values{"network": "n"}, "openstack port create --network n ''"},
	} {
		got := strings.ReplaceAll(c.form.Commands(c.v, name)[0].Render(), " \\\n   ", "")
		if got != c.want {
			t.Errorf("got  %s\nwant %s", got, c.want)
		}
	}
}

func TestCLINameNeedsUniqueNames(t *testing.T) {
	k := ByName("network")
	all := []Object{{"id": "1", "name": "a"}, {"id": "2", "name": "b"}, {"id": "3", "name": "b"}, {"id": "4", "name": ""}}
	for id, want := range map[string]string{"1": "a", "2": "2", "4": "4", "9": "9"} {
		if got := k.CLIName(id, all); got != want {
			t.Errorf("%s: got %s, want %s", id, got, want)
		}
	}
}

func TestQuotaFormat(t *testing.T) {
	ram := Quota{MiB: true}
	for _, c := range []struct {
		used, limit int
		want        string
	}{{7000, 248 << 10, "6.8 / 248 GiB"}, {328000, 16000000, "320.3 / 15625 GiB"}, {2048, -1, "2 GiB / ∞"}} {
		if u, l := ram.Format(c.used, c.limit); u+" / "+l != c.want {
			t.Errorf("got %s / %s, want %s", u, l, c.want)
		}
	}
}

func formOf(k *Kind) *Form {
	if k.CreateIn != nil {
		return k.CreateIn(Object{"id": "parent", "name": "parent"})
	}
	return k.Create()
}

func TestAssignmentPath(t *testing.T) {
	o := Object{"role": body{"id": "r"}, "group": body{"id": "g"}, "scope": body{"domain": body{"id": "d"}, "OS-INHERIT:inherited_to": "projects"}}
	if got := assignmentPath(o); got != "/OS-INHERIT/domains/d/groups/g/roles/r/inherited_to_projects" {
		t.Error(got)
	}
}

func TestActionFormsBuild(t *testing.T) {
	o := Object{"id": "id", "name": "name", "host": "h", "binary": "b", "uuid": "id",
		"attachments": []any{body{"server_id": "s", "attachment_id": "a", "id": "v"}}}
	for _, k := range Kinds {
		labels := map[string]bool{}
		for _, a := range k.Actions {
			if labels[a.Label] {
				t.Errorf("%s: two actions named %q", k.Name, a.Label)
			}
			labels[a.Label] = true
			if a.Form == nil {
				if r := a.Request(o); r.Path == "" || r.Method == "" {
					t.Errorf("%s: %s: no request", k.Name, a.Label)
				}
				continue
			}
			f, v := a.Form(o), Values{}
			for _, fd := range f.Fields {
				switch {
				case fd.Type == Bool:
					v[fd.Key] = "true"
				case len(fd.Options) > 0:
					v[fd.Key] = fd.Options[0]
				case fd.Validate != nil && fd.Validate("a=b") == nil:
					v[fd.Key] = "a=b"
				case fd.Validate != nil && fd.Validate("10") == nil:
					v[fd.Key] = "10"
				default:
					v[fd.Key] = "x"
				}
				if fd.Kind != "" && ByName(fd.Kind) == nil {
					t.Errorf("%s: unknown kind %s", a.Label, fd.Kind)
				}
			}
			if r, errs, err := f.Build(v); err != nil || len(errs) > 0 || r.Path == "" {
				t.Errorf("%s: %s: %v %v", k.Name, a.Label, errs, err)
			}
			for _, c := range f.Commands(v, func(_, id string) string { return id }) {
				t.Log(strings.ReplaceAll(c.Render(), "\\\n", ""))
			}
		}
	}
}
