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

| | browse | create | delete | actions |
|---|---|---|---|---|
| Servers | ✔ | ✔ | ✔ | start, stop, reboot, console log, VNC URL, create an image |
| Flavors | ✔ | | | |
| Keypairs | ✔ | import | ✔ | |
| Networks, subnets, ports | ✔ | ✔ | ✔ | |
| Routers | ✔ | ✔ | ✔ | add / remove an interface, set the gateway |
| Floating IPs | ✔ | ✔ | ✔ | associate, disassociate |
| Security groups and rules | ✔ | ✔ | ✔ | |
| Volumes | ✔ | ✔ | ✔ | attach, detach, extend |
| Snapshots | ✔ | ✔ | ✔ | |
| Images | ✔ | | ✔ | |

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
| columns, forms, actions and links of a resource, or add one | `internal/resource/{compute,network,storage}.go` |
| page layout: header, sidebar, activity, footer | `internal/ui/view.go` |
| the table, describe view, forms, dialogs | `internal/ui/{list,text_screen,form,modals}.go` |
| what the overview counts, and the quotas | `internal/resource/quota.go` |
| the `openstack` commands shown by the forms | `internal/resource/cli.go` |
| what `⏎` opens for a resource | its `Open` in `internal/resource/*.go` |
| the fake cloud | `internal/demo/demo.go` |
