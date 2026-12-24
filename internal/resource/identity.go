package resource

import (
	"net/url"
	"time"
)

func identityKinds() []*Kind {
	const svc, group = "identity", "Identity"
	return []*Kind{
		{
			Name: "project", Title: "Projects", Aliases: []string{"proj", "tenant"}, Group: group,
			Service: svc, Path: "/projects", ListKey: "projects", NonAdminPath: "/auth/projects",
			Columns: []Column{
				nameOf("project"), attr("ID", "id"), ref("DOMAIN", "domain_id", "domain"), yesNo("ENABLED", "enabled"), attr("DESCRIPTION", "description"),
			},
			Links: []Link{
				{Label: "Role assignments", Kind: "assignment", Match: sameID("id", "scope.project.id"), Prefill: prefill("project", "id")},
			},
			Actions: append(quotaActions(), enableActions("project")...),
			Create:  namedForm("project", "/projects", true), CreateKey: "project", Deletable: true,
		},
		{
			Name: "user", Title: "Users", Group: group, Admin: true,
			Service: svc, Path: "/users", ListKey: "users",
			Columns: []Column{
				nameOf("user"), attr("ID", "id"), ref("DOMAIN", "domain_id", "domain"), attr("EMAIL", "email"), yesNo("ENABLED", "enabled"),
			},
			Links: []Link{
				{Label: "Role assignments", Kind: "assignment", Match: sameID("id", "user.id"), Prefill: prefill("user", "id")},
			},
			Actions: append(enableActions("user"), Action{Label: "set the password", Form: userPasswordForm}),
			Create:  userForm, CreateKey: "user", Deletable: true,
		},
		{
			Name: "group", Title: "Groups", Group: group, Admin: true,
			Service: svc, Path: "/groups", ListKey: "groups",
			Columns: []Column{nameOf("group"), ref("DOMAIN", "domain_id", "domain"), attr("DESCRIPTION", "description")},
			Links: []Link{
				{Label: "Members", Kind: "groupuser"},
				{Label: "Role assignments", Kind: "assignment", Match: sameID("id", "group.id")},
			},
			Open:   "Members",
			Create: namedForm("group", "/groups", true), CreateKey: "group", Deletable: true,
		},
		{
			Name: "groupuser", Title: "Members of a group", Group: group, Admin: true,
			Service: svc, ListKey: "users",
			PathOf:   func(p Object) string { return "/groups/" + p.Str("id") + "/users" },
			Columns:  []Column{nameOf("groupuser"), attr("ID", "id"), yesNo("ENABLED", "enabled")},
			CreateIn: groupUserForm, Deletable: true,
		},
		{
			Name: "role", Title: "Roles", Group: group, Admin: true,
			Service: svc, Path: "/roles", ListKey: "roles",
			Columns: []Column{nameOf("role"), attr("ID", "id"), attr("DESCRIPTION", "description")},
			Links:   []Link{{Label: "Assignments", Kind: "assignment", Match: sameID("id", "role.id"), Prefill: prefill("role", "id")}},
			Create:  namedForm("role", "/roles", false), CreateKey: "role", Deletable: true,
		},
		{
			Name: "assignment", Title: "Role assignments", Aliases: []string{"assign", "ra"}, Group: group, Admin: true,
			Service: svc, Path: "/role_assignments", ListKey: "role_assignments", NameKey: "role.name",
			Query:    map[string][]string{"include_names": {"true"}},
			ID:       assignmentPath,
			ItemPath: assignmentPath,
			Columns: []Column{
				attr("ROLE", "role.name"), attr("USER", "user.name"), attr("GROUP", "group.name"), attr("PROJECT", "scope.project.name"),
				attr("DOMAIN", "scope.domain.name"),
				{Title: "SYSTEM", Value: func(o Object, _ Resolver) string {
					if o.Get("scope.system") != nil {
						return "all"
					}
					return ""
				}},
				{Title: "INHERITED", Value: func(o Object, _ Resolver) string {
					if o.Str("scope.OS-INHERIT:inherited_to") != "" {
						return "yes"
					}
					return "no"
				}},
			},
			Create: assignmentForm, Deletable: true,
		},
		{
			Name: "domain", Title: "Domains", Group: group, Admin: true,
			Service: svc, Path: "/domains", ListKey: "domains",
			Columns: []Column{nameOf("domain"), attr("ID", "id"), yesNo("ENABLED", "enabled"), attr("DESCRIPTION", "description")},
			Links: []Link{
				{Label: "Projects", Kind: "project", Match: sameID("id", "domain_id"), Prefill: prefill("domain", "id")},
				{Label: "Users", Kind: "user", Match: sameID("id", "domain_id"), Prefill: prefill("domain", "id")},
			},
			Open:    "Projects",
			Actions: enableActions("domain"),
			Create:  namedForm("domain", "/domains", false), CreateKey: "domain", Deletable: true,
		},
		{
			Name: "appcred", Title: "App credentials", Aliases: []string{"ac"}, Group: group,
			Service: svc, Path: "/users/{user}/application_credentials", ListKey: "application_credentials",
			Columns: []Column{
				nameOf("appcred"), attr("ID", "id"),
				{Title: "ROLES", Value: func(o Object, _ Resolver) string {
					var out []any
					for _, r := range o.Objects("roles") {
						out = append(out, r["name"])
					}
					return join(out)
				}},
				attr("EXPIRES", "expires_at"), yesNo("UNRESTRICTED", "unrestricted"), attr("DESCRIPTION", "description"),
			},
			Create: appCredentialForm, CreateKey: "application_credential", Deletable: true,
			Result: func(o Object) string {
				return "Shown only once.\n\nid      " + o.Str("application_credential.id") + "\nsecret  " + o.Str("application_credential.secret")
			},
		},
		{
			Name: "service", Title: "Services", Aliases: []string{"svc"}, Group: group, Admin: true,
			Service: svc, Path: "/services", ListKey: "services",
			Columns: []Column{nameOf("service"), attr("TYPE", "type"), yesNo("ENABLED", "enabled"), attr("DESCRIPTION", "description")},
			Links:   []Link{{Label: "Endpoints", Kind: "endpoint", Match: sameID("id", "service_id"), Prefill: prefill("service", "id")}},
			Open:    "Endpoints",
			Create:  serviceForm, CreateKey: "service", Deletable: true,
		},
		{
			Name: "endpoint", Title: "Endpoints", Aliases: []string{"ep"}, Group: group, Admin: true,
			Service: svc, Path: "/endpoints", ListKey: "endpoints", NameKey: "url",
			Columns: []Column{
				ref("SERVICE", "service_id", "service"), attr("INTERFACE", "interface"), attr("REGION", "region_id"), attr("URL", "url"),
				yesNo("ENABLED", "enabled"),
			},
			Links:  []Link{{Label: "Service", Kind: "service", Match: sameID("service_id", "id")}},
			Create: endpointForm, CreateKey: "endpoint", Deletable: true,
		},
		{
			Name: "keystoneregion", Title: "Regions", Group: group, Admin: true,
			Service: svc, Path: "/regions", ListKey: "regions", NameKey: "id",
			Columns: []Column{nameOf("keystoneregion"), attr("PARENT", "parent_region_id"), attr("DESCRIPTION", "description")},
			Links:   []Link{{Label: "Endpoints", Kind: "endpoint", Match: sameID("id", "region_id"), Prefill: prefill("region", "id")}},
			Open:    "Endpoints",
			Create:  regionForm, CreateKey: "region", Deletable: true,
		},
	}
}

// assignmentPath is the URL of an assignment: it has no ID of its own.
func assignmentPath(o Object) string {
	who := "/users/" + url.PathEscape(o.Str("user.id"))
	if g := o.Str("group.id"); g != "" {
		who = "/groups/" + url.PathEscape(g)
	}
	role := "/roles/" + url.PathEscape(o.Str("role.id"))
	on := "/system"
	if p := o.Str("scope.project.id"); p != "" {
		on = "/projects/" + url.PathEscape(p)
	} else if d := o.Str("scope.domain.id"); d != "" {
		on = "/domains/" + url.PathEscape(d)
	}
	if o.Str("scope.OS-INHERIT:inherited_to") != "" {
		return "/OS-INHERIT" + on + who + role + "/inherited_to_projects"
	}
	return on + who + role
}

var domainField = Field{Key: "domain", Label: "Domain", Type: Select, Kind: "domain", Help: "Empty: the domain of the token."}

func namedForm(what, path string, inDomain bool) func() *Form {
	return func() *Form {
		fields := []Field{{Key: "name", Label: "Name", Required: true}, {Key: "description", Label: "Description"}}
		if inDomain {
			fields = append(fields, domainField)
		}
		return &Form{
			Title: "New " + what, Fields: fields,
			CLI: oneCommand(func(v Values, n Namer) *Command {
				return command(what+" create", v["name"]).opt("--domain", n("domain", v["domain"]), "--description", v["description"])
			}),
			Submit: func(v Values) (Request, error) {
				b := body{"name": v["name"]}
				set(b, v, "description", "description", "domain_id", "domain")
				return post("identity", path, what, b), nil
			},
		}
	}
}

func userForm() *Form {
	return &Form{
		Title: "New user",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true},
			{Key: "password", Label: "Password", Secret: true},
			{Key: "email", Label: "Email"},
			{Key: "project", Label: "Default project", Type: Select, Kind: "project"},
			domainField,
		},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("user create", v["name"]).flag("--password-prompt", v["password"] != "").
				opt("--email", v["email"], "--project", n("project", v["project"]), "--domain", n("domain", v["domain"]))
		}),
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"]}
			set(b, v, "password", "password", "email", "email", "default_project_id", "project", "domain_id", "domain")
			return post("identity", "/users", "user", b), nil
		},
	}
}

func assignmentForm() *Form {
	return &Form{
		Title: "Give a role on a project",
		Fields: []Field{
			{Key: "role", Label: "Role", Type: Select, Kind: "role", Required: true},
			{Key: "project", Label: "Project", Type: Select, Kind: "project", Required: true},
			{Key: "user", Label: "User", Type: Select, Kind: "user", Required: true, Visible: func(v Values) bool { return v["group"] == "" }},
			{Key: "group", Label: "Group", Type: Select, Kind: "group", Visible: func(v Values) bool { return v["user"] == "" }, Help: "Instead of a user."},
		},
		CLI: oneCommand(func(v Values, n Namer) *Command {
			return command("role add", n("role", v["role"])).
				opt("--project", n("project", v["project"]), "--user", n("user", v["user"]), "--group", n("group", v["group"]))
		}),
		Submit: func(v Values) (Request, error) {
			o := Object{"role": body{"id": v["role"]}, "scope": body{"project": body{"id": v["project"]}}, "user": body{"id": v["user"]}}
			if v["group"] != "" {
				o["group"] = body{"id": v["group"]}
			}
			return Request{Method: "PUT", Service: "identity", Path: assignmentPath(o)}, nil
		},
	}
}

func appCredentialForm() *Form {
	return &Form{
		Title: "New application credential",
		Fields: []Field{
			{Key: "name", Label: "Name", Required: true, Help: "It gets your roles on the current project."},
			{Key: "description", Label: "Description"},
			{Key: "expires", Label: "Expires at", Help: "UTC, such as 2027-01-31T00:00:00. Empty: never.",
				Validate: func(s string) error {
					_, err := time.Parse("2006-01-02T15:04:05", s)
					return err
				}},
		},
		CLI: oneCommand(func(v Values, _ Namer) *Command {
			return command("application credential create", v["name"]).opt("--description", v["description"], "--expiration", v["expires"])
		}),
		Submit: func(v Values) (Request, error) {
			b := body{"name": v["name"]}
			set(b, v, "description", "description", "expires_at", "expires")
			return post("identity", "/users/{user}/application_credentials", "application_credential", b), nil
		},
	}
}

func identityPatch(what string, o Object, b body) Request {
	return Request{Method: "PATCH", Service: "identity", Path: "/" + what + "s/" + o.Str("id"), Body: body{what: b}}
}

func enableActions(what string) []Action {
	return []Action{
		{Key: "e", Label: "enable", Admin: true, Request: func(o Object) Request { return identityPatch(what, o, body{"enabled": true}) },
			Enabled: func(o Object) bool { return o.Str("enabled") == "false" }},
		{Key: "D", Label: "disable", Admin: true, Confirm: true, Danger: true,
			Request: func(o Object) Request { return identityPatch(what, o, body{"enabled": false}) },
			Enabled: func(o Object) bool { return o.Str("enabled") != "false" }},
	}
}

func userPasswordForm(o Object) *Form {
	return single("Set the password of "+o.Str("name"), []Field{{Key: "password", Label: "Password", Secret: true, Required: true}},
		func(_ Values, n Namer) *Command {
			return command("user set", n("user", o.Str("id"))).flag("--password-prompt", true)
		},
		func(v Values) Request { return identityPatch("user", o, body{"password": v["password"]}) })
}

func groupUserForm(p Object) *Form {
	return single("Add a member to "+p.Str("name"), []Field{pick("user", "User", "user")},
		func(v Values, n Namer) *Command {
			return command("group add user", n("group", p.Str("id")), n("user", v["user"]))
		},
		func(v Values) Request {
			return Request{Method: "PUT", Service: "identity", Path: "/groups/" + p.Str("id") + "/users/" + url.PathEscape(v["user"])}
		})
}

func serviceForm() *Form {
	return single("New service", []Field{
		{Key: "name", Label: "Name", Required: true},
		{Key: "type", Label: "Type", Required: true, Help: "Such as compute or network."},
		{Key: "description", Label: "Description"},
	}, func(v Values, _ Namer) *Command {
		return command("service create", v["type"]).opt("--name", v["name"], "--description", v["description"])
	}, func(v Values) Request {
		b := body{"name": v["name"], "type": v["type"]}
		set(b, v, "description", "description")
		return post("identity", "/services", "service", b)
	})
}

func endpointForm() *Form {
	return single("New endpoint", []Field{
		pick("service", "Service", "service"),
		choose("interface", "Interface", "public", "internal", "admin"),
		{Key: "url", Label: "URL", Required: true},
		{Key: "region", Label: "Region", Type: Select, Kind: "keystoneregion"},
	}, func(v Values, n Namer) *Command {
		return command("endpoint create", n("service", v["service"]), v["interface"], v["url"]).opt("--region", v["region"])
	}, func(v Values) Request {
		b := body{"service_id": v["service"], "interface": v["interface"], "url": v["url"]}
		set(b, v, "region_id", "region")
		return post("identity", "/endpoints", "endpoint", b)
	})
}

func regionForm() *Form {
	return single("New region", []Field{{Key: "name", Label: "ID", Required: true}, {Key: "description", Label: "Description"}},
		func(v Values, _ Namer) *Command {
			return command("region create", v["name"]).opt("--description", v["description"])
		},
		func(v Values) Request {
			b := body{"id": v["name"]}
			set(b, v, "description", "description")
			return post("identity", "/regions", "region", b)
		})
}
