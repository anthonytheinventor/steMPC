# Releasing

Releases are built in GitHub Actions, never on a laptop, and attested: a signed statement that this repository's workflow, at
this commit, built these exact files.

## Before the first public release

- [ ] **The model's licence.** The publisher of the default model states none. Get permission, or make a clearly licensed model the
      default (`tools/models.py`, first in the list). Open MPC's reviewers send licence doubts to a maintainer.
- [ ] The catalogue's models without a licence, and the non-commercial ones: decide whether to keep offering them.
- [ ] [docs/device-test.md](device-test.md) on a Live III, with the GitHub-built zip.
- [ ] Make this repository public. The catalog needs it, and GitHub only attests builds of private repositories on Enterprise plans.
- [ ] A screenshot from the MPC in `docs/screenshots/`, and `screenshot` in the catalog entry, pinned to the release tag.

## Every release

1. Set `VERSION` and date the version's section in `CHANGELOG.md`. Take Open MPC's current tools: put the newest `main` commit of
   [open-mpc/mpc-vst-plugins](https://github.com/open-mpc/mpc-vst-plugins) in `tools/openmpc.sh`.
2. `mise run ci`, commit, push.
3. **Dry run:** `gh workflow run release.yml`. It builds the zip and keeps it with the run; it publishes and attests nothing.
4. Test that zip on an MPC ([device-test.md](device-test.md)) and add it to `tested.json`.
5. Tag it: `git tag v<VERSION> && git push origin v<VERSION>`. The workflow builds, attests and makes a **draft** release.
6. Download the draft's zip, check it with `gh attestation verify <zip> --repo jhirn/steMPC`, install it, then publish the draft.

## Open MPC's catalog and the Plugin Manager

Once the first release is public, open a pull request on open-mpc/mpc-vst-plugins that adds
[catalog/stempc.json](../catalog/stempc.json) as `catalog/plugins/stempc.json`. Later releases appear by themselves.

The automatic check lists "network", "runs programs" and "loads code at runtime". What to tell the reviewer:

- **Network:** the service downloads models from huggingface.co, only when the user presses the button: from a fixed list with pinned revisions and
  SHA-256, or from links the user wrote in a file, checked against the SHA-256 Hugging Face gives. Models are data, not programs.
  The plugin itself only uses a local socket.
- **Runs programs:** the plugin starts the service, and the service starts the engine.
- **Loads code at runtime:** part of ggml, the engine's library, for loading GPU backends. We build it with the CPU only and don't use it.
