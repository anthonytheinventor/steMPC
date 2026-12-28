# Test on an MPC

Do this with the zip GitHub built, on an empty project, before every release. Tick what you saw, not what you expect.

**First use**
- [ ] The plugin is listed as steMPC and goes on a drum track as an insert effect; the track sounds the same with it on
- [ ] SPLIT sends you to the MODELS tab; the download shows progress and finishes; Cancel and restarting it carry on
- [ ] Before the second MPC restart the screen asks for one; afterwards that line is gone

**Splitting**
- [ ] The list follows the pool: add a sample in MPC, load another project. PREVIOUS and NEXT change pages, the picked sample is highlighted
- [ ] 6 stems: they are **in the sample pool** and the list, with the right names, and they play
- [ ] Pick a sample that is only in a saved project, one from Samples, and one from an expansion (asks to save the project first)
- [ ] PLAY and STOP PREVIEW: a sample before the split, each stem after it
- [ ] Stems from a split before the restart go in with ADD TO POOL after it
- [ ] 4 stems, vocal + music, and one "only" split
- [ ] A song with vocals and guitar
- [ ] Press SPLIT while the sequence plays: playback stops
- [ ] Cancel half way: nothing is left behind
- [ ] The progress and time left look right

**Living with MPC**
- [ ] Save the project with the plugin in it, load it again
- [ ] Remove the plugin during a split: MPC stays fine
- [ ] A one-minute sample: note the time and temperature
- [ ] Install over an existing version: the model is kept
- [ ] Uninstall: the plugin and its folder in `MPC Documents/Devices` are gone

Then add the version to `tested.json`.
