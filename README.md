# Superior SteMPC

On-device, high-quality stem separation for the Akai MPC (tested on a Live III, MPC OS 3.11).

- `build.sh` fetches BSRoformer.cpp and ggml at fixed versions, applies `patches/`, and cross-compiles for the MPC.
- `patches/ggml.patch`: fp16 kernels for Cortex-A76 (`bsr_fast.h`), thread pinning, and the Vulkan (GPU) experiments.
- `patches/bsroformer.patch`: short crossfade between chunks.
- `tools/`: checkpoint to GGUF converter, q8 quantizer. `bench/`: timing and comparison tools.

Run on the MPC:

    BSR_FORCE_CPU=1 BSR_THREADS=4 BSR_PIN=4,5,6,7 BSR_XFADE=14336 taskset f0 \
      ./bs_roformer-cli model.gguf in.wav out.wav --chunk-size 176400 --overlap 1

Use fp16 models: the fast kernels don't cover q8. Model weights aren't included; check each model's licence.

## How it fits together

- `plugin/`: the screen, a silent VST2 instrument. It starts the service and shows its state.
- `service/`: `stemmerd`, a separate process that downloads the model, runs the engine and saves the stems.
- `script/`: a controller script that adds the stems to the project's sample pool.

`mise run ci` runs the checks; `mise run release` builds the zip. Releases are built and attested in GitHub Actions from a
tag, never on a laptop, and never include a model.

## Before a public release

The default model (BS-RoFormer SW) has no stated licence. The BS-RoFormer code is MIT, but that doesn't cover these
weights. Get permission or switch the default model first.

## Roadmap

1. Put the stems on a new track, with pads assigned.
2. Choose from several models, each with its licence shown. Candidates that should fit the current engine:
   - Mel-Band RoFormer for vocal and instrumental splits: often reported to give drier, cleaner vocals. Speed, licence and
     engine support to be tested per checkpoint.
   - A permissively licensed 4-stem BS-RoFormer, as a default for a public release.
3. Later, only if listening tests justify it, since each needs a second engine:
   - HTDemucs (`htdemucs_ft` 4 stems, `htdemucs_6s` 6 stems), alone or blended with RoFormer.
   - SCNet or MDX23C, for blends that catch missed transients.

   A blend adds the full run time of each extra model to every split.
