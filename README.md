# silo-plugins-requests-every-arr

One [Silo](https://github.com/Silo-Server/silo-server) request plugin for
**Seerr** (Overseerr/Jellyseerr), **Radarr**, **Sonarr** and **HolyArrs**.

The plugin (`silo.requests.everyarr`) declares four `request_router.v1`
capabilities, served by one binary. In Silo's request settings each one is a
server type of its own, so you can mix backends and route between them with
Silo's request routes:

| Capability | Backend | Seasons | Download progress | Approval | Admin connection defaults |
| --- | --- | --- | --- | --- | --- |
| `seerr` | Seerr | whole series | yes | Silo **or Seerr** | quality profile, root folder |
| `radarr` | Radarr | – | yes | Silo | quality profile, root folder |
| `sonarr` | Sonarr | yes | yes | Silo | quality profile, root folder |
| `holyarrs` | HolyArrs | yes | no | Silo **or HolyArrs** | Pick rules, Library folder |

It replaces three plugins whose code it carries:
[silo-plugins-requests-seerr](https://github.com/Silo-Community/silo-plugins-requests-seerr),
[silo-plugins-requests-arr](https://github.com/Silo-Community/silo-plugins-requests-arr) and
[silo-plugins-requests-holyarrs](https://github.com/grtn91/silo-plugins-requests-holyarrs).
Each backend keeps its behaviour; see [docs/backends](docs/backends) for the
details of each.

## Request settings

Every Arr builds against the official Silo Plugin SDK v0.44.0. The host
contract was checked against Silo Server v0.24.1. Users request titles in
Silo under their usual permissions. Silo controls HD and 4K tiers, season
selection where supported, and who may approve requests.

Admins set profiles and folders on each connection. To give specific users
different defaults, create a Silo request route matching their accounts and
override the destination settings for the appropriate tier. For example, a
movie route can send HD requests from one account to a different Radarr root
folder. Silo has no per-request profile or folder controls at submission or
approval. For manual decisions in Seerr or HolyArrs, use backend approval.

HolyArrs applies the configured Pick rules and Library folder only to HD
requests approved through Silo. For 4K, HolyArrs uses its own rules and
folder.

## Upgrading from a build with personal choices

Review connection defaults and route overrides before enabling requests.
The plugin ignores old `*_chosen_by` settings, including in routes. Remove
those keys when editing saved configuration. Keep the actual profiles,
folders, Pick rules, requester mapping and approval settings. Check pending
requests before approval because earlier personal selections cannot be
replayed by released Silo. Existing HolyArrs approval retries retain the
settings already recorded in their target IDs.

To recover the previous source, including its tests, manifest and SDK pin,
run this from a clone with the repository history. It creates a separate
worktree for reference. That implementation requires the experimental SDK
and host to offer personal choices.

```sh
git worktree add --detach ../every-arr-legacy cedf27e1f5332c4f89d77855e7ba2e39df40c5ed
```

## Approval in Silo or in the backend

Seerr and HolyArrs have their own approval queues. The **Approval** setting
(`approval_mode`) decides which one is used:

| | In Silo (default) | In Seerr / In HolyArrs |
| --- | --- | --- |
| Who approves | Silo's admins | the backend's admins |
| What the backend receives | an approved request | a pending request |
| Profile / folder | from the connection or route | picked by the backend's admin in the backend |
| Silo shows while pending | – | "Awaiting approval" |

**Seerr, in Seerr:** needs *Attribute requests to* = *Map to Silo users*.
Mapped users are created with the REQUEST permission only, so their requests
wait in Seerr's queue. The requester is mapped on each connection's own Seerr.
A requester who cannot be mapped there fails that connection's targets instead
of falling back to the API key's admin, which would approve the request.
Seerr users that already hold auto-approve skip the queue: Seerr decides that
per user.

**HolyArrs, in HolyArrs:** the plugin never approves. The account needs only
the `ask` permission (and `ask_four_k` for 4K), must not hold `auto_approve`,
and must not be HolyArrs' owner (HolyArrs may approve the owner's requests on
its own, and the key cannot read that setting). Test checks this, and every
request checks it again before anything is asked, so a permission granted
later fails the request instead of skipping HolyArrs' queue. An account that
cannot be read fails the request too, unless HolyArrs is down: then Silo tries
again by itself. A request turned down in HolyArrs fails the Silo target.

**HolyArrs, in Silo:** the plugin approves the HolyArrs request with the
chosen Pick rules and Library folder. With HolyArrs storage groups on and the
folder left on *HolyArrs default*, the groups place the title. A *manual*
group leaves the folder to a person: the target stays queued and says so.
Approve that request in HolyArrs, picking the folder there. Picking a folder
on the connection affects future requests only.

The approval is decided when Silo hands the request over, with that
request's route overrides. If it does not go through (HolyArrs was
slow, or rolled it back), the target's id records what is still owed, and the
next status check retries exactly that approval, after checking the HolyArrs
request is still for the same title and quality. Status checks never approve
anything else: Silo polls with the connection's saved settings, which may not
be the ones the request was routed with.

**Known limitation:** if a HolyArrs admin turns a request down at the same
moment the plugin approves it, the approval can win, because HolyArrs also
approves turned-down requests and its API has no "only if still waiting"
option. The window is one round trip.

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
  `require_mapped_user`, `{radarr,sonarr}[_4k]_{server_id,profile_id,root_folder}`.
- **radarr / sonarr:** `service_kind` (fixed), `root_folder`,
  `quality_profile_id`, `tags`, `is_default`, `is_4k`, `is_default_4k`,
  `search_on_add`, `minimum_availability` (Radarr), `monitor`, `series_type`,
  `season_folder`, `metadata_language` (Sonarr), `anime_enabled`,
  `anime_root_folder`, `anime_quality_profile_id`, `anime_tags`.
- **holyarrs:** `approval_mode`, `supports_4k`, `hd_quality`, `fourk_quality`,
  `{movie,show}_pick_rules`, `{movie,show}_library_folder`.

`approval_mode` is the only approval setting; when it is absent, approval is
in Silo. The older plugins' `auto_approve` switch is not read.

## Moving from the separate plugins

The plugin id is new, so Silo treats it as a new plugin: install it, add the
servers again under the new server types, and point your request routes at
them. Then disable or remove the old plugins. The old plugins are not changed.

Set **Approval** explicitly when re-creating a connection that had
auto-approve off:

| Old plugin and setting | Set `approval_mode` to |
| --- | --- |
| HolyArrs, `auto_approve` off | `holyarrs` |
| HolyArrs, `auto_approve` on (default) | `silo` |
| Seerr, mapped users, `auto_approve` off | `seerr` |
| Seerr, anything else | `silo` |

## Build and test

```sh
GOWORK=off go build ./...
GOWORK=off go test -race ./...
```

Releases run from a `v*` tag or a manual dispatch of
the Release workflow, which builds linux/amd64, linux/arm64, darwin/arm64 and
freebsd/amd64 and publishes the binaries, per-platform manifests and
checksums.

API details per backend: [docs/API_COMPATIBILITY.md](docs/API_COMPATIBILITY.md).

## License

AGPL-3.0-only, like the plugins it is derived from.
