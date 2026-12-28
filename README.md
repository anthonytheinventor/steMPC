<h1 align="center">steMPC</h1>

<p align="center"><b>Studio-grade stems. Made on your MPC. No computer, no cloud, no subscription.</b></p>

<p align="center">For the MPC Live III and other Gen2 MPCs on MPC OS 3.11 · <a href="CHANGELOG.md">changelog</a></p>

<p align="center"><img src="docs/screenshots/split.png" width="760" alt="The SPLIT screen: the project's sample pool on the left, six stem buttons and SPLIT on the right"></p>

## Why steMPC?

**The stems sound vastly better.** Better than the MPC's native separation, and better than the stem splitters in most desktop
software. steMPC runs open source models such as BS-RoFormer, the design that
[took first place](https://arxiv.org/abs/2309.02612) for music separation in the 2023 Sound Demixing Challenge, as well as other
freely available open source models.

**You get up to 6 stems, not 4.** Guitar and piano come out on their own instead of being buried in "other".

**You choose the model.** Native Stems gives you one. steMPC gives you 62 to experiment with. Try a few on the same
sample, switch whenever you like, and keep the one that sounds best to you.

| | Native Stems | steMPC |
|---|---|---|
| Stems | 4 | **up to 6**: drums, bass, vocals, guitar, piano, other |
| The same 15 s sample on an MPC Live III | about 52 s | about 55 s |
| Models to choose from | 1 | **62** |
| Hear the stems before you use them | | **yes, in the plugin** |

*Times are from one sample on one Live III. The sound quality is our verdict from listening.*

## What you get

- **Take only what you need.** Switch each stem on or off: drums, bass, vocals, guitar, piano, other.
- **Pick your model.** 62 to choose from: all-round stems, vocals, instrumentals, lead and backing vocals, de-reverb, denoise. Start
  with one of the first four, browse them all.
- **Works where you work.** Everything happens in your project's sample pool: pick a sample there, get its stems back there.
- **Listen first, listen after.** Preview a sample before you split it, and every stem when it's done.
- **Keeps things together.** Stems sit under the sample they came from. Fold them away, and sort by name or length.
- **Straight into the pool.** Stems arrive named "<sample> Drums", "<sample> Bass" and so on.
- **Always know where you are.** Percent done and time left, measured on your MPC as it works. Cancel whenever you like.
- **Yours to keep.** The stems are 24-bit WAVs, also kept in `Samples/steMPC` on the sample's drive. Your original is never changed.
- **Private.** Your samples never leave the MPC.

<p align="center"><img src="docs/screenshots/splitting.png" width="760" alt="A split at 36%, with 27 seconds left and a cancel button"></p>

## Install

You need a Gen2 MPC on **MPC OS 3.11**. So far it has only been tested on the Live III.

> [!CAUTION]
> This is unofficial software for your MPC. Back up first, and install it at your own risk.

1. On the MPC, open **Preferences > Enhancements**. Turn on **Enable Enhancements**, **External Plugin Support** and
   **Unverified Controller Scripts**. MPC saves its settings when it shuts down cleanly, so turn the MPC off with its power
   button and on again.
2. Download `steMPC-<version>-mpc-aarch64.zip` from the [latest release](https://github.com/jhirn/steMPC/releases/latest) and unzip it. Copy the folder `portable/Pragmatic Idealist - VST - steMPC` into `VST2 Plugins`
   at the root of the MPC's internal drive, and restart the MPC. (With root SSH access, `sh install.sh` does the same.)
3. Add **steMPC** as an insert effect on any track. A drum or keygroup track is a natural home. The track's own sound passes
   through unchanged.
4. Open the **MODELS** tab, and tap **Get** beside a model. The 6-stem one is 350 MB, once.
5. **Restart the MPC one more time.** This connects steMPC to the sample pool. If you split something before that, nothing is
   lost: press **ADD TO POOL** after the restart.

## Use

1. Load a sample into your project, the way you always do. It shows up in steMPC's list.
2. Pick it, switch on the stems you want, press **SPLIT**.
3. The stems appear in the pool, and in the list. With **AUDITION** on, tap one to hear it. Or go straight to your pads.

## Models

<p align="center"><img src="docs/screenshots/models.png" width="760" alt="The MODELS screen: each model with its size, number of stems and license"></p>

The **MODELS** tab lists the models with their size, number of stems and license. At the top it says which one is selected, how much
room your models take and how much is left. The one in use says **Selected** in
green. Tap **Get** to download a model and **Select** to split with it. Tap anywhere else on its row to see what it does, who made it and
where it comes from, and to remove it.

| Model | Gives | Size | License |
|---|---|---|---|
| BS-RoFormer SW | drums, bass, vocals, guitar, piano, other | 350 MB | none stated |
| BS-RoFormer Vocals, by anvuew | vocals, music | 102 MB | GPL-3.0 |
| Mel-Band Kim, by Kimberley Jensen | vocals, music | 457 MB | MIT |
| De-Reverb, by anvuew | the dry sound, the reverb | 181 MB | GPL-3.0 |

Tap a column's header to sort by it, and again to turn the order round. **View more** at the end of the list shows every model we found that steMPC's engine can run. Most models on Hugging Face are of
other kinds, and can't. That goes for the 4-stem ones and those with more than 6 stems we found too: they are only out there in a format the
engine doesn't read.

> [!IMPORTANT]
> The models are made by others and downloaded from Hugging Face, not from us. Some are for non-commercial use only, and many state no
> license at all. Check that before you release music made with one.

## Good to know

- **Not for use while you play.** A split uses the MPC's four fast cores, and stops playback when it starts.
- Longer samples take longer: one minute of audio took about 4 minutes on a Live III. Every split takes the same time, however
  many stems you ask for. The models we timed took about the same.
- WAV files up to 6 minutes, at any sample rate. Stems are 44.1 kHz. Silent stems are left out.
- AUDITION plays the first minute of a sample, through the track steMPC is on.

## If something goes wrong

| The screen says | Do this |
|---|---|
| Restart MPC once | Check **Unverified Controller Scripts** (step 1 of Install), then restart the MPC |
| N stems saved, not in the pool yet | The split worked. Press ADD TO POOL, after a restart if it asks for one |
| No file found for a sample | Save the project in MPC, then pick it again. steMPC finds a sample by its name, and doesn't search the big `Expansions` libraries |
| Stop playback first | Stop the sequence and press SPLIT again |
| Not enough free memory | Close other plugins or use a shorter sample |
| Download failed | Check the network and press DOWNLOAD again; it carries on where it stopped |
| This version is too compressed | Your link leads to a Q8, Q5 or Q4 file. Use the FP16 or BF16 one |

The service's log: `journalctl -u stempc`.

## Uninstall

Remove it while the MPC is on and the plugin was used in the last few minutes, and the controller script goes with it within a
minute. Otherwise delete `MPC Documents/Devices/steMPC` too; left behind, it does nothing. The downloaded models are in the
plugin folder, under `models`.

## Roadmap

1. Put the stems on a new track, with pads assigned.
2. A permissively licensed 4-stem BS-RoFormer.
3. Only if listening tests justify it, since each needs a second engine and a blend adds each model's full run time:
   - HTDemucs (4 or 6 stems), alone or blended with RoFormer.
   - SCNet or MDX23C, for blends that catch missed transients.

Gen1 MPCs are not planned: they have a 32-bit CPU and 2 GB of memory.

## Contributing

Building, testing and how it works inside: [CONTRIBUTING.md](CONTRIBUTING.md) and [docs/how-it-works.md](docs/how-it-works.md).

## Credits and licences

steMPC's own code is [MIT](LICENSE). It builds on:

- [BSRoformer.cpp](https://github.com/chenmozhijin/BSRoformer.cpp) (MIT), the separation engine
- [Lucide](https://lucide.dev) (ISC), most of the stem icons
- [ggml](https://github.com/ggml-org/ggml) (MIT), its maths library
- [BS-RoFormer](https://github.com/lucidrains/BS-RoFormer) (MIT), the model architecture's open implementation
- [Open MPC](https://github.com/open-mpc/mpc-vst-plugins), the plugin wrapper, screen builder and installer

**The models** are separate downloads, not part of this project, each under its author's own terms. The MODELS tab shows what is stated.

Not affiliated with or endorsed by Hugging Face.

Not affiliated with or endorsed by Akai Professional or inMusic. MPC is their trademark.
