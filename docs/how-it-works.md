# How it works

```
 MPC app                                  outside MPC
┌──────────────────────────┐   commands   ┌──────────────────────┐        ┌─────────────────┐
│ plugin (screen, preview) │ ───────────► │ stemmerd (service)   │ ─────► │ bs_roformer-cli │
│                          │ ◄─────────── │ download, find files,│ ◄───── │ (the engine)    │
│                          │    state     │ mix, save            │  WAVs  └─────────────────┘
│ controller script (Lua)  │ ◄─────────── │                      │
│ adds to the sample pool  │ ───────────► │                      │
└──────────────────────────┘ job / answer └──────────────────────┘
```

**Plugin.** An insert effect that passes the track's audio through and mixes previews on top (the service decodes them to
`/run/stempc/preview.raw`). It starts the service as its own systemd unit when it isn't running, sends it short commands
(`/run/stempc/cmd.sock`) and shows what it reports (`/run/stempc/state`). A crash in the service or the engine
can't take MPC down.

**Service.** Exits by itself after 10 minutes without the plugin. It also exits when its program file was replaced (an update), so the
plugin starts the new one, and removes the controller script when the plugin folder is gone (an uninstall).

**Controller script.** Only MPC's Lua scripts can add a sample to the pool (`mpc.samples.AddSample`). MPC connects scripts to MIDI
ports only while it starts, so ours names no port. Twice a second it looks at `pool-job`, a small file next to itself. MPC gives unverified
scripts no file functions, so a job is a line of Lua for `loadfile`, and the script answers by printing, which ends up in the system log
where the service reads it. The service asks it four things: *are you there*, *list the pool*, *stop playback*, and *add these files*.

**Pool samples.** The script says when the project's samples change, and the service then asks for the list. MPC tells a sample's name and
length, not where its file is. When one is picked, the service looks for a WAV with that name and exactly that length: beside the last
stems, in each drive's `Samples` and `MPC Documents`, then in the rest of the drives except the big libraries (`Expansions` alone can hold
40,000 files). Stems go to `Samples/steMPC` on the sample's drive, not beside it: that may be a project's folder, which MPC manages.

**Progress.** The engine reports once per chunk. The time left comes from how long this run's chunks took on this MPC, so none is
shown before the first chunk is done.

**Engine.** BSRoformer.cpp on the four Cortex-A76 cores. `patches/ggml.patch` adds half-precision kernels for that CPU, which
only 16-bit float (`F16`) models use. Audio is processed in 4-second chunks with a 0.33 s crossfade, about 13.6 s per chunk.
The GPU was tried and was slower.

**Splits.** The model always makes six stems. Splits with fewer parts add stems together, so they take the same time.
When the stems would clip, all of them are turned down by the same amount, so they still add up to the original.

## Measured on an MPC Live III, MPC OS 3.11

| | |
|---|---|
| 15 s sample, 6 stems | 55 s |
| 1 minute sample, 6 stems | 3.9 min |
| Engine memory | about 750 MB for 15 s, 1 GB for 1 minute |
| Highest temperature | 81 °C, for both |
