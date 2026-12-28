<h1 align="center">Superior SteMPC</h1>

<p align="center"><b>High-quality stem separation on the MPC itself. No computer needed.</b></p>

<p align="center"><b>Gen2 only</b>, made for the MPC Live III with MPC OS 3.11 · <a href="CHANGELOG.md">changelog</a></p>

> [!NOTE]
> Not released yet. See [docs/RELEASING.md](docs/RELEASING.md) for what is left.

## What it does

- Pick a WAV from any drive, choose a split, press **SPLIT**. The stems go into your project's sample pool.
- Six splits: **6 stems** (drums, bass, vocals, guitar, piano, other), **4 stems**, **vocal + music**, or **just the drums,
  bass or vocals**.
- The stems are also saved as 24-bit WAVs in a "Stems" folder beside the sample. Your sample is never changed.
- Silent stems are left out.
- See the progress and the time left, and cancel at any point.

A 15-second sample takes about 55 seconds on a Live III, a one-minute sample about 4 minutes. Every split takes the same time, however many stems you ask for.

## Good to know

- **Not for use while you play.** A split uses the MPC's four fast cores. Playback is stopped when a split starts.
- **350 MB download on first use.** The separation model isn't in the package. The plugin downloads it from Hugging Face when
  you press **DOWNLOAD THE MODEL**, and checks it before using it. The MPC needs an internet connection for that, once.
- Samples can be up to 6 minutes long and must be WAV files. Any sample rate works; the stems are 44.1 kHz.
- Nothing you split leaves the MPC.

## Install

You need a Gen2 MPC on **MPC OS 3.11**.

> [!CAUTION]
> This is unofficial software for your MPC. Back up first, and install it at your own risk.

1. On the MPC, open **Preferences > Enhancements**. Turn on **Enable Enhancements**, **External Plugin Support** and
   **Unverified Controller Scripts**. MPC saves its settings when it shuts down cleanly, so turn the MPC off with its power
   button and on again.
2. Unzip `Superior-SteMPC-<version>-mpc-aarch64.zip`. Copy the folder `portable/Pragmatic Idealist - VST - Superior SteMPC` into `VST2 Plugins`
   at the root of the MPC's internal drive, and restart the MPC. (With root SSH access, `sh install.sh` does the same.)
3. Add **Superior SteMPC** to a plugin track.
4. **Restart the MPC once more.** The plugin adds a small controller script the first time it opens, and MPC only loads scripts
   when it starts. Until then the screen says so, and stems are saved but not added to the pool.

## Use

1. **Pick a sample.** Tap a folder to open it, **UP** to go back.
2. **Choose the split.**
3. Press **SPLIT**. The stems appear in the sample pool as "<sample> Drums", "<sample> Bass" and so on.

## If something goes wrong

| The screen says | Do this |
|---|---|
| For the pool: allow Unverified Controller Scripts, restart MPC | Step 1 of Install, then restart the MPC |
| N stems saved, not in the pool | The split worked. Load the files from the sample's Stems folder |
| Stop playback first | Stop the sequence and press SPLIT again |
| Not enough free memory | Close other plugins or use a shorter sample |
| Download failed | Check the network and press the button again; it carries on where it stopped |

The service's log: `journalctl -u superior-stempc`.

## Uninstall

Remove it while the MPC is on and the plugin was used in the last few minutes, and the controller script goes with it within a
minute. Otherwise delete `MPC Documents/Devices/Superior SteMPC` too; left behind, it does nothing. The downloaded model is in the
plugin folder, under `models`.

## Roadmap

1. Put the stems on a new track, with pads assigned.
2. Choose from several models, each with its licence shown:
   - Mel-Band RoFormer for vocal and instrumental splits: often reported to give drier, cleaner vocals. Speed, licence and
     engine support still to be tested.
   - A permissively licensed 4-stem BS-RoFormer.
3. Only if listening tests justify it, since each needs a second engine and a blend adds each model's full run time:
   - HTDemucs (4 or 6 stems), alone or blended with RoFormer.
   - SCNet or MDX23C, for blends that catch missed transients.

Gen1 MPCs are not planned: they have a 32-bit CPU and 2 GB of memory.

## Contributing

Building, testing and how it works inside: [CONTRIBUTING.md](CONTRIBUTING.md) and [docs/how-it-works.md](docs/how-it-works.md).

## Credits and licences

Superior SteMPC's own code is [MIT](LICENSE). It builds on:

- [BSRoformer.cpp](https://github.com/chenmozhijin/BSRoformer.cpp) (MIT), the separation engine
- [ggml](https://github.com/ggml-org/ggml) (MIT), its maths library
- [BS-RoFormer](https://github.com/lucidrains/BS-RoFormer) (MIT), the model architecture's open implementation
- [Open MPC](https://github.com/open-mpc/mpc-vst-plugins), the plugin wrapper, screen builder and installer

**The model** (BS-RoFormer SW, 6 stems) is a separate download, not part of this project. Its publisher states no licence for the
weights, so check whether your use is allowed.

Not affiliated with or endorsed by Akai Professional or inMusic. MPC is their trademark.
