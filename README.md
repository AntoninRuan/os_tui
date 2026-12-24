# ostui

A terminal UI for OpenStack: browse, create, act on and delete resources.

    make build
    ./bin/ostui --demo                  # in-memory fake cloud, nothing to break
    ./bin/ostui --cloud OVH_PAR         # a cloud of clouds.yaml
    ./bin/ostui --cloud OVH_PAR --readonly

Without `--cloud`, it uses `$OS_CLOUD`, then the `OS_*` variables, then asks.

## Keys

`?` lists them all. Navigation is vim's: `hjkl`, `gg`/`G`, `ctrl+d`/`ctrl+u`, `ctrl+f`/`ctrl+b`, `H`/`M`/`L`, `/`, `n`/`N`.

- `⏎` or `l` opens the children (network → subnets, subnet and router → ports, security group → rules), or describes
  when there are none; `h` goes back; `d` always describes; `f` follows to any related resource.
- `n` creates, `a` opens the actions, `x` deletes, `space` marks for a batch.
- `:` goes to a kind (`:net`, `:sg web`), `:overview`, `:region GRA9`, `:cloud X`; `J`/`K` go to the next / previous kind.
- Forms have an insert and a normal mode (`esc`, `i`). `ctrl+p` shows the equivalent `openstack` command (`c` copies
  it), `ctrl+s` submits.

## Resources

The sidebar only shows the services of the catalog. Admin resources and fields need the `admin` role, or `--admin`
when your administrator role has another name.

| | resources | create | actions |
|---|---|---|---|
| Compute | servers, flavors, keypairs | servers, keypairs | start, stop, reboot, console log, VNC URL, create an image |
| Network | networks, subnets, ports, routers, floating IPs, security groups and rules | all | router interfaces and gateway, floating IP association |
| Storage | volumes, snapshots | all | attach, detach, extend |
| Image | images | | |
| Identity | projects, application credentials | all | |
| Identity (admin) | users, groups, roles, role assignments, domains, services, endpoints, regions | all but the last three | |

### As an administrator

These are only shown with the `admin` role or `--admin`; the ones without a key are in the actions menu (`a`).

| | |
|---|---|
| Projects | show and set the compute, volume and network quotas |
| Identity | enable / disable a project, user or domain; password of a user; members of a group; services, endpoints, regions |

## Authentication

Types: password, token, v3applicationcredential, v3totp. Any other type `foo` runs the `openstacg-auth-foo`
program, with the same protocol as [openstacg](https://github.com/arnaudmorin/openstacg).

The token is cached in the Linux kernel keyring, in memory only, until it expires; the catalog goes to
`~/.cache/ostui/`. Without a keyring there is no cache. `--no-cache` disables it.

## Where to change what

| To change | Edit |
|---|---|
| colours, glyphs, sizes, refresh rate after a change | `internal/ui/theme.go` |
| keys, footer and help texts | `internal/ui/keymap.go` |
| columns, forms, actions and links of a resource, or add one | `internal/resource/{compute,network,storage,identity}.go` |
| page layout: header, sidebar, activity, footer | `internal/ui/view.go` |
| the table, describe view, forms, dialogs | `internal/ui/{list,text_screen,form,modals}.go` |
| what the overview counts, and the quotas | `internal/resource/quota.go` |
| the `openstack` commands shown by the forms | `internal/resource/cli.go`, or `CLI` next to the form |
| what `⏎` opens for a resource | its `Open` in `internal/resource/*.go` |
| service types of the catalog | `internal/cloud/services.go` |
| the fake cloud | `internal/demo/{demo,generic}.go` |
