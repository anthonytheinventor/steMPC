# Test on an MPC

Do this with the zip GitHub built, on an empty project, before every release. Tick what you saw, not what you expect.

**First use**
- [ ] The plugin is listed as steMPC and goes on a drum track as an insert effect; the track sounds the same with it on
- [ ] SPLIT sends you to the MODELS tab; the download shows progress and finishes; Cancel and restarting it carry on
- [ ] Before the second MPC restart the screen asks for one; afterwards that line is gone

**Models**
- [ ] The list shows the first four, everything else that is installed, and View more; the figures at the top are right
- [ ] A drag scrolls, a flick runs on, a tap opens the model's page, and BACK returns to the same place in the list
- [ ] Download a second model: it is used at once, and SPLIT offers its stems. SELECT switches back
- [ ] REMOVE asks first; KEEP keeps; removing frees the room shown, and the model in use falls back to another
- [ ] Add your own model makes its file; a link in it is looked up, downloaded and used; a Q8 link is refused with a reason

**Splitting**
- [ ] The list follows the pool: add a sample in MPC, load another project. It scrolls, the picked sample is highlighted
- [ ] 6 stems: they are **in the sample pool** and the list, with the right names, and they play
- [ ] Pick a sample that is only in a saved project, one from Samples, and one from an expansion (asks to save the project first)
- [ ] PLAY and STOP PREVIEW: a sample before the split, each stem after it
- [ ] Stems from a split before the restart go in with ADD TO POOL after it
- [ ] 4 stems, vocals + music, and one "only" split
- [ ] A song with vocals and guitar
- [ ] Press SPLIT while the sequence plays: playback stops
- [ ] Cancel half way: nothing is left behind
- [ ] The progress and time left look right

**Living with MPC**
- [ ] Save the project with the plugin in it, load it again
- [ ] Remove the plugin during a split: MPC stays fine
- [ ] A one-minute sample: note the time and temperature
- [ ] Install over an existing version: the models and the one in use are kept
- [ ] Uninstall: the plugin and its folder in `MPC Documents/Devices` are gone

Then add the version to `tested.json`.
