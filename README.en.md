<p align="center">
  <img src="belgeler/gorsel/ikon.png" width="116" alt="Yaver icon">
</p>

<h1 align="center">Yaver</h1>

<p align="center">
  <b>Your Macs, in your pocket.</b><br>
  The screen, terminal and files of the Mac at home, at the office or in your bag,<br>
  on your phone and on your other Macs. No server in between.
</p>

<p align="center">
  <a href="README.md">Türkçe</a> · <b>English</b>
</p>

<p align="center">
  <a href="https://github.com/omerfruk/yaver/releases/latest"><img src="https://img.shields.io/github/v/release/omerfruk/yaver?style=flat-square&label=release&color=1870f0" alt="Latest release"></a>
  <img src="https://img.shields.io/badge/macOS-14%2B-1870f0?style=flat-square" alt="macOS 14 or later">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-1870f0?style=flat-square" alt="MIT license"></a>
</p>

<p align="center">
  <a href="#install"><b>Install</b></a> ·
  <a href="#what-it-does">What it does</a> ·
  <a href="#security">Security</a> ·
  <a href="#documentation">Documentation</a>
</p>

<p align="center">
  <img src="belgeler/gorsel/kapak.webp" alt="The Yaver window on a Mac, with the list of Macs open on a phone in front of it">
</p>

> **The app is in Turkish only for now.** Where you need a button or a page, this README gives its Turkish name with the
> English meaning next to it.

- **No Yaver app on your phone.** Scan a QR code and it opens in Safari. Add it to the Home Screen if you want it to feel like an app.
- **No Yaver account.** Connections are made only between your own devices, over your own [Tailscale](https://tailscale.com) network.
- **No data collection.** The only request Yaver makes on its own is a version check on GitHub, and you can turn that off.

<p align="center">
  <img src="belgeler/gorsel/tanitim.webp" width="800" alt="Approving Claude Code from the phone and typing on the Mac's screen">
</p>

## Install

**1.** Install [Tailscale](https://tailscale.com/download) on your Mac and your phone, and sign in to the same account on
both. On Tailscale's [admin page](https://login.tailscale.com/admin/dns), click **Enable HTTPS**.

**2.** Install Yaver:

```sh
brew install --cask omerfruk/yaver/yaver
```

**3.** Open Yaver, go to **Cihazlar** (Devices) and turn on the switch for this Mac. Click **Telefonda Aç…** (Open on
Phone) and point your phone's camera at the QR code. That's it.

<p align="center">
  <img src="belgeler/gorsel/kurulum.webp" alt="The Devices page on a Mac, with the QR code under the Open on Phone button">
</p>

<details>
<summary><b>I don't use Homebrew</b></summary>
<br>

1. Download `Yaver-….dmg` from the [latest release](https://github.com/omerfruk/yaver/releases/latest), open it and drag
   Yaver to Applications.
2. Open Yaver from Applications. The package is not notarized by Apple, so macOS blocks it the first time: go to
   **System Settings > Privacy & Security**, scroll to the bottom and click **Open Anyway** next to Yaver. You only do
   this once.

The Homebrew route removes this block for you by deleting the `com.apple.quarantine` flag from the downloaded app. The
file's checksum is verified before it is installed.

</details>

<details>
<summary><b>What will I see the first time?</b></summary>
<br>

- Yaver settles in the menu bar and opens its window on the **Kurulum** (Setup) page. If something is missing, the page
  says why it is needed, and the button next to it takes you to the right setting. The page updates by itself when you
  change something.
- If Tailscale wants an approval for this Mac, the panel says so. Click **Onay Sayfasını Aç** (Open Approval Page) and
  approve; remote access then turns on by itself. The first start can take half a minute.
- Install it on your other Macs the same way. They all show up in the list on your phone.

</details>

<details>
<summary><b>What do I need?</b></summary>
<br>

| What | Why |
|---|---|
| macOS 14 or later | The oldest version the app runs on |
| Tailscale on the Mac and the phone, same account | Your phone reaches the Mac only through your Tailscale network |
| HTTPS certificates turned on in Tailscale | Your phone connects to the Mac only over HTTPS |
| Screen Sharing turned on (optional) | Only for the screen feature |
| Remote Login turned on (optional) | Only for opening this Mac's terminal from another Mac; the terminal on your phone doesn't need it |
| tmux (optional) | To pick up where you left off in the terminal: `brew install tmux` |

- Once the HTTPS certificate is issued, your Mac's Tailscale name appears in a public certificate log.
- Remote access won't turn on for a Mac that belongs to a Tailscale tag instead of a person, because it has no clear owner.
- Yaver never changes these settings itself. It shows what is missing and takes you to the right place.

</details>

> Yaver is new. It is used daily on Apple silicon Macs and an iPhone. It has not been tested on macOS 14 or on Intel Macs yet.

## What it does

### Your Mac's screen, under your thumb

Tap, scroll, zoom, drag. The keyboard and the ⌘ ⌥ ⌃ keys are there too. Turn your phone sideways and the Mac's screen
fills it. The picture comes from macOS's own Screen Sharing.

<p align="center">
  <img src="belgeler/gorsel/ekran.webp" alt="A phone held sideways showing the Mac's screen and a toolbar">
</p>

### And the rest

<p align="center">
  <img src="belgeler/gorsel/telefon-terminal.webp" width="168" alt="Terminal on the phone with a row of extra keys">
  <img src="belgeler/gorsel/telefon-ajanlar.webp" width="168" alt="List of coding agents on the phone">
  <img src="belgeler/gorsel/telefon-oturumlar.webp" width="168" alt="Open terminals from all Macs on the phone">
  <img src="belgeler/gorsel/telefon-dosyalar.webp" width="168" alt="Files in the shared folder on the phone">
</p>

- **Terminal:** A real shell. With tmux, your work keeps running on the Mac even if the connection drops, and you pick up where you left off.
- **Agents:** Claude Code, Codex and the others in one list: which one is working, which one is waiting for you.
- **Sessions:** Which terminals you left open on which Mac, and what is running in them, all in one place.
- **Files and clipboard:** Files up to 2 GB between your phone and your Mac, and copied text with one tap.

### From Mac to Mac

Pick another Mac from the menu bar: its screen opens in macOS's Screen Sharing, its terminal in your own terminal app. If
your iPhone is nearby, its screen comes to your Mac too. You can see which devices are connected right now and disconnect
any of them with one click.

<p align="center">
  <img src="belgeler/gorsel/panel.webp" width="480" alt="The Yaver panel opened from the menu bar: devices, agents and sessions">
</p>

## Security

The terminal is a shell that runs on that Mac with your permissions, so the door is kept narrow:

- **Not open to the internet.** The service listens only on the Mac itself (`127.0.0.1`). The only way in from outside is
  your Tailscale network. Requests that come through Tailscale Funnel are refused.
- **Your account only.** A device that isn't on the same Tailscale account as the Mac's owner can't get in. There is no
  extra code or approval: every device signed in to that account can connect to your Mac.
- **Other sites can't act for you.** A request has to come from Yaver's own interface, served by one of your own devices.
- **Your Mac password doesn't stay on your phone.** If you choose to save it, it is kept only in your Mac's Keychain and
  is never logged.

Yaver has not had an independent security audit. What it trusts, what to do if you lose your phone and how to report a
vulnerability are in [GUVENLIK.md](GUVENLIK.md) (in Turkish).

## Documentation

The documentation is in Turkish for now:

- [Usage](belgeler/kullanim.md): every feature, settings, updating
- [Troubleshooting](belgeler/sorun-giderme.md): messages you may see and what to do, reporting a problem
- [Uninstalling](belgeler/kaldirma.md): removing Yaver and its data
- [Development](belgeler/gelistirme.md): building from source, tests, folders
- [Security](GUVENLIK.md): what it trusts and how to report a vulnerability

You can open an [issue](https://github.com/omerfruk/yaver/issues) in English. To build from source you need Xcode and Go;
clone the repository and run `make kur`.

## License

[MIT](LICENSE). The third-party libraries shipped with Yaver and their licenses are listed in
[UCUNCU-TARAF.md](UCUNCU-TARAF.md).

<sub>The pictures show Yaver's own screens; the device names, files, remote desktop and terminal contents are samples.
The program logos and device pictures belong to their owners; Yaver is not affiliated with those companies.</sub>
