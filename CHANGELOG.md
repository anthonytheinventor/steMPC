# Changelog

All notable changes to steMPC. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and
versions follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html). The version lives in `VERSION`.

## [Unreleased]

### Added

- Gen1 (32-bit) MPCs, in a zip of their own (`-mpc-armv7.zip`): the 6-stem model, on a new engine written for their processor. A
  15-second sample takes about 2 min 35 s on an MPC One+.

### Changed

- The stems are saved one at a time, so a long sample needs less memory at the end.
- A split says before it starts when there isn't enough space for its working files.

## [0.1.2] - 2026-12-28

### Changed

- Splits take a little over half the time. On a Live III a 15-second sample has its stems ready in 31 seconds, down from about 55. The stems sound the same.
- A stem's name says which model made it, like `Night Drive Drums (BS-RoFormer SW)`. Stems from different models sit side by side.
- A sample isn't split twice with the same model. Stems you already have are added to the pool from their files, and only missing ones are made.

### Fixed

- Folding a sample away deselects a stem under it, so AUDITION no longer plays one you can't see.

## [0.1.1] - 2026-12-27

### Changed

- The manufacturer is now jhirn, so the plugin's folder is `jhirn - VST - steMPC`. The installer moves your models
  over. If you copied 0.1.0 by hand, move its `models` folder into the new one, then delete
  `Pragmatic Idealist - VST - steMPC`.
- The license is at the top level of the zip and of the plugin folder, as `LICENSE`.

## [0.1.0] - 2026-12-27

The first release. Tested on an MPC Live III with MPC OS 3.11 (build 20261129170449).

### Added

- An insert effect with two tabs: SPLIT (pick, preview, split, cancel) and MODELS.
- Works on the project's sample pool: pick a sample, get its stems back there. AUDITION plays them as you pick.
- Percent done and time left, measured during the split.
- Each stem can be switched on or off. Stems are listed under the sample they came
  from, and can be folded away.
- A list of models to choose from, each with its size, stems, license and web page. Get, select and remove
  them, and see the disk space they take.
- Both lists sort by a tap on a column's header.
- Finished stems are added to the project's sample pool, and saved in `Samples/steMPC`.
- ADD TO POOL for stems made before MPC was restarted.

### Known limits

- Gen2 only. WAV files up to 6 minutes. Playback stops while a split runs.
