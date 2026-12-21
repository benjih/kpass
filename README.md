# KPass

<p align="center">
  <img src="assets/KPass.png" alt="KPass" width="128">
</p>

A KDE desktop client for `.kdbx` (KeePass) password databases.

## Features

- Open and unlock `.kdbx` databases with a master password
- Browse entries by group with search (title and username)
- Copy username or password to clipboard with one click
- View full entry details (title, username, password, URL, notes)
- Show, copy, and store TOTP authenticator codes on entries (KeePassXC-compatible `otp` fields). Paste a Base32 secret or `otpauth://totp/...` URI when adding or editing an entry.
- Add entries and save the database
- Recent files list on the splash screen
- `kpass` command-line tool to inject secrets into env vars and config files at runtime (see below)
- Browser extension for Chrome-based browsers that fills logins from the running app (see below)

## Requirements

- Linux with KDE Plasma (Wayland or X11)
- [Devbox](https://www.jetpack.io/devbox) — provides Qt 6.9, Kirigami, and all build dependencies in an isolated environment
- [direnv](https://direnv.net/) — activates the devbox environment automatically on `cd` (see `.envrc`)

## Run

```bash
make run        # generates moc output if needed, then runs go run .
```

The app must be launched from the project root so `qml/Main.qml` resolves.

`QT_QUICK_BACKEND=software` is set by default so the app works without a full GLX stack. Set `QT_QUICK_BACKEND=basic` to try GPU rendering.

## Build

```bash
make build      # outputs ./kpass
```

## Flatpak

Requires `flatpak` and `flatpak-builder` installed via your system package manager (not devbox — they need system-level bwrap integration).

```bash
make flatpak          # install SDK/runtime, vendor Go deps, build, install
make flatpak-run      # launch com.benjih.KPass
make flatpak-rebuild  # clean build dir and do a full rebuild
```

Manifest: `flatpak/com.benjih.KPass.yaml` (KDE Platform 6.10).

## Command-line tool

`kpass` resolves `kpass://` references from a `.kdbx` database so secrets never have to sit on disk in plaintext. Commit a template with references, then inject the real values at runtime:

```bash
# .env.tpl — safe to commit
DATABASE_URL=postgres://{{ kpass://Work/Postgres/username }}:{{ kpass://Work/Postgres/password }}@db/app
STRIPE_KEY=kpass://Work/Stripe/API Key

export KPASS_DB=~/Passwords.kdbx                 # or pass --db
kpass run --env-file .env.tpl -- npm start       # resolve into the child's environment
kpass inject -i config.yml.tpl -o config.yml     # render {{ kpass://... }} placeholders (file mode 0600)
kpass inject -i deploy.tpl | ssh host 'cat > …'  # stdout by default
kpass read 'kpass://Work/Stripe/password'
```

References are `kpass://[group/...]/<entry title>/<field>`:

- **Groups:** optional. They can be given with or without the top-level group (e.g. `Root`). Leave them out to search the whole database.
- **Fields:** `title`, `username`, `password`, `url`, `notes`, `totp` (the current authenticator code), or any custom field name.
- **Ambiguous titles:** if a title matches more than one entry, the command fails. Add group segments, or use `kpass://uuid:<uuid>/<field>`. Write a `/` inside a title as `%2F`.
- **Recycle bin:** entries in the recycle bin are ignored.

`run` also resolves references in inherited environment variables. Values in `--env-file` can be a bare reference or contain `{{ }}` placeholders, and later files override earlier ones.

**Unlocking.** If KPass is running with your database unlocked, `kpass` gets secrets from the app, and KPass asks you to allow each request. All references in one template or env file are approved together in a single prompt. You can tick "Don't ask again" to stop the prompts until the database is closed. A denial is final: the CLI doesn't fall back to asking for your password.

If KPass isn't running or is locked, `kpass` opens the database itself (`--db` or `$KPASS_DB`) and asks for the master password on the terminal, not stdin, so templates can still be piped in. Use `--keyfile` or `$KPASS_KEYFILE` for key-file databases. To skip the app entirely, pass `--no-agent` or set `KPASS_NO_AGENT=1`.

The app listens on a Unix socket only you can access: `$XDG_RUNTIME_DIR/app/com.benjih.KPass/agent.sock` for the Flatpak, `$XDG_RUNTIME_DIR/kpass/agent.sock` otherwise.

**Installation.** The Flatpak bundles a static, Qt-free build and copies it to `~/.local/bin/kpass` each time KPass starts. It runs on the host, so `kpass run` launches your real toolchain rather than something inside the sandbox. KPass only overwrites that path if the file there is a kpass CLI it recognises from the binary's Go build info; anything else is left alone. You can turn installation off from **Command-line Tool** on the start screen, which also removes the binary. Uninstalling the Flatpak leaves `~/.local/bin/kpass` behind, so delete it by hand. Make sure `~/.local/bin` is on your `PATH`.

Outside the Flatpak, build the CLI with `make build-cli`, which outputs `./kpass-cli`.

## Browser extension

`extension/` contains a Manifest V3 extension for Chrome, Chromium, Brave, Edge and Vivaldi. When you focus a password field, a KPass button appears inside it. Click it to list the logins in KPass whose URL matches the site, then pick one. KPass asks you to approve filling it, and the extension then fills in the username and password.

To install it, open `chrome://extensions`, turn on **Developer mode**, click **Load unpacked**, and pick the `extension/` folder. Then start KPass once, so it can register the browser connection, and restart the browser.

How it works: extension → `kpass` native messaging host (`~/.local/bin/kpass`, launched by the browser) → agent socket → KPass app.

- **Setup:** the startup installer registers the host as `com.benjih.kpass` in each installed browser's `NativeMessagingHosts/` directory. Only this extension, whose ID `hlajjjhgeckmgkibmankepggbfkenoge` is fixed by the `key` in `extension/manifest.json`, may start it.
- **Site matching:** the page URL comes from the browser, never from the page. An entry matches its own host and its subdomains (`example.com` fills on `login.example.com`). An `https` entry never fills on an `http` page. Extra URLs stored in KeePassXC-style `KP2A_URL*` fields also count.
- **Approval:** KPass prompts before every fill. "Don't ask again" applies to that one site until the database is closed.
- **KPass not running or locked:** the extension offers to open it. That uses the `kpass://fill?host=` link, or raises the window if KPass is already running.
- **Unsupported browsers:** browsers installed as Snaps (including Ubuntu's default Chromium) or Flatpaks can't start native hosts on the host system, so the extension can't work in them.
- **Signing key:** the private key matching the extension's `key` is kept locally as `kpass-extension.pem` (gitignored). You only need it to pack a `.crx` that keeps the same ID.

## Architecture

KPass uses [miqt](https://github.com/mappu/miqt) to embed Qt 6 / QML in Go, and [gokeepasslib](https://github.com/tobischo/gokeepasslib) for `.kdbx` I/O. Because miqt cannot expose new `Q_INVOKABLE` methods from Go alone, a thin C++ `DatabaseManager` QObject (`internal/bridge/`) acts as the bridge between QML and Go via cgo.

```
internal/keepass/        KeePass open/save/traverse logic (Go)
internal/bridge/         C++ QObject + cgo exports for QML
qml/                     Qt Quick Controls / Kirigami UI
cmd/kpass-cli/           Command-line tool entry (pure Go, no Qt)
internal/cli/            kpass:// templates, env files, read/inject/run
internal/cliinstall/     Copies the CLI out of the Flatpak on launch
internal/agent/          Socket the app serves secrets on (CLI, browser)
extension/               Chrome extension (Manifest V3)
main.go                  Application entry
```

`internal/bridge/moc_databasemanager.cpp` is generated by Qt's `moc` tool and gitignored. It is regenerated automatically by `make run` and `make build` whenever `internal/bridge/databasemanager.h` changes.

## Development Notes

**Qt version pinning** — Devbox pins Kirigami, Breeze icons, and the Breeze QQC2 style to **6.18.0**, which pulls in Qt **6.9**. Do not add `qt6.full` or a separate Qt pin — mismatched Qt libraries will cause "incompatible Qt library" errors from KDE QML plugins.

After changing any Qt-related devbox packages, run:

```bash
go clean -cache && make build
```

User-visible strings use the `Tr` QML singleton (`Tr.i18n`) rather than KI18n.
