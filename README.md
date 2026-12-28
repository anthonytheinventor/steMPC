<h1 align="center">steMPC</h1>

<p align="center"><i>pronounced STEM-P-C</i></p>

<p align="center"><b>An advanced stem splitter that runs on your MPC.</b><br>
Free and open source.</p>

<p align="center"><b>v0.2.0</b> · <a href="https://open-mpc.github.io/#p-stempc"><b>Get it on Open MPC</b></a> · <a href="CHANGELOG.md">changelog</a> · <a href="docs/manual.md">manual</a></p>

<p align="center"><b>Gen2 only</b>, tested on the MPC Live III with MPC OS 3.11</p>

<p align="center"><img src="docs/screenshots/split.png" width="760" alt="The SPLIT screen: the sample pool with a sample's stems listed under it, six stem buttons and SPLIT"></p>

steMPC takes a sample from your project and splits it into separate drums, bass, vocals, guitar, piano and everything else. The stems land in
your project's sample pool, ready to put on pads. It all happens on the MPC, so you don't need a computer.

I made it because I wanted better stems than the MPC makes on its own, and more than four of them. To my ears these are on par with Logic Pro and
far ahead of the MPC's own stems. It's faster, too: a 15-second sample took 31 seconds on my Live III, and the built-in stems took about 52.

I've only been able to test it on a Live III, so if you have another Gen2 MPC,
[let me know how it goes](https://github.com/jhirn/steMPC/issues).

## What you can do with it

Say you have a loop with a great bass line under a busy mix. Load it into your project, pick it in steMPC, turn off every stem except the bass and
press SPLIT. Half a minute or so later the bass is in your pool as its own sample. The original stays as it was.

If you only want a vocal, or everything except the vocal, there are models made just for that. A model is the part that does the
listening, and each one is trained for a different job. Others remove reverb, clean up noise or separate lead vocals from backing vocals. You
download them from inside the plugin, and if one doesn't sound right on a sample you can try another.

<p align="center"><img src="docs/screenshots/models.png" width="760" alt="The MODELS screen: each model with its size, stems, license, and a Get, Select or Selected button"></p>

You can listen to samples and stems without leaving the plugin. Turn on AUDITION and tap one. Stems are listed under the sample they came from, and you
can fold them away when the list gets long. While it's splitting you see how far along it is and how much time is left, and you can cancel.

<p align="center"><img src="docs/screenshots/splitting.png" width="760" alt="A split at 36%, with 11 seconds left and a cancel button"></p>

## Before you install it

Splitting uses all of the MPC's fast processor cores, so playback stops when it starts. It's meant for preparing samples, so don't use it in the middle of a set. Longer samples
take longer: one minute of audio took a little under two minutes.

The models are made by other people and downloaded from Hugging Face. Some are for non-commercial use only, and many don't state a license. The plugin
shows what each one says, so check it before you release music made with one.

## Installing it

You need a Gen2 MPC on **MPC OS 3.11**. So far it has only been tested on the Live III.

> [!CAUTION]
> This is unofficial software for your MPC. Back up first, and install it at your own risk.

1. On the MPC, open **Preferences > Enhancements**. Turn on **Enable Enhancements**, **External Plugin Support** and
   **Unverified Controller Scripts**. MPC saves its settings when it shuts down cleanly, so turn the MPC off with its power
   button and on again.
2. Download `steMPC-<version>-mpc-aarch64.zip` from the [latest release](https://github.com/jhirn/steMPC/releases/latest) and
   unzip it. Copy the folder `portable/jhirn - VST - steMPC` into `VST2 Plugins`
   at the root of the MPC's internal drive, and restart the MPC. (With root SSH access, `sh install.sh` does the same.)
3. Add **steMPC** as an insert effect on any track. The track's own sound passes through
   unchanged.
4. Open the **MODELS** tab, and tap **Get** beside a model. Start with BS-RoFormer SW, the 6-stem one. It's a 350 MB
   download.
5. **Restart the MPC one more time.** This connects steMPC to the sample pool. If you split something before that, nothing is
   lost: press **ADD TO POOL** after the restart.

## Using it

Load a sample into your project like you normally would and it shows up in steMPC's list. Tap it, choose the stems you want and press **SPLIT**. When it's done
the stems are in the list and in your sample pool.

If something doesn't work, or you want to know more about the models, the limits or how to uninstall it, see the [manual](docs/manual.md).

## What's next

- Pull a single instrument out of a sample, like a sax, a trumpet or a violin
- Split a drum track into kick, snare, toms, hi-hat and cymbals
- Put the stems on a new track with pads already assigned
- A 4-stem model with a clear license
- Move a stem to the top of the list and rename it, so you can keep splitting it

None of these have a date. The [roadmap](docs/roadmap.md) says how far along each one is. Gen1 isn't supported, but
[the notes for a port](docs/gen1.md) are there if you want to try it.

If you're curious how it works, read [how it works](docs/how-it-works.md). To build it or change it, start with [CONTRIBUTING](CONTRIBUTING.md).

## Credits and licenses

steMPC's own code is [MIT](LICENSE). It builds on:

- [BSRoformer.cpp](https://github.com/chenmozhijin/BSRoformer.cpp) (MIT), the separation engine
- [Lucide](https://lucide.dev) (ISC), most of the stem icons
- [ggml](https://github.com/ggml-org/ggml) (MIT), its math library
- [BS-RoFormer](https://github.com/lucidrains/BS-RoFormer) (MIT), the model architecture's open implementation
- [Open MPC](https://github.com/open-mpc/mpc-vst-plugins), the plugin wrapper, screen builder and installer

**The models** are separate downloads, not part of this project, each under its author's own terms. The MODELS tab shows what is stated.

Not affiliated with or endorsed by Hugging Face.

Not affiliated with or endorsed by Akai Professional or inMusic. MPC is their trademark.
