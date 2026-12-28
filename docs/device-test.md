# Test on an MPC

Do this with the zip GitHub built, on an empty project, before every release. Tick what you saw, not what you expect.

**First use**
- [ ] The plugin is listed as Superior SteMPC and opens with its own screen
- [ ] The screen asks for the model; the download shows progress and finishes; Cancel and restarting it carry on
- [ ] Before the second MPC restart the screen asks for one; afterwards that line is gone

**Splitting**
- [ ] Folders open, UP goes back, PREVIOUS and NEXT change pages, the picked sample is highlighted
- [ ] 6 stems: files are in the Stems folder and **in the sample pool**, with the right names, and they play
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
