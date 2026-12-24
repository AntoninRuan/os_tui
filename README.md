# ostui

A terminal UI for OpenStack: browse, create, act on and delete resources.

The authentication and token caching are inspired by [openstacg](https://github.com/arnaudmorin/openstacg), and its
authentication plugins work here too.

    make install                  # to ~/.local/bin, or PREFIX=/other/path
    ostui --cloud OVH_PAR         # a cloud of clouds.yaml
    ostui --cloud OVH_PAR --readonly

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
| Compute | servers, flavors, keypairs, server groups | all | start, stop, reboot, console log, VNC URL, create an image |
| Compute (admin) | hypervisors, aggregates, compute services, migrations | aggregates | enable / disable a service, hosts of an aggregate |
| Network | networks, subnets, ports, routers, floating IPs, port forwardings, security groups and rules, trunks, subnet pools, address scopes and groups, QoS, RBAC | all | router interfaces and gateway, floating IP association, bandwidth limits |
| Network (admin) | agents, segments | | enable / disable an agent |
| Storage | volumes, snapshots, backups, volume types, transfers, volume services (admin) | all but services | attach, detach, extend, restore a backup |
| Image | images | upload | |
| Load balancing | load balancers, listeners, pools, members, health monitors, L7 policies and rules, amphorae (admin) | all but amphorae | failover, cascade delete |
| Object store | containers, objects | containers | |
| Shares | shares, snapshots, share networks | all | |
| DNS | zones, records | all | |
| Orchestration | stacks and their resources | stacks | |
| Containers | clusters, cluster templates | | |
| Key manager | secrets, secret containers: metadata only, never the payload | | |
| Bare metal (admin) | nodes, ports | | power on / off |
| Placement (admin) | resource providers | | |
| Workflow | workflows, executions | | |
| Identity | projects, application credentials | all | |
| Identity (admin) | users, groups, roles, role assignments, domains, services, endpoints, regions | all but the last three | |

Flavors, volume types and projects are created by an administrator. The forms of an administrator have more fields:
host and hypervisor of a server, host of a port, distributed / HA routers, owner project of the network resources.
A picker accepts a typed ID when nothing matches it.

### As an administrator

These are only shown with the `admin` role or `--admin`; the ones without a key are in the actions menu (`a`).

| | |
|---|---|
| Servers | live migrate (`m`), cold migrate, evacuate, reset the state, force delete; HOST column |
| Compute services | enable, disable, force down, delete; abort or force a live migration from `:migration` |
| Flavors, volume types | properties, access of the projects |
| Volumes | migrate to another pool (`m`), reset the state, force delete (snapshots and backups too); `:volumepool` |
| Volume services | enable, disable |
| Images | deactivate, reactivate |
| Network | host of a port, external / shared networks, routers and networks of an agent, agents of a router or network |
| Projects | show and set the compute, volume and network quotas |
| Identity | enable / disable a project, user or domain; password of a user; members of a group; services, endpoints, regions |
| Bare metal | provision state, maintenance, reboot |
| Placement | inventory and usage of a provider |

To empty a host: `:hv`, `⏎` on the host for its servers in every project, `ctrl+a` to mark them, `m` to live migrate them.

## Authentication

Types: password, token, v3applicationcredential, v3totp. Any other type `foo` runs the `openstacg-auth-foo`
program, with the same protocol as openstacg.

The token is cached in the Linux kernel keyring, in memory only, until it expires; the catalog goes to
`~/.cache/ostui/`. Without a keyring there is no cache. `--no-cache` disables it.

## Where to change what

| To change | Edit |
|---|---|
| colours, glyphs, sizes, refresh rate after a change | `internal/ui/theme.go` |
| keys, footer and help texts | `internal/ui/keymap.go` |
| columns, forms, actions and links of a resource, or add one | `internal/resource/{compute,network,storage,loadbalancer,identity,platform}.go` |
| page layout: header, sidebar, activity, footer | `internal/ui/view.go` |
| the table, describe view, forms, dialogs | `internal/ui/{list,text_screen,form,modals}.go` |
| what the overview counts, and the quotas | `internal/resource/quota.go` |
| the `openstack` commands shown by the forms | `internal/resource/cli.go`, or `CLI` next to the form |
| what `⏎` opens for a resource | its `Open` in `internal/resource/*.go` |
| service types of the catalog | `internal/cloud/services.go` |
| the fake cloud of the tests | `internal/fakecloud/*.go` |
