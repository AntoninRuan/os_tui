package resource

import (
	"fmt"
	"os"
	"strings"
)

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
				adminOnly(attr("HOST", "os-vol-host-attr:host")), detail("PROJECT", "os-vol-tenant-attr:tenant_id"),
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
				{Label: "change the type", Form: volumeRetypeForm},
				{Key: "m", Label: "migrate to another pool", Admin: true, Batch: true, Form: volumeMigrateForm},
				resetStatus("volume", "volume", "available", "in-use", "error", "maintenance"),
				forceDelete("/volumes/"),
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
			Actions: []Action{resetStatus("snapshot", "volume snapshot", "available", "error"), forceDelete("/snapshots/")},
		},
		{
			Name: "backup", Title: "Backups", Aliases: []string{"bak"}, Group: "Storage",
			Service: "volume", Path: "/backups", ListPath: "/backups/detail", ListKey: "backups",
			AllProjects: map[string][]string{"all_tenants": {"1"}},
			Columns: []Column{
				nameOf("backup"), status("status"), attr("SIZE GB", "size"), ref("VOLUME", "volume_id", "volume"),
				yesNo("INCREMENTAL", "is_incremental"), age("created_at"), detail("FAILURE", "fail_reason"),
			},
			Links: []Link{{Label: "Volume", Kind: "volume", Match: sameID("volume_id", "id")}},
			Actions: []Action{{Key: "e", Label: "restore to a new volume", Confirm: true, Enabled: statusIn("available"),
				Request: func(o Object) Request { return post("volume", "/backups/"+o.Str("id")+"/restore", "restore", body{}) }},
				resetStatus("backup", "volume backup", "available", "error"), forceDelete("/backups/")},
			Create: backupForm, CreateKey: "backup", Deletable: true, Touches: []string{"volume"},
		},
		{
			Name: "volumetype", Title: "Volume types", Aliases: []string{"vt"}, Group: "Storage",
			Service: "volume", Path: "/types", ListKey: "volume_types", Query: map[string][]string{"is_public": {"None"}},
			Columns: []Column{nameOf("volumetype"), yesNo("PUBLIC", "is_public"), pairs("SPECS", "extra_specs"), attr("DESCRIPTION", "description")},
			Create:  volumeTypeForm, CreateKey: "volume_type", Deletable: true,
			Actions: append(accessActions("volumetype", "volume", "/types/", "ProjectAccess", "project"),
				Action{Label: "set properties", Admin: true, Form: volumeTypePropertiesForm},
				Action{Label: "show the projects with access", Admin: true, Enabled: private("is_public"),
					Request: get("volume", func(o Object) string { return "/types/" + o.Str("id") + "/os-volume-type-access" }),
					Output:  projectIDs("volume_type_access", "project_id")}),
		},
		{
			Name: "transfer", Title: "Volume transfers", Group: "Storage",
			Service: "volume", Path: "/volume-transfers", ListPath: "/volume-transfers/detail", ListKey: "transfers",
			Columns: []Column{nameOf("transfer"), ref("VOLUME", "volume_id", "volume"), age("created_at")},
			Links:   []Link{{Label: "Volume", Kind: "volume", Match: sameID("volume_id", "id")}},
			Create:  transferForm, CreateKey: "transfer", Deletable: true, Touches: []string{"volume"},
			Result: func(o Object) string {
				return "Shown only once: give both to the other project.\n\ntransfer  " + o.Str("transfer.id") + "\nauth key  " + o.Str("transfer.auth_key")
			},
		},
		{
			Name: "volumeservice", Title: "Volume services", Aliases: []string{"vs"}, Group: "Storage", Admin: true,
			Service: "volume", Path: "/os-services", ListKey: "services", NameKey: "host",
			ID: func(o Object) string { return o.Str("binary") + "@" + o.Str("host") },
			Columns: []Column{
				attr("HOST", "host"), attr("BINARY", "binary"), attr("ZONE", "zone"), healthy("STATUS", "status"), healthy("STATE", "state"),
				attr("REASON", "disabled_reason"), age("updated_at"),
			},
			Actions: []Action{
				{Key: "e", Label: "enable", Enabled: statusIn("disabled"), Request: func(o Object) Request {
					return Request{Method: "PUT", Service: "volume", Path: "/os-services/enable", Body: body{"host": o.Str("host"), "binary": o.Str("binary")}}
				}},
				{Key: "D", Label: "disable", Enabled: statusIn("enabled"), Form: volumeServiceDisableForm},
			},
		},
		{
			Name: "volumepool", Title: "Storage pools", Aliases: []string{"vp"}, Group: "Storage", Admin: true,
			Service: "volume", Path: "/scheduler-stats/get_pools", ListKey: "pools", IDKey: "name",
			Query: map[string][]string{"detail": {"true"}},
			Columns: []Column{
				nameOf("volumepool"), attr("BACKEND", "capabilities.volume_backend_name"), attr("TOTAL GB", "capabilities.total_capacity_gb"),
				attr("FREE GB", "capabilities.free_capacity_gb"), attr("ALLOCATED GB", "capabilities.allocated_capacity_gb"),
				attr("PROTOCOL", "capabilities.storage_protocol"),
			},
			Links: []Link{{Label: "Volumes", Kind: "volume", Match: sameID("name", "os-vol-host-attr:host")}},
			Open:  "Volumes",
		},
		{
			Name: "image", Title: "Images", Aliases: []string{"i", "img"}, Group: "Image",
			Service: "image", Path: "/images", ListKey: "images",
			Query: map[string][]string{"limit": {"200"}},
			Columns: []Column{
				nameOf("image"), status("status"), attr("VISIBILITY", "visibility"), size("SIZE", "size"),
				attr("MIN DISK", "min_disk"), attr("FORMAT", "disk_format"), age("created_at"),
			},
			Links:  []Link{{Label: "Servers", Kind: "server", Match: sameID("id", "image.id")}},
			Create: imageForm, CreateKey: ".", Deletable: true,
			Actions: []Action{
				{Label: "change the visibility", Form: imageVisibilityForm},
				{Label: "share with a project", Enabled: func(o Object) bool { return o.Str("visibility") == "shared" }, Form: imageShareForm},
				{Label: "deactivate", Admin: true, Confirm: true, Enabled: statusIn("active"), Request: imageAction("deactivate")},
				{Label: "reactivate", Admin: true, Enabled: statusIn("deactivated"), Request: imageAction("reactivate")},
			},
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

func imageForm() *Form {
	return &Form{
		Title: "Upload an image",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "file", Label: "File", Required: true, Help: "Local path of the disk image."},
			{Key: "format", Label: "Disk format", Type: Select, Options: []string{"qcow2", "raw", "iso", "vmdk", "vhd", "vdi"}, Default: "qcow2", Required: true},
			{Key: "visibility", Label: "Visibility", Type: Select, Options: []string{"private", "shared", "community", "public"}, Default: "private", Required: true,
				Help: "public: admin only."},
			{Key: "mindisk", Label: "Min disk (GB)", Validate: intBetween(0, 1<<20)},
			{Key: "minram", Label: "Min RAM (MiB)", Validate: intBetween(0, 1<<30)},
		},
		CLI: oneCommand(func(v Values, _ Namer) *Command {
			return command("image create", v["name"]).opt("--file", v["file"], "--disk-format", v["format"], "--container-format", "bare",
				"--min-disk", v["mindisk"], "--min-ram", v["minram"]).flag("--"+v["visibility"], true)
		}),
		Submit: func(v Values) (Request, error) {
			file, err := expandHome(v["file"])
			if err != nil {
				return Request{}, err
			}
			if st, err := os.Stat(file); err != nil {
				return Request{}, err
			} else if !st.Mode().IsRegular() {
				return Request{}, fmt.Errorf("%s is not a file", v["file"])
			}
			b := body{"name": v["name"], "disk_format": v["format"], "container_format": "bare", "visibility": v["visibility"]}
			if v["mindisk"] != "" {
				b["min_disk"] = v.Int("mindisk")
			}
			if v["minram"] != "" {
				b["min_ram"] = v.Int("minram")
			}
			r := flat("image", "/images", b)
			r.Next = func(o Object) *Request {
				return &Request{Method: "PUT", Service: "image", Path: "/images/" + o.Str("id") + "/file", File: file}
			}
			return r, nil
		},
	}
}

func backupForm() *Form {
	return &Form{
		Title: "New backup",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "volume", Label: "Volume", Type: Select, Kind: "volume", Required: true},
			{Key: "incremental", Label: "Incremental", Type: Bool},
			{Key: "force", Label: "Force", Type: Bool, Help: "Needed when the volume is in use."},
		},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("volume backup create", n("volume", v["volume"])).opt("--name", v["name"]).
				flag("--incremental", v.Bool("incremental")).flag("--force", v.Bool("force"))
		}),
		Submit: func(v Values) (Request, error) {
			return post("volume", "/backups", "backup", body{"name": v["name"], "volume_id": v["volume"],
				"incremental": v.Bool("incremental"), "force": v.Bool("force")}), nil
		},
	}
}

func volumeTypeForm() *Form {
	return &Form{
		Title: "New volume type (admin)",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "description", Label: "Description"},
			{Key: "private", Label: "Private", Type: Bool},
			{Key: "specs", Label: "Extra specs", Validate: each(isKeyValue), Help: "Comma-separated key=value, such as volume_backend_name=ssd."},
		},
		CLI: oneCommand(func(v Values, _ Namer) *Command {
			c := command("volume type create", v["name"]).opt("--description", v["description"]).flag("--private", v.Bool("private"))
			for _, p := range v.List("specs") {
				c.opt("--property", p)
			}
			return c
		}),
		Submit: func(v Values) (Request, error) {
			return post("volume", "/types", "volume_type", body{"name": v["name"], "description": v["description"],
				"os-volume-type-access:is_public": !v.Bool("private"), "extra_specs": v.Map("specs")}), nil
		},
	}
}

func transferForm() *Form {
	return &Form{
		Title: "New volume transfer",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "volume", Label: "Volume", Type: Select, Kind: "volume", Required: true, Filter: statusIn("available")},
		},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("volume transfer request create", n("volume", v["volume"])).opt("--name", v["name"])
		}),
		Submit: func(v Values) (Request, error) {
			return post("volume", "/volume-transfers", "transfer", body{"name": v["name"], "volume_id": v["volume"]}), nil
		},
	}
}

func volumeAction(o Object, name string, b body) Request {
	return post("volume", "/volumes/"+o.Str("id")+"/action", name, b)
}

func volumeRetypeForm(o Object) *Form {
	policy := choose("policy", "Migration", "never", "on-demand")
	policy.Default, policy.Help = "never", "on-demand: the volume may be moved to a backend having this type."
	return single("Change the type of "+ByName("volume").NameOf(o), []Field{pick("type", "Type", "volumetype"), policy},
		func(v Values, n Namer) *Command {
			return command("volume set", n("volume", o.Str("id"))).opt("--type", n("volumetype", v["type"]), "--migration-policy", v["policy"])
		},
		func(v Values) Request {
			return volumeAction(o, "os-retype", body{"new_type": v["type"], "migration_policy": v["policy"]})
		})
}

func volumeMigrateForm(o Object) *Form {
	return single("Migrate volume "+ByName("volume").NameOf(o),
		[]Field{
			pick("host", "To pool", "volumepool"),
			{Key: "copy", Label: "Force a host copy", Type: Bool, Help: "Bypass the optimisations of the driver."},
			{Key: "lock", Label: "Lock the volume", Type: Bool, Help: "No other command can abort the migration."},
		},
		func(v Values, n Namer) *Command {
			return command("volume migrate", n("volume", o.Str("id"))).opt("--host", v["host"]).
				flag("--force-host-copy", v.Bool("copy")).flag("--lock-volume", v.Bool("lock"))
		},
		func(v Values) Request {
			return volumeAction(o, "os-migrate_volume", body{"host": v["host"], "force_host_copy": v.Bool("copy"), "lock_volume": v.Bool("lock")})
		})
}

// resetStatus only changes the database: it repairs nothing.
func resetStatus(kind, cmd string, states ...string) Action {
	return Action{Label: "reset the state", Admin: true, Batch: true, Form: func(o Object) *Form {
		state := choose("state", "State", states...)
		state.Help = "Only changes the database, whatever the real state is."
		return single("Reset the state of "+ByName(kind).NameOf(o), []Field{state},
			func(v Values, n Namer) *Command {
				return command(cmd+" set", n(kind, o.Str("id"))).opt("--state", v["state"])
			},
			func(v Values) Request {
				return post("volume", ByName(kind).Path+"/"+o.Str("id")+"/action", "os-reset_status", body{"status": v["state"]})
			})
	}}
}

func forceDelete(path string) Action {
	return Action{Label: "force delete", Admin: true, Confirm: true, Danger: true, Request: func(o Object) Request {
		return post("volume", path+o.Str("id")+"/action", "os-force_delete", body{})
	}}
}

func volumeTypePropertiesForm(o Object) *Form {
	return single("Set properties of volume type "+o.Str("name"), []Field{propertiesField},
		func(v Values, n Namer) *Command {
			return withProperties(command("volume type set", n("volumetype", o.Str("id"))), v)
		},
		func(v Values) Request {
			return post("volume", "/types/"+o.Str("id")+"/extra_specs", "extra_specs", v.Map("properties"))
		})
}

func volumeServiceDisableForm(o Object) *Form {
	return single("Disable "+o.Str("binary")+" on "+o.Str("host"), []Field{{Key: "reason", Label: "Reason"}},
		func(v Values, _ Namer) *Command {
			return command("volume service set", o.Str("host"), o.Str("binary")).flag("--disable", true).opt("--disable-reason", v["reason"])
		},
		func(v Values) Request {
			b, path := body{"host": o.Str("host"), "binary": o.Str("binary")}, "/os-services/disable"
			if v["reason"] != "" {
				b["disabled_reason"], path = v["reason"], "/os-services/disable-log-reason"
			}
			return Request{Method: "PUT", Service: "volume", Path: path, Body: b}
		})
}

func imageAction(verb string) func(Object) Request {
	return func(o Object) Request {
		return Request{Method: "POST", Service: "image", Path: "/images/" + o.Str("id") + "/actions/" + verb}
	}
}

func imageVisibilityForm(o Object) *Form {
	f := choose("visibility", "Visibility", "private", "shared", "community", "public")
	f.Default, f.Help = o.Str("visibility"), "public: usually admin only."
	return single("Visibility of "+o.Str("name"), []Field{f},
		func(v Values, n Namer) *Command {
			return command("image set", n("image", o.Str("id"))).flag("--"+v["visibility"], true)
		},
		func(v Values) Request {
			return Request{Method: "PATCH", Service: "image", Path: "/images/" + o.Str("id"),
				Patch: []map[string]any{{"op": "replace", "path": "/visibility", "value": v["visibility"]}}}
		})
}

func imageShareForm(o Object) *Form {
	p := pick("project", "Project", "project")
	p.Help = "It still has to accept the image."
	return single("Share "+o.Str("name"), []Field{p},
		func(v Values, n Namer) *Command {
			return command("image add project", n("image", o.Str("id")), n("project", v["project"]))
		},
		func(v Values) Request {
			return flat("image", "/images/"+o.Str("id")+"/members", body{"member": v["project"]})
		})
}
