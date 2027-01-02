<img src="docs/brand/banner-en.svg" width="100%" alt="WAN Pulse — OpenWrt alerts in Telegram">

<p align="center">
  <a href="#quick-start"><img alt="Install" src="https://img.shields.io/badge/INSTALL-15803D?style=for-the-badge&amp;logo=openwrt&amp;logoColor=white"></a>
  <a href="#telegram"><img alt="Telegram" src="https://img.shields.io/badge/TELEGRAM-1676BA?style=for-the-badge&amp;logo=telegram&amp;logoColor=white"></a>
  <a href="#routes"><img alt="Delivery" src="https://img.shields.io/badge/DELIVERY-0F766E?style=for-the-badge"></a>
  <a href="#screenshots"><img alt="Interface" src="https://img.shields.io/badge/INTERFACE-6741B9?style=for-the-badge&amp;logo=lucide&amp;logoColor=white"></a>
  <a href="#help"><img alt="Help" src="https://img.shields.io/badge/HELP-9A4A16?style=for-the-badge&amp;logo=github&amp;logoColor=white"></a>
</p>

<p align="center">
  <a href="README.md">Русский</a> ·
  <a href="#remove">Uninstall</a> ·
  <a href="README_RU.md">Руководство</a> ·
  <a href="https://github.com/AKFeed/luci-app-wan-telegram/releases/latest">Download packages</a>
</p>

**WAN Pulse** sends Telegram alerts directly from your OpenWrt router. `mwan3` handles failover.

| Event | What the bot tells you |
| --- | --- |
| A port negotiates a lower speed | The affected port and its speed, then a recovery notice |
| The backup takes over | When the router switched and which link took over |
| The primary link recovers | How long you were on backup |
| The backup goes offline | Which backup went offline while the primary was up |
| All connections go down | When the outage started and ended, once a link recovers |
| The router restarts | When it booted and what might have caused the restart |

<a id="quick-start"></a>

<table>
<tr><td width="100%">

## 🚀 Install

<img src="docs/brand/compatibility-en.svg" width="342" alt="OpenWrt 24.10 · opkg · aarch64_cortex-a53. Tested on a Xiaomi AX3000T router.">

Set up tracking in **mwan3** first. WAN Pulse can monitor one primary connection and up to five backups. Use a failover policy with one active member at a time.

<details>
<summary>Check compatibility</summary>

```sh
if command -v opkg >/dev/null; then opkg print-architecture; else apk --print-arch; fi
mwan3 status
df -h /overlay /tmp
```

The installer selects a package by the exact architecture reported by the package manager. OpenWrt 24.10 uses IPKs and 25.12 uses APKs. Builds cover ARMv7, ARM64, MIPS, MIPSel and x86_64. Only the AX3000T configuration above has been tested on a physical router. We tested APK installation and rollback in an isolated OpenWrt 25.12.7 ARM64 environment. Other targets and APK support are experimental. See the [build matrix](docs/DEVELOPMENT.md#platforms).

</details>

### Over SSH

Log in to the router as `root` and run this command.

```sh
wp=$(wget -4O- https://raw.githubusercontent.com/AKFeed/luci-app-wan-telegram/v3.3.0-r1/install.sh) && sh -c "$wp"
```

1. Choose English or Russian for LuCI and Telegram separately.
2. Skip the optional VPN add-on if Telegram works directly or you only need Tachyon.
3. Review the packages and press `y` to install.

The installer fetches the latest stable release and checks the signature and package hashes.

<details>
<summary><b>Install from LuCI</b></summary>

For OpenWrt 24.10, download the IPKs matching your architecture from the [latest release](https://github.com/AKFeed/luci-app-wan-telegram/releases/latest). Open **System → Software** in LuCI and upload the main package first. For APKs use the SSH installer, which checks the WAN Pulse signature before installation.

- **luci-app-wan-telegram** uses about 3.58 MiB on the AX3000T.
- **wan-telegram-vpn** adds 5.56 MiB on that router for fallback delivery. You can install it later from **Settings → Updates and modules**.

</details>

<details>
<summary><b>Check the installer or set up multiple routers</b></summary>

Keep the following commands in the same SSH session. Start with a dry run.

```sh
f=$(mktemp) && wget -4 -O "$f" https://raw.githubusercontent.com/AKFeed/luci-app-wan-telegram/v3.3.0-r1/install.sh && sh "$f" --lang en --check
```

After a successful check, choose the options for this router. For example, to install both packages with an English interface and Russian messages, run

```sh
sh "$f" --lang en --alerts ru --vpn --yes
```

Use `--no-vpn` to skip the add-on on a new installation. An existing add-on stays installed. Omit the language flags with `--yes` to keep current preferences. The default on first install is Russian. Delete the temporary file with `rm -f "$f"`.

</details>

</td></tr>
</table>

<a id="telegram"></a>

## 💬 Connect Telegram

1. Use `/newbot` in [@BotFather](https://t.me/BotFather), open your new bot and send `/start`.
2. Go to **Services → WAN Pulse → Settings → Bot and delivery** in LuCI.
3. Enter a router name, the token and the **numeric ID of your private chat**. Groups, channels and `@username` are unsupported.
4. Click **Save**, then **Send test**. Under **Settings → Notifications**, turn on **Internet outages** and optionally **Router startup**.

> **One bot for multiple routers.** Reuse the token and chat ID. Give each router a different name, such as Home and Office. The name appears at the top of each message.

[Bot settings](docs/screenshots/delivery-en.png)

### Monitor a different interface or add another ISP

Open **Settings → Interfaces and speed**. Enter the mwan3 policy name and the interface names in priority order, starting with the primary. The defaults are `wan_failover`, `wan` and `wan2`. Choose a label for each connection. Leave the device empty for automatic detection or enter the physical Ethernet device, for example `eth1` under PPPoE. Choose **With backup** to track all configured links. WAN Pulse reads the mwan3 iptables policy and tracking states. It does not configure routes. Simultaneous load balancing is unsupported.

<a id="routes"></a>

## 🧭 How delivery works

```mermaid
flowchart LR
  A["mwan3"] --> B["WAN Pulse"]
  R["Router startup"] --> B
  B -->|"Direct"| T["Telegram"]
  B -->|"VPN"| P["Tachyon"]
  P --> T
  B -. "If Tachyon fails" .-> V["VLESS add-on"]
  V --> T
```

| How the router reaches Telegram | What to choose in Bot and delivery |
| --- | --- |
| Directly | Turn off **Use VPN** |
| Through the local Tachyon proxy | Turn on **Use VPN** |
| Through Tachyon with a fallback | Install the add-on in **Settings → Updates and modules**, then enable **VPN without Tachyon** |

LAN2 supplies internet access. The add-on provides another route to Telegram if the local proxy fails. It uses compatible VLESS servers with TCP, TLS and XTLS Vision from the Tachyon subscription. It skips REALITY and servers with TLS verification disabled. The router checks candidates again after a subscription change and keeps up to six.

## 🔔 When will the bot send an alert?

**Settings → Notifications** includes separate delays for switching to backup and losing the standby link. Both default to **five minutes**. The timers only affect alerts.

| Time | Event | Telegram |
| --- | --- | --- |
| 18:00 | `mwan3` moves traffic to LAN2 | The five-minute timer starts |
| 18:05 | WAN is still down | 🟠 **Switched to backup** at 18:00 |
| 18:12 | WAN recovers | 🟢 **Primary WAN restored** after 12 minutes on backup |

If WAN had recovered at 18:03, the bot would have skipped both alerts. During a total outage, the router waits until a connection returns to send the report. **Rebooting clears the queue.** Times in messages use Moscow time.

Enable **Brief outage summary** in **Settings → Notifications** for one message when three or more interruptions end before the configured delay. A 30-minute window starts on the first brief recovery. The next check after it closes reports counts and cumulative duration per link. Full outages and sustained failures keep separate alerts. Summaries are off by default.

Enable **Settings → Notifications → Quiet hours** to limit overnight alerts. This option is off by default. From **23:00 to 08:00 Moscow time**, the bot reports a total internet outage once connectivity returns. If **Router startup** is enabled, unexpected restarts and kernel panics also trigger overnight alerts.

At the first connected check from 08:00, the bot sends one digest of other alerts that met your notification rules and delays. A quiet night produces no message. You can still send a manual test from LuCI at any time. The counters live in RAM and reset on reboot, when you change the bot or chat, or when you turn off quiet hours.

When a link fails, WAN Pulse records available evidence about Ethernet carrier, port speed, interface and PPPoE state, gateway ping, router DNS and the local Tachyon proxy. A gateway can ignore pings and the router resolver can already use the backup. These observations help investigate an outage without assigning blame.

See **Servers** for the last successful check. Only failed checks stay in the journal. Scans yield to delivery and wait for route changes to settle. They also respect the locks used by the local `yt-region` and `twitch-region` scripts.

The SSH installer and the built-in updater from 3.2 onward stage signed copies of installed packages before an upgrade. Failed installation or local health checks trigger an automatic restore attempt. A failed release is skipped on subsequent automatic runs. Upgrades initiated from an older app, manual package uploads and power loss during installation are outside this protection.

<a id="screenshots"></a>

## 📸 LuCI interface

| Overview | Servers | Settings |
| :---: | :---: | :---: |
| [![Events and Telegram preview](docs/screenshots/overview-en.png)](docs/screenshots/overview-en.png) | [![Server checks](docs/screenshots/servers-en.png)](docs/screenshots/servers-en.png) | [![Notification settings](docs/screenshots/settings-en.png)](docs/screenshots/settings-en.png) |

**Overview** shows the active link, port speeds and the last 24 hours of events. During quiet periods the router keeps the latest six entries. Select a row with an arrow to read the message.

Select **Clear** next to **Event history**. By default, the router keeps the latest six events. To remove every entry, uncheck **Keep the latest 6 events** and select **Delete all**. Messages in Telegram and pending notifications stay intact.

In **Servers**, hover over a latency bar or tap it to see the Telegram response time. Hover over or tap a **Stability** rating to see the latest readings, including the minimum and maximum latency. A cross marks a missed response.

By default, WAN Pulse checks servers every **3 hours** and after each subscription refresh. Under **Servers → Automatic checks**, choose 1, 3, 6, 12 or 24 hours, then select **Save**. Choose **On subscription refresh** to turn off the timer. You can still run a manual check. Each successful check restarts the interval.

WAN Pulse keeps up to five scans of three probes each. A server must pass at least two of the latest three probes and confirm access to the chat. The bot tries selected servers with **High** stability first, then **Medium**. **Low** stability servers only fill remaining slots. Among those, three replies outrank two. Click **Latency** to sort the table without changing delivery order.

WAN Pulse adds twice the latency spread to the median and gives existing servers a 5% advantage. A medium-rated server can beat a high-rated one for a slot only if it has no missed replies in the saved history and its adjusted cost is more than 20% lower. Medium-rated servers with earlier misses come next.

<a id="help"></a>

## 🛠 Frequently asked questions

<details>
<summary><b>What does 100 Mbps on the WAN card mean?</b></summary>

This is the negotiated Ethernet speed. In **Settings → Interfaces and speed**, set the expected rate for each port you want to monitor. Speed alerts are off by default. With internet outage alerts enabled, the bot reports a lower speed after one minute and recovery after one minute at or above the threshold. Unplugging a cable does not count as a speed drop.

</details>

<details>
<summary><b>Why does the test work but failover alerts never arrive?</b></summary>

Under **Settings → Notifications**, enable **Internet outages**. For testing, select **Now**. Choose **WAN only** for a single provider, **With backup** for a permanent backup or **Auto** to start monitoring the backup after its first successful connection. By default, LAN2 corresponds to `wan2`. Edit the mapping under **Settings → Interfaces and speed**.

</details>

<details>
<summary><b>What if the test fails?</b></summary>

Send `/start` to the bot and check your private chat ID. Click **Check connection**, **Check Tachyon** or **Check VPN** in the header to test the selected route.

</details>

<details>
<summary><b>How do I change the language?</b></summary>

WAN Pulse follows the LuCI theme. Use the **RU** or **EN** button in the header to switch the interface language. **Settings → Notifications → Telegram notification language** controls new messages. Both choices are saved immediately.

</details>

<details>
<summary><b>Can the router tell if the power went out?</b></summary>

WAN Pulse checks for a clean shutdown and kernel crash records. An unexpected restart alone cannot distinguish a power failure from a forced reset.

</details>

<a id="remove"></a>

## 🗑️ Uninstall WAN Pulse

Connect to the router as `root` over SSH and choose one option. Both commands remove the optional VPN add-on first, then the main package.

**Keep settings for a future installation**

```sh
wan-telegram uninstall
```

Press `y` to confirm. The bot token, chat ID, saved servers and settings stay in `/etc/wan-telegram/`.

**Remove the packages and their settings**

```sh
wan-telegram uninstall --purge
```

Type `DELETE` and press Enter. Once package removal succeeds, WAN Pulse clears its settings, saved credentials, servers, journal and temporary files on this router. Network settings, unrelated files and existing backups stay in place. The bot token remains valid in Telegram, so other routers can keep using it.

Press Enter without typing anything to cancel. If WAN Pulse is busy or has queued messages, wait for delivery to finish and try again.

To uninstall through LuCI, remove `wan-telegram-vpn` if installed, then `luci-app-wan-telegram` under **System → Software**. This keeps your settings.

[Build guide](docs/DEVELOPMENT.md) · [Report a problem](https://github.com/AKFeed/luci-app-wan-telegram/issues) · [GPL-3.0](COPYING)
