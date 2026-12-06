# silo-plugins-requests-every-arr

One [Silo](https://github.com/Silo-Server/silo-server) request plugin for
**Seerr** (Overseerr/Jellyseerr), **Radarr**, **Sonarr** and **HolyArrs**.

The plugin (`silo.requests.everyarr`) declares four `request_router.v1`
capabilities, served by one binary. In Silo's request settings each one is a
server type of its own, so you can mix backends and route between them with
Silo's request routes:

| Capability | Backend | Seasons | Download progress | Approval | Requester / approver can pick |
| --- | --- | --- | --- | --- | --- |
| `seerr` | Seerr | whole series | yes | Silo **or Seerr** | quality profile, root folder |
| `radarr` | Radarr | – | yes | Silo | quality profile, root folder |
| `sonarr` | Sonarr | yes | yes | Silo | quality profile, root folder |
| `holyarrs` | HolyArrs | whole series | no | Silo **or HolyArrs** | Pick rules, Library folder |

It replaces three plugins whose code it carries:
[silo-plugins-requests-seerr](https://github.com/Silo-Community/silo-plugins-requests-seerr),
[silo-plugins-requests-arr](https://github.com/Silo-Community/silo-plugins-requests-arr) and
[silo-plugins-requests-holyarrs](https://github.com/grtn91/silo-plugins-requests-holyarrs).
Each backend keeps its behaviour; see [docs/backends](docs/backends) for the
details of each.

## Requirements

- A Silo server that supports **request options** to let requesters or
  approvers pick. Today that is the `grtn91/request-requester-options` branch
  of silo-server. Older servers run the plugin with every setting chosen by
  the admin.
- The plugin builds against the Silo Plugin SDK v0.40.0 plus the
  requester-options change, pinned from the fork
  `github.com/grtn91/silo-plugin-sdk` (see `go.mod`). This switches to an
  upstream release once one includes it.

## Who picks the quality profile and folder

Each pickable setting has a **"… is chosen by"** select:

| Choice | Effect |
| --- | --- |
| **Admin** (default) | The setting saved on the server always applies. |
| **Requester** | The person requesting picks from the server's choices; an admin can change the pick when approving. |
| **Admin on approval** | The admin picks when approving. |

The saved setting stays the preselected value and applies whenever nobody
picks, such as for requests approved automatically or in bulk. Silo writes the
pick into the connection's config for that one request; the plugin checks it
against the backend again before sending it:

- **Radarr/Sonarr:** a picked profile or folder that no longer exists fails
  that target with a clear message. An anime override (`anime_quality_profile_id`,
  `anime_root_folder`) still wins for anime titles.
- **Seerr:** the existing server, profile and folder checks apply.
- **HolyArrs:** Pick rules apply to HD requests only (HolyArrs uses its 4K
  Pick rules for 4K). The Library folder applies to both; a 4K copy goes to
  HolyArrs' 4K folder when one is set.

Every choice a server lists is open to every requester. Leave a setting on
Admin when not all of its choices should be.

## Approval in Silo or in the backend

Seerr and HolyArrs have their own approval queues. The **Approval** setting
(`approval_mode`) decides which one is used:

| | In Silo (default) | In Seerr / In HolyArrs |
| --- | --- | --- |
| Who approves | Silo's admins | the backend's admins |
| What the backend receives | an approved request | a pending request |
| Profile / folder | from the connection, or picked by requester or approver | picked by the backend's admin in the backend |
| Silo shows while pending | – | "Awaiting approval" |
| "Chosen by" selects | any | must be Admin |

**Seerr, in Seerr:** needs *Attribute requests to* = *Map to Silo users*.
Mapped users are created with the REQUEST permission only, so their requests
wait in Seerr's queue. A requester who cannot be mapped fails the request
instead of falling back to the API key's admin, which would approve it.
Seerr users that already hold auto-approve skip the queue: Seerr decides that
per user.

**HolyArrs, in HolyArrs:** the plugin never approves. The account needs only
the `ask` permission (and `ask_four_k` for 4K) and must not hold
`auto_approve`; Test checks both. A request turned down in HolyArrs fails the
Silo target.

**HolyArrs, in Silo:** the plugin approves the HolyArrs request with the
chosen Pick rules and Library folder. With HolyArrs storage groups on and the
folder left on *HolyArrs default*, the groups place the title. A *manual*
group leaves the folder to a person: the target stays queued and says so; pick
a folder for the connection, let the approver pick one, or approve it in
HolyArrs.

Radarr and Sonarr have no approval step: Silo approves.

## Setup per backend

| Backend | Account / API key | Notes |
| --- | --- | --- |
| Seerr | an admin API key, or a user with auto-approve, for approval in Silo | "Enable Scan" on Seerr's Radarr/Sonarr servers for download progress |
| Radarr / Sonarr | the instance's API key | add a Radarr server as *Radarr*, a Sonarr server as *Sonarr*; the plugin refuses the other kind |
| HolyArrs | a dedicated account with `ask` (+ `approve` for approval in Silo, `ask_four_k` for 4K, `manage_library` to list Pick rules and Library folders); API key with read and write scopes | do not use the owner account |

Use **Test** after entering the URL and API key: it loads profiles, folders
and Pick rules into the selects and checks permissions. It never submits a
request.

## Configuration keys

Key names match the plugins this one replaces, and Silo's routing reads the
Radarr/Sonarr keys (`service_kind`, `is_default`, `is_4k`, `is_default_4k`,
`anime_*`), so they must not change.

- **seerr:** `supports_4k`, `requester_mode`, `approval_mode`,
  `require_mapped_user`, `{radarr,sonarr}[_4k]_{server_id,profile_id,root_folder}`,
  `{radarr,sonarr}_{profile,folder}_chosen_by`.
- **radarr / sonarr:** `service_kind` (fixed), `root_folder`,
  `quality_profile_id`, `tags`, `is_default`, `is_4k`, `is_default_4k`,
  `search_on_add`, `minimum_availability` (Radarr), `monitor`, `series_type`,
  `season_folder`, `metadata_language` (Sonarr), `anime_enabled`,
  `anime_root_folder`, `anime_quality_profile_id`, `anime_tags`,
  `quality_profile_chosen_by`, `root_folder_chosen_by`.
- **holyarrs:** `approval_mode`, `supports_4k`, `hd_quality`, `fourk_quality`,
  `{movie,show}_pick_rules`, `{movie,show}_library_folder`, and their
  `_chosen_by` selects.

The older `auto_approve` switch is still read when `approval_mode` is absent
(HolyArrs: off means approval in HolyArrs; Seerr: off with mapped users means
approval in Seerr).

## Moving from the separate plugins

The plugin id is new, so Silo treats it as a new plugin: install it, add the
servers again under the new server types, and point your request routes at
them. Then disable or remove the old plugins. The old plugins are not changed.

## Build and test

```sh
GOWORK=off go build ./...
GOWORK=off go test -race ./...
```

`GOPRIVATE` must cover `github.com/Silo-Server/*` and `github.com/grtn91/*`
(CI sets `GOPROXY=direct`). Releases run from a `v*` tag or a manual dispatch of
the Release workflow, which builds linux/amd64, linux/arm64, darwin/arm64 and
freebsd/amd64 and publishes the binaries, per-platform manifests and
checksums.

API details per backend: [docs/API_COMPATIBILITY.md](docs/API_COMPATIBILITY.md).

## License

AGPL-3.0-only, like the plugins it is derived from.
