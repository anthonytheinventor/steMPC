# Contributing

## Setup

You need [mise](https://mise.jdx.dev) and Docker. mise installs Go, Lua, Python and stylua. A checkout builds on macOS and Linux.

```sh
mise run ci        # lint and all tests, no MPC needed: what GitHub runs on every push
mise run release   # build everything and package dist/Superior-SteMPC-<version>-mpc-aarch64.zip
mise run preview   # draw the plugin's screen to tmp/page_*.png
```

The first `mise run release` also downloads a compiler and builds the engine, which takes a few minutes.

## Where things are

| Folder | What |
|---|---|
| `plugin/` | The screen: a silent VST2 instrument (`engine.c`), its layout and its style |
| `service/` | `stemmerd` (Go): downloads, runs the engine, writes the stems |
| `script/` | The controller script that adds stems to the sample pool |
| `patches/`, `build.sh`, `toolchain/` | The separation engine: pinned sources, our changes, the cross-compiler setup |
| `tests/` | The controller script against a stand-in for MPC |
| `bench/`, `tools/` | Timing and comparison tools; model converters |
| `catalog/` | Our entry for the Open MPC catalog, to be sent once a release is public |

How the parts work together: [docs/how-it-works.md](docs/how-it-works.md). Test on an MPC: [docs/device-test.md](docs/device-test.md).
Releases: [docs/RELEASING.md](docs/RELEASING.md).

## Rules that keep projects and MPCs safe

- Never reorder or remove entries in `plugin/params.json`, or change `uid` in `plugin/vst.json`: saved projects depend on them.
- The plugin runs inside MPC, so it does nothing slow there. Work belongs in the service.
- The controller script runs on MPC's screen thread: one short step per timer tick, and nothing while a popup is open.
- A new model needs its licence, size and SHA-256 in `service/models.go`.
