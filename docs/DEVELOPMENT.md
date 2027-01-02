# Building WAN Pulse

| Directory | Contents |
| --- | --- |
| [src](../src) | Go module, WAN state machine, notification delivery, RPC handlers, release verification and Go tests |
| [src/cmd/vpn](../src/cmd/vpn) | Optional VLESS executable |
| [src/internal/wire](../src/internal/wire) | Request and response types shared over stdin |
| [luci](../luci) | LuCI view, dashboard, styles, artwork, English catalog, menu and permissions |
| [openwrt](../openwrt) | Runtime scripts, hotplug and package lifecycle hooks |
| [tools](../tools) | Reproducible packaging, build and signing tools |
| [tests](../tests) | Offline Chromium checks |
| [docs](.) | Product artwork, screenshots and release notes |
| [licenses](../licenses) | Third-party notices |

## Local build

Use Linux with Docker, Git, Python 3 and the Go version listed in [src/go.mod](../src/go.mod). From the repository root run

```sh
sh tools/build.sh
```

The build verifies Go modules, runs the Go tests, cross-compiles both programs to `build/<GOARCH>/` and writes IPKs, APKs and a manifest to `dist/`. The packager combines [dashboard.js](../luci/dashboard.js) with [wan-telegram.js](../luci/wan-telegram.js) and embeds the icon, CSS and English translations in the view. It installs the header image separately at `/www/luci-static/resources/wan-telegram/aurora.webp`. The Russian source strings serve as translation keys. Run the UI tests in a Python environment with Playwright and its Chromium browser installed.

```sh
python3 tests/test_ui.py
sh tests/test_uninstall.sh
```

## Platforms

| Go target | OpenWrt architecture identifiers |
| --- | --- |
| arm64 | `aarch64_cortex-a53`, `aarch64_cortex-a72`, `aarch64_cortex-a76`, `aarch64_generic` |
| arm | `arm_cortex-a7`, `arm_cortex-a7_neon-vfpv4`, `arm_cortex-a7_vfpv4`, `arm_cortex-a9`, `arm_cortex-a9_neon`, `arm_cortex-a9_vfpv3-d16`, `arm_cortex-a15_neon-vfpv4` |
| mips | `mips_24kc`, `mips_mips32` |
| mipsle | `mipsel_24kc`, `mipsel_74kc`, `mipsel_mips32` |
| amd64 | `x86_64` |

Both 24.10 IPKs and 25.12 APKs use static binaries. The ARMv7 and MIPS builds use software floating point. The installer and updater select only the exact package manager architecture. The signed manifest retains the original top-level IPK pair for existing AX3000T installations. Keep the full document under 16 KiB.

Hardware validation covers OpenWrt 24.10 on the AX3000T. On an AX3000T running the 24.10.6 kernel we also exercised an isolated OpenWrt 25.12.7 armsr/armv8 root with apk-tools 3.0.5 and real package dependencies including mwan3 2.12.0-r3. The tmpfs lab allows local files with the test-only --force-non-repository option. Service restarts and dependency scripts are disabled in this lab. The test covers signed 3.2.0 package input, 3.3.0 candidate packages, status, journal migration, a deliberately missing VPN binary, automatic rollback, reinstallation and removal. Boot, physical networking and real kernel modules on 25.12 remain untested. Read /etc/apk/arch before falling back to apk --print-arch because aarch64 and aarch64_generic differ here.

The x86_64 APK check uses an isolated root with stub dependencies and no lifecycle scripts. All other targets require on-device validation. The runtime expects mwan3 interface tracking, a single active member in the iptables policy for multi-WAN, and a readable Ethernet carrier and speed for port alerts. The installer requires usign, jsonfilter, sha256sum and flock.

Builds disable inlining only in the Go formatting package to keep the ARM64 executable within the same alignment boundary. CPU-specific package data is compressed once for each program and reused across compatible IPKs. The LuCI packager interns literal translation keys, checks the English catalog and embeds both languages in the view.

## Dashboard data

The LuCI view starts with the `wan-telegram status` RPC. Periodic refreshes send the last revision to the read-only `poll` method. An unchanged response lets the client reuse its existing data. The revision covers file identities and timestamps, policy, link states, device names, speeds, active workers and boot time. Older clients can continue requesting full status. The `live` field includes physical link speeds from sysfs and recent events. The active route still comes from mwan3. Each enabled threshold uses its own 60-second monotonic confirmation window for degradation and recovery. No carrier resets the pending observation. The network editor sends a validated JSON string via the save RPC. Only the first channel is monitored in single mode.

[history.go](../src/history.go) keeps events for 24 hours, retaining the newest six during quiet periods and capping the journal at 128 entries in `/var/run/wan-telegram/journal.json` on tmpfs. The monitor, server checks and delivery workers share a separate journal lock. Successful sends include a plain text preview. Changing the bot or chat clears the journal, as does a reboot. The UI tests use synthetic events and server names.

Two RPC methods require write access. `trim_history` keeps the newest six entries and `clear_history` removes them all. Separate methods prevent an older backend from treating a partial cleanup as a request to delete everything. Both use the journal lock and preserve the WAN port baseline. The view requests fresh status after confirmation. The delivery receipt, pending notifications and monitor timers live outside the journal.

## Quiet hours

The optional `night` setting uses Moscow time. From 23:00 up to 08:00, [night.go](../src/night.go) counts eligible routine alerts in `/var/run/wan-telegram/night.json`. The digest is separate from the delivery queue so it cannot block outage reports. Startup alerts also respect the independent startup switch. Manual tests bypass quiet hours.

The existing minute check wakes the sender for a due digest. A temporary delivery failure retains the counters for a retry. The counters reset on reboot, when the destination changes, or when quiet hours are disabled.

## Server stability

The existing minute watchdog checks the subscription fingerprint and the deadline under the scan lock. The optional `scan_hours` setting accepts 0, 1, 3, 6, 12 or 24. Missing values default to 3. Zero disables the periodic deadline. A new subscription, an empty pool or a manual request can still start a scan. The ten-minute error backoff applies to the same subscription. Each successful scan resets the timer. During the same boot the deadline uses uptime. After reboot, WAN Pulse uses the saved completion time and reports the next scheduled minute in `pool.next`.

The scanner stores up to five cycles of three chronological samples per candidate in the existing routes file. A zero is a missed probe. Only successful scans replace this file. The 128-entry limit includes all selected servers. Each key follows the endpoint, TLS name and credentials across renames. Only the selected servers' safe labels, timings, hit counts and ratings reach LuCI. A legacy list stays usable while the watcher collects its first samples.

The current cycle needs two successful probes. Three successes outrank two. Rank lossless high and medium candidates first, then medium candidates with previous misses, then low candidates. A server with two replies always rates low. Within each group, lower cost wins. Cost in milliseconds equals the current median plus twice the spread plus 3400 times the fraction of missed probes across the history. Spread averages two mean absolute deviations from the respective medians, one for the latest cycle and one for the whole window. Only successful replies contribute to latency statistics.

Multiply the cost by 0.95 for an endpoint in the previous selection, using the same identity as its history. Multiply medium costs by 1.25. This gives a lossless medium candidate a place ahead of a high candidate only when its retention-adjusted cost is more than 20% lower. Integer comparisons preserve these ratios. Equal scores favor high stability, then existing endpoints, then lower median and peak. The eligibility, hit count and tier checks take precedence over these weights.

Confirm chat access in rank order until six distinct endpoints pass or all candidates have been tried. Put confirmed high servers first for delivery, preserving relative order within each grade. The order of confirmations can therefore differ from the final list. Manual and scheduled checks share this logic.

The rating is low if the latest cycle missed a probe, at least 20% of the window was missed, or spread exceeds 35% of the current median. Otherwise, any earlier miss or spread over 15% gives a medium rating. The rest are high. These thresholds describe the samples collected, with no background traffic beyond normal scans.

## Resource use

The minute watchdog checks the scan deadline in the existing sampler before starting an independent worker. A slow scan cannot block the next link check. The worker repeats eligibility checks under its own lock. The scan lock prevents overlapping workers. After a successful scan, a private, boot-local record tracks file identity, size and nanosecond change and modification times for the configuration, subscription and saved routes. Before the deadline an unchanged set can skip decoding all three files. A manual scan, a due timer, a missing stamp or a changed file takes the full path. LuCI receives no file stamps.

A single UCI batch resolves all automatic device names. The cache in `/var/run/wan-telegram/devices.json` is valid only for the same interfaces and network file stamps. Unresolved devices are retried. Carrier, speed, reachability and policy are sampled live. The journal stamp and expiry deadline in the monitor state let an idle tick skip decoding history until the next expiry or a concurrent write.

At most two VPN helpers handle probes during a scan. The helpers exchange newline-delimited JSON over private pipes. Each request opens a fresh tunnel and checks TLS. Only probes can share a process. Each chat check and message uses a single-use process. Older helpers respond once without acknowledging streaming, so the next probe starts another process. Helpers exit when their input closes.

The LuCI view avoids replacing unchanged cards, history and server rows. During an active scan a single progress poll replaces the overview timer's requests. Polling skips hidden tabs and unsaved edits. The offline browser tests exercise these transitions.

## Publish a release

Main pushes and pull requests run the test build. Update [src/VERSION](../src/VERSION) and [docs/RELEASE.md](RELEASE.md) before pushing a matching annotated tag such as `v3.3.0-r1`. The tag workflow verifies the version, signs the manifest and publishes a stable GitHub release. Pin the installer commands in all three README files to the release tag. Check that the installer from the tag matches the release asset.

The release job needs a dedicated base64 Ed25519 seed in the repository Actions secret `WAN_TELEGRAM_RELEASE_KEY`. The public key lives in [src/release.pub](../src/release.pub). The raw signature serves existing routers. The same signature with a usign header is used during initial setup. Keep the private key out of Git and restrict who can publish tags. A fork needs its own release key, installer public key and repository URLs. No router credentials are needed to build packages.

The package names, RPC object and LuCI route retain their original names for upgrades from WAN Telegram.

[GPL-3.0-or-later](../COPYING) · [Notices](../licenses/NOTICE)
