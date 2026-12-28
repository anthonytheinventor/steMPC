# Changelog

All notable changes to steMPC. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and
versions follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html). The version lives in `VERSION`.

## [Unreleased]

## [0.1.0] - not released yet

### Added

- An insert effect with two tabs: SPLIT (pick, preview, split, cancel) and MODELS.
- Works on the project's sample pool: pick a sample, get its stems back there. Preview any of them.
- Percent done and time left, measured during the split.
- Splits: 6 stems, 4 stems, vocal and music, or just the drums, bass or vocals.
- 62 models in one list, and your own from a Hugging Face link. Each with its size, stems, license and web page. Switch, remove, and see
  the disk space they take.
- Finished stems are added to the project's sample pool, and saved in `Samples/steMPC`.
- ADD TO POOL for stems made before MPC was restarted.

### Known limits

- Gen2 only. WAV files up to 6 minutes. Playback stops while a split runs.
