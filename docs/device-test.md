# Test on an MPC

Do this with the zip GitHub built, on an empty project, before every release. Tick what you saw, not what you expect.

**First use**
- [ ] The plugin is listed as steMPC and goes on a drum track as an insert effect; the track sounds the same with it on
- [ ] SPLIT sends you to the MODELS tab; the download shows progress and finishes; Cancel and restarting it carry on
- [ ] Before the second MPC restart the screen asks for one; afterwards that line is gone

**Models**
- [ ] The list shows the first four, everything else that is installed, and View more; the figures at the top are right
- [ ] A drag scrolls, a flick runs on, a tap opens the model's page, and BACK returns to the same place in the list
- [ ] Get a second model from its row: percent shows there, and it doesn't take over. Select switches, and SPLIT offers its stems
- [ ] REMOVE asks first; KEEP keeps; removing frees the room shown, and the model in use falls back to another

**Splitting**
- [ ] The list follows the pool: add a sample in MPC, load another project. It scrolls, the picked sample is highlighted
- [ ] 6 stems: they are **in the sample pool** and the list, with the right names, and they play
- [ ] Pick a sample that is only in a saved project, one from Samples, and one from an expansion (asks to save the project first)
- [ ] AUDITION on: a tap picks and plays, a second tap stops; off: a tap only picks. It stays as it was after a restart
- [ ] Stems from a split before the restart go in with ADD TO POOL after it
- [ ] Only the stems that are switched on are made; the last one can't be switched off
- [ ] Stems show their picture in the list; other samples show none
- [ ] A song with vocals and guitar
- [ ] Press SPLIT while the sequence plays: playback stops
- [ ] Cancel half way: nothing is left behind
- [ ] The progress and time left look right

- [ ] Stems are under their sample; the arrow folds them; both lists sort by their headers, and stay so after a restart

**Living with MPC**
- [ ] Save the project with the plugin in it, load it again
- [ ] Remove the plugin during a split: MPC stays fine
- [ ] A one-minute sample: note the time and temperature
- [ ] Install over an existing version: the models and the one in use are kept
- [ ] Uninstall: the plugin and its folder in `MPC Documents/Devices` are gone

Then add the version to `tested.json`.
