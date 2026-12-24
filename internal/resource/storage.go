package resource

import "strings"

func storageKinds() []*Kind {
	return []*Kind{
		{
			Name: "volume", Title: "Volumes", Aliases: []string{"v", "vol", "vols"}, Group: "Storage",
			Service: "volume", Path: "/volumes", ListPath: "/volumes/detail", ListKey: "volumes",
			AllProjects: map[string][]string{"all_tenants": {"1"}},
			Columns: []Column{
				nameOf("volume"), status("status"), attr("SIZE GB", "size"), attr("TYPE", "volume_type"),
				{Title: "ATTACHED TO", Ref: "server", Value: func(o Object, r Resolver) string {
					var out []string
					for _, a := range o.Objects("attachments") {
						out = append(out, Name(r, "server", a.Str("server_id"))+":"+a.Str("device"))
					}
					return strings.Join(out, " ")
				}},
				yesNo("BOOTABLE", "bootable"), attr("ZONE", "availability_zone"), age("created_at"),
			},
			Links: []Link{
				{Label: "Snapshots", Kind: "snapshot", Match: sameID("id", "volume_id"), Prefill: prefill("volume", "id")},
				{Label: "Servers", Kind: "server", Match: func(p, c Object) bool {
					for _, a := range p.Objects("attachments") {
						if a.Str("server_id") == c.Str("id") {
							return true
						}
					}
					return false
				}},
			},
			Actions: []Action{
				{Key: "t", Label: "attach to a server", Enabled: statusIn("available"), Form: volumeAttachForm},
				{Key: "T", Label: "detach", Confirm: true, Danger: true, Request: volumeDetach,
					Enabled: func(o Object) bool { return len(o.List("attachments")) == 1 }},
				{Key: "e", Label: "extend", Form: volumeExtendForm},
			},
			Create: volumeForm, CreateKey: "volume", Deletable: true, Touches: []string{"server"},
		},
		{
			Name: "snapshot", Title: "Snapshots", Aliases: []string{"snap", "snaps"}, Group: "Storage",
			Service: "volume", Path: "/snapshots", ListPath: "/snapshots/detail", ListKey: "snapshots",
			AllProjects: map[string][]string{"all_tenants": {"1"}},
			Columns: []Column{
				nameOf("snapshot"), status("status"), attr("SIZE GB", "size"), ref("VOLUME", "volume_id", "volume"),
				attr("DESCRIPTION", "description"), age("created_at"),
			},
			Links:  []Link{{Label: "Volume", Kind: "volume", Match: sameID("volume_id", "id")}},
			Create: snapshotForm, CreateKey: "snapshot", Deletable: true,
		},
		{
			Name: "image", Title: "Images", Aliases: []string{"i", "img"}, Group: "Storage",
			Service: "image", Path: "/images", ListKey: "images",
			Query: map[string][]string{"limit": {"200"}},
			Columns: []Column{
				nameOf("image"), status("status"), attr("VISIBILITY", "visibility"), size("SIZE", "size"),
				attr("MIN DISK", "min_disk"), attr("FORMAT", "disk_format"), age("created_at"),
			},
			Links:     []Link{{Label: "Servers", Kind: "server", Match: sameID("id", "image.id")}},
			Deletable: true,
		},
		{
			Name: "volumetype", Title: "Volume types", Hidden: true,
			Service: "volume", Path: "/types", ListKey: "volume_types", IDKey: "name",
		},
	}
}

func volumeForm() *Form {
	return &Form{
		Title: "New volume",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "size", Label: "Size (GB)", Required: true, Default: "10", Validate: intBetween(1, 1<<20)},
			{Key: "type", Label: "Type", Type: Select, Kind: "volumetype", Help: "Empty: the default type."},
			{Key: "source", Label: "Source", Type: Select, Options: []string{"blank", "image", "snapshot"}, Default: "blank", Required: true},
			{Key: "image", Label: "Image", Type: Select, Kind: "image", Required: true, Visible: when("source", "image")},
			{Key: "snapshot", Label: "Snapshot", Type: Select, Kind: "snapshot", Required: true, Visible: when("source", "snapshot")},
			{Key: "zone", Label: "Availability zone", Help: "Empty: the default zone."},
		},
		CLI: volumeCLI,
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"], "size": v.Int("size")}
			set(b, v, "volume_type", "type", "imageRef", "image", "snapshot_id", "snapshot", "availability_zone", "zone")
			return post("volume", "/volumes", "volume", b), nil
		},
	}
}

func volumeAttachForm(o Object) *Form {
	return &Form{
		Title:  "Attach volume " + ByName("volume").NameOf(o),
		Fields: []Field{{Key: "server", Label: "Server", Type: Select, Kind: "server", Required: true}},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("server add volume", n("server", v["server"]), n("volume", o.Str("id")))
		}),
		Submit: func(v Values) (Request, error) {
			return post("compute", "/servers/"+v["server"]+"/os-volume_attachments", "volumeAttachment", body{"volumeId": o.Str("id")}), nil
		},
	}
}

func volumeDetach(o Object) Request {
	server := o.Objects("attachments")[0].Str("server_id")
	return Request{Method: "DELETE", Service: "compute", Path: "/servers/" + server + "/os-volume_attachments/" + o.Str("id")}
}

func volumeExtendForm(o Object) *Form {
	return &Form{
		Title: "Extend volume " + ByName("volume").NameOf(o),
		Fields: []Field{{Key: "size", Label: "New size (GB)", Required: true, Default: o.Str("size"), Validate: intBetween(1, 1<<20),
			Help: "A volume cannot shrink."}},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("volume set", n("volume", o.Str("id"))).opt("--size", v["size"])
		}),
		Submit: func(v Values) (Request, error) {
			return Request{Method: "POST", Service: "volume", Path: "/volumes/" + o.Str("id") + "/action",
				Body: body{"os-extend": body{"new_size": v.Int("size")}}}, nil
		},
	}
}

func snapshotForm() *Form {
	return &Form{
		Title: "New snapshot",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "volume", Label: "Volume", Type: Select, Kind: "volume", Required: true},
			{Key: "description", Label: "Description"},
		},
		CLI: snapshotCLI,
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"], "volume_id": v["volume"]}
			set(b, v, "description", "description")
			return post("volume", "/snapshots", "snapshot", b), nil
		},
	}
}
