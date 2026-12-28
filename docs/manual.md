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

The **MODELS** tab lists the models with their size, number of stems and license. At the top it says which one is selected, how much
room your models take and how much is left. The one in use says **Selected** in green. Tap **Get** to download a model and **Select**
to split with it. Tap anywhere else on its row to see what it does, who made it and where it comes from, and to remove it.

| Model | Gives | Size | License |
|---|---|---|---|
| BS-RoFormer SW | drums, bass, vocals, guitar, piano, other | 350 MB | none stated |
| BS-RoFormer Vocals, by anvuew | vocals, music | 102 MB | GPL-3.0 |
| Mel-Band Kim, by Kimberley Jensen | vocals, music | 457 MB | MIT |
| De-Reverb, by anvuew | the dry sound, the reverb | 181 MB | GPL-3.0 |

Tap a column's header to sort by it, and again to reverse it. **View more** at the end of the list shows the rest. steMPC's
engine reads RoFormer models in the GGUF format. The 4-stem models I found on Hugging Face, and those for more than 6 instruments, are only
there as PyTorch files, which it can't read.

> [!IMPORTANT]
> The models are made by others and downloaded from Hugging Face, not from this project. Some are for non-commercial use only, and many state no
> license at all. Check that before you release music made with one.

## Limits

- WAV files up to 6 minutes, at any sample rate.
- One minute of audio took a little under 2 minutes with the 6-stem model on a Live III.
- Playback stops when a split starts.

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

Remove it while the MPC is on and the plugin was used in the last few minutes, and the controller script goes with it within a
minute. Otherwise delete `MPC Documents/Devices/steMPC` too; left behind, it does nothing. The downloaded models are in the
plugin folder, under `models`.

## Models being considered

1. A permissively licensed 4-stem BS-RoFormer.
2. Only if listening tests justify it, since each needs a second engine and a blend adds each model's full run time:
   - HTDemucs (4 or 6 stems), alone or blended with RoFormer.
   - SCNet or MDX23C, for blends that catch missed transients.
