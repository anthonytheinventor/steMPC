# steMPC manual

## TL;DR

- Pick a sample from the pool, choose stems, press SPLIT. The stems go into the pool and into `Samples/steMPC`.
- Turning stems off doesn't make a split faster. A shorter sample does.
- WAV files up to 6 minutes. Playback stops during a split.
- If stems don't show up in the pool, restart the MPC and press ADD TO POOL.

## Stems

- Stems are named after the sample and the model: "Night Drive Drums (BS-RoFormer SW)". A number is added only when a different sample has the same name.
- Splitting a sample again with the same model uses the stems you already have. If you turned on one more stem, only that one is saved. To make
  them all anew, delete the sample's folder in `Samples/steMPC`.
- They are 24-bit, 44.1 kHz WAV files. Copies stay in `Samples/steMPC` on the drive the sample is on. The original is never changed.
- Silent stems are left out, and the screen says which.
- Every split takes the same time, however many stems are on.
- AUDITION plays the first minute of a sample, through the track steMPC is on. Tap again to stop.

## Models

<p align="center"><img src="screenshots/models.png" width="760" alt="The MODELS screen: each model with its size, stems, license, and a Get, Select or Selected button"></p>

The **MODELS** tab lists the models with their size, number of stems and license. At the top it says which one is selected and how many
you have. The one in use says **Selected** in green. Tap **Get** to download a model and **Select**
to split with it. Tap anywhere else on its row to see what it does, who made it and where it comes from, and to remove it.

| Model | Group | Gives | Good for | Size | License |
|---|---|---|---|---|---|
| BS-RoFormer SW | Instruments | bass, drums, other, vocals, guitar, piano | Drums, bass, vocals, guitar, piano, other | 350 MB | none stated |
| ViperX 1053, by ViperX | Instruments | melody, rhythm | Drums and bass together, apart from the rest | 197 MB | none stated |
| BS-RoFormer Vocals, by anvuew | Vocals | vocals, music | Vocals and music, the smallest download | 102 MB | GPL-3.0 |
| Mel-Band Kim, by Kimberley Jensen | Vocals | vocals, music | Best published vocal score | 457 MB | MIT |
| BS Vocals, by Gabox | Vocals | vocals, music | Best published score for the music without vocals | 320 MB | none stated |
| Karaoke by Gabox | Vocals | lead, backing | Lead vocal apart from the backing vocals | 457 MB | none stated |
| Male-Female by aufr33 | Vocals | male, female | Splits a duet into its two voices | 264 MB | none stated |
| De-Reverb, by anvuew | Cleanup | dry, reverb | Takes reverb off | 181 MB | GPL-3.0 |
| De-Reverb-Echo V2, by Sucial | Cleanup | dry, echo | Takes reverb and echo off | 228 MB | non-commercial |
| Denoise, by aufr33 | Cleanup | clean, noise | Takes noise off | 457 MB | none stated |
| Crowd, by aufr33 & ViperX | Cleanup | crowd, music | Takes the audience off live recordings | 457 MB | none stated |

Tap a column's header to sort by it, and again to reverse it. The buttons under the list show all the models,
or only the ones for **Instruments**, **Vocals** or **Cleanup**. A line under each name says what it's good for. Where that mentions a score, it's the
one published with [python-audio-separator](https://github.com/nomadkaraoke/python-audio-separator), compared with the other models that have one.

**Download to**, at the top, says where new models go. Tap it to go through the internal storage and each drive that's attached. **Space used** is what
your models take there, and **Space free** is what's left on it. On a drive they are
in a folder called `steMPC Models`. Changing it doesn't move the models you have. steMPC looks on every attached drive, and a model's page says where it is. If you unplug
a drive, its models can't be used until it's back.

Earlier versions offered more vocal models that did nearly the same job. If you downloaded one of those, it stays in your list and keeps working until
you remove it.

steMPC's engine reads RoFormer models in the GGUF format. The 4-stem models I found on Hugging Face, and those for more than 6 instruments, are only
there as PyTorch files, which it can't read.

> [!IMPORTANT]
> The models are made by others and downloaded from Hugging Face, not from this project. Some are for non-commercial use only, and many state no
> license at all. Check that before you release music made with one.

## Limits

- WAV files up to 6 minutes, at any sample rate.
- One minute of audio took a little under 2 minutes with the 6-stem model on a Live III.
- Playback stops when a split starts.
- A stem can be split again, and its stems go under it in the list. Those can't be split any further.

## If something goes wrong

| The screen says | Do this |
|---|---|
| Restart MPC once | Check **Unverified Controller Scripts** (step 1 of [Installing it](../README.md#installing-it)), then restart the MPC |
| N stems saved, not in the pool yet | The split worked. Press ADD TO POOL, after a restart if it asks for one |
| No file found for a sample | Save the project in MPC, then pick it again. steMPC finds a sample by its name, and doesn't search the big `Expansions` libraries |
| Stop playback first | Stop the sequence and press TRY AGAIN |
| Not enough free memory | Close other plugins or use a shorter sample |
| Download failed | Check the network and tap **Try again** or **Resume**; it carries on where it stopped |

The service's log: `journalctl -u stempc`.

## Uninstall

Remove steMPC in the Plugin Manager. The downloaded models and the controller script go with it. Your stems stay, in `Samples/steMPC`.

Models on a drive that isn't plugged in at that moment can't be removed. Delete the `steMPC Models` folder on it yourself. An update keeps
your models and settings.

## What's next

The models and features being looked at are in the [roadmap](roadmap.md).
