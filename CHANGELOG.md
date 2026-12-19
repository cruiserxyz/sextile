# Changelog

Changes to Sextile, newest first. Each release records what changed, what to know before updating and which faults were known at the time.

For the limitations of the current release, see [Limits](docs/REFERENCE.md#limits) in the reference.

| Release | Date | Main change |
|---|---|---|
| 0.1.5 | 2026-12-18 | A rebuilt screen, sessions saved automatically and working copies of chart files |
| 0.1.4 | 2026-11-20 | Chart settings from Astrolog files, the Moon and single-letter commands |
| 0.1.3 | 2026-11-07 | Consistent treatment of all bodies |
| 0.1.2 | 2026-10-27 | Named sessions and a separate folder for chart files |
| 0.1.1 | 2026-10-25 | Fixes for a chart's own city and Save defaults |
| 0.1.0 | 2026-10-25 | First release |

From 0.1.5 onwards, a release has these parts, each left out when empty: Before updating, New, Changed, Fixed, Known faults and Technical changes. Earlier releases keep their original format.

## [0.1.5] - 2026-12-19

Sextile has a new screen, rebuilt around the chart under the cursor. Move between charts and planets to follow their positions, aspects and events in Details.

Sessions are saved automatically. Each chart you open has a working copy in the session, so you can change its title and place name without touching the original file.

Astrolog 8.00 still calculates the positions, aspects and events.

See [Update](https://github.com/cruiserxyz/sextile/blob/v0.1.5/docs/REFERENCE.md#update) for installation instructions, and Known faults below for seven cases that give no warning on screen.

### New

**Sessions**

- **Automatic saving.** Leave a session or quit Sextile and your work is kept, whether or not you have given the session a name.
- **Returning to a session.** The charts, panels, tabs and cursor return to their previous positions. A chart whose copy in the session is gone is set aside, and the Log reports it once.
- **One list of sessions.** Sessions from all your charts folders appear together, most recently used first.

Press `,` `e` or `Ctrl+E` to open the list. You can start a new session or choose **Save this session as…** to name an unnamed session.

| In Sessions | Action |
|---|---|
| `Enter` | Switch to the selected session. |
| `Ctrl+R` | Rename a session. |
| `Ctrl+D` | Delete a session after confirmation. The session moves to the trash. |

**Time and events**

- **Go to a moment.** Press `Ctrl+D` on the main screen, or `,` `d`, to enter a date and time for Now.
- **Follow the Moon day by day.** The Timeline groups the Moon's events under each date. Press `Enter` on a day to expand or collapse it.
- **Find Now on the Timeline.** The `»` mark identifies the event you moved Now to. Otherwise it marks the first event at or after Now.

**The Log**

- Press `,` `L` to open the Log. Each entry begins with its group name, followed by a description of what happened. Long messages wrap onto the next line so you can read them in full.

**Settings**

- **City and keyboard.** Choose the default city from a searchable list and set the key that opens commands.
- **Colours.** Choose the colour of the active panel's frame and the background of the cursor row.
- **From the terminal.** `sextile settings` prints the settings in effect. `sextile settings --defaults` prints a settings file containing the built-in values.
- **Credits.** The Credits tab now shows the version alongside the copyright.

### Changed

**Charts**

- **Working copies.** Opening a chart copies it into the session. Changes to the title or place name go into that copy. Sextile writes into the charts folder only when you save a new chart.
- **Changes made outside Sextile.** If the original chart's moment, place or name has changed, Sextile asks at the next start whether to use the newer version.
- **Comparisons.** The upper selected chart remains ① as you move the cursor. The other selected charts are read against it. With the cursor on ①, Aspects and the wheel show that chart alone until you press `]` to choose a comparison. Selecting a second chart from that position no longer opens the comparison automatically.
- **Removing a chart.** `Del` asks for confirmation if the chart has marked bodies, is selected for comparison or is the base of a comparison.
- **When a chart cannot be cast.** The previous results remain visible in faint text. Positions, Aspects and the Log indicate that the new calculation failed.
- **Astrolog switches in chart files.** Sextile prevents a chart file from instructing Astrolog to write a file. It also refuses files containing expression or picture switches.

**Details**

- **The Timeline comes first.** On Now, or on a chart selected together with Now, the first tab is the Timeline, named after the chart. Press `]` to go directly to the chart report in **Influence**.
- **Go to an event.** Press `Enter` on a Timeline event to move Now to the end of its minute. For a station where a planet turns retrograde, Now moves to the first second of the minute. Details stays open.
- **Colours.** Details shows Astrolog's colours, the same as Positions and Aspects. With colour off, it shows none.

**The wheel**

- Changing the date, chart or comparison redraws the wheel in the browser or image viewer. If the picture cannot open, the Log explains why.

**Keys and screen**

- **Positions.** The panel on `3` that lists where each planet stands is now called Positions. The bodies chooser and the setting "Bodies drawn" keep their names.
- **Command menu.** The menu that `,` opens at the foot is in a bright blue, its keys and words alike, so it stands out from the key bar it replaces.
- **Keys typed fast.** Sextile acts on keys one by one, in the order you press them, even when the screen takes longer to redraw.
- **Commands in popups.** Pressing `,` over a popup offers the commands available in that popup.
- **Keybindings.** Recently used commands no longer move to the top of the list.
- **House display.** The choice of how to display house positions has moved from the houses chooser to Settings.
- **Missing city.** If no city has been chosen, the chart panels explain why they are empty.
- **Plain characters.** `--accessible` now applies throughout the screen, with Astrolog's own names and numerical speeds in place of bars.
- **Terminal title.** The terminal window's title can no longer show the session's name.

**Messages**

- If Sextile cannot start, the terminal explains why in plain sentences.
- Sextile reports when Astrolog stops responding.

### Fixed

**Charts and files**

- **Renaming could change the zodiac.** In 0.1.4, when the title and zodiac shared a line in the file, renaming the chart saved it as tropical. Renaming now preserves the zodiac. The copy made before the rename retains the original.
- **Saving could lose the zodiac or house system.** Both are now preserved.
- **A chart saved on one evening of October 1582 was dated ten days early.** It is now saved with the right date.
- **Astrolog and Sextile could read the same chart file differently.** Sextile now refuses such a file and identifies the line responsible.
- **Unreadable chart files left old rows on screen.** Those rows are now removed.

**Sessions and the wheel**

- **Two windows could hold the same session.** A session can now be open in only one window at a time.
- **The wheel image remained after quitting.** Sextile now removes it when it exits.
- **An open browser tab could show an old wheel after a restart.** The tab now picks up the new picture.

**Events and aspects**

- **Duplicate events in October 1582.** Some transits and returns appeared twice. Each now appears once.
- **Missing events at the edge of ephemeris coverage.** A body could disappear from the entire month in which its data began or ended. It now appears in that month.
- **Returns for a body marked in only one chart.** A return is now listed only when both charts mark the body.
- **Gaps in transit searches.** A date without data for a body could exclude it from other dates as well. The omission is now confined to the affected date.
- **Orbs shown one minute short.** In four cases out of ten, an aspect's orb was shown one minute of arc too small. The displayed orb now agrees with Astrolog's printed value.
- **Aspects from the wrong chart.** In a comparison, a body's report could show the other chart's aspects. It now shows the aspects belonging to the chart under the cursor.

### Known faults

Seven faults can occur without a warning on screen. Each is listed with what you can do.

**Positions**

1. **Less precise positions outside the ephemeris files.** Before 1200, from 2400, or when a planet or Moon file is missing, Astrolog uses its built-in formulas, and Sextile does not say so. In one chart of 1990 the difference was under a second of arc for the Moon and Pluto; that one case sets no bound for other bodies or dates. *What you can do:* the Docker installation brings the files for 1200 to
   2400. Outside those years there is no check on screen.
2. **The retrograde mark at the Moon's Nodes can be wrong.** The mean Node has no mark. At the true Node the mark can show during direct motion or be missing during retrograde motion. The positions are right. *What you can do:* compare the Node's positions on two dates. The mean Node always moves backwards.

**What the screen shows**

3. **A ticked body can be missing from Positions.** When Astrolog has no data for the chart's date, such as Ceres in 45 BC, the body gets no row, and neither Positions nor the Log panel says so. *What you can do:* the bodies chooser (`,` `b`) marks such a body with `!`.
4. **A line in your own `astrolog.as` can replace every aspect shown.** A line requesting parallels or distances does this without a word. Only without Docker. *What you can do:* remove that line from your `astrolog.as`.
5. **Two fixed stars can swap places.** Sorting stars by name in your own `astrolog.as` can swap two stars whose short names are alike, such as Alnath and Alnair. Only without Docker. *What you can do:* remove the sort line from your `astrolog.as`.

**Files**

6. **Some changes to an original chart file go unnoticed.** A zodiac, house system or Node form changed in the file outside Sextile is not picked up; the session goes on with its earlier copy. Nothing is lost. *What you can do:* make these changes in Sextile: `,` `z` for the zodiac, `,` `u` for the houses and `,` `t` for the Nodes and Lilith.
7. **Yes can be taken before every changed chart is on screen.** When many chart files changed outside Sextile, Yes in the question can be accepted before the last of them is shown. *What you can do:* a larger terminal window shows them all. Each replaced version stays in the session's revisions; [Sessions](https://github.com/cruiserxyz/sextile/blob/v0.1.5/docs/REFERENCE.md#sessions) says how to restore one.

<details>
<summary>Technical changes</summary>

- The screen is rebuilt from the ground up, on one statechart that owns every state the screen can show. Sextile asks Astrolog one question at a time.
- Nothing in `pkg/` changed for Go importers.

</details>

## [0.1.4] - 2026-11-20

The main things in this update are charts as their files state them, the Moon, and one letter per command. A chart now shows the date, the clock and the zone of its file, to the second. Update from 0.1.3.

### New features

- A Moon tab beside the Timeline lists the Moon's aspects, sign changes and phases of the month. `p` and `P` step from phase to phase.
- In Bodies, the Moon shows `v/c` when the moment falls in a void of course.
- `,` `t` chooses a chart's Nodes and Lilith: the mean or true Node, and the mean, true or natural Lilith.
- A Status panel above the Chart shows your session and your charts folder. Its Details holds the credits and your saved sessions.
- `Enter` opens Details on every panel, in a small window too.
- In the chart list, `Space` ticks several charts, and `Enter` opens them all.
- `s` and `S` step one second.

### Extended and improved

- Every chart row shows the date, the clock to the second, the zone and the place, in one table.
- Selecting a second chart opens the comparison at once, in Aspects, Bodies and the wheel.
- Stepping in Details moves the list's cursor along. `Enter` on a Timeline or Moon row moves Now to its moment.
- `?` and `Ctrl+P` open Keybindings: every key and command, with a search.
- After `,`, the key bar lists the letters of the place you are in, a popup's own included.
- The key bar at the foot is in the terminal's blue, with keys written short, such as `<enter>`.
- Each line of the Log names its group, such as Chart or Session.
- `,` `y` in the Chart panel copies the selected charts, or all of them.
- A list's cursor shows only in the panel that has the focus.
- In a filter line, the first `Enter` closes the line, and the second acts on the row.
- Deleting a session asks first. Every question takes `Enter`, `y`, `n` and `Esc` the same way.
- The Timeline also marks a void of course that runs into the next month.
- The Aspects panel shows every aspect of Astrolog's own list.
- Old dates read right: local mean time before standard time, and the Julian calendar before 1582.
- Plainer words on screen, in the Log and in `--help`. The terminal's title comes back when Sextile ends.
- The README leads to a first chart. There is a cheat sheet to print, and the reference is ordered by task.

### Program changes

- Every command has one letter after `,`, and most also work with `Ctrl`. `,` `o` opens a chart, `,` `O` the sessions, `,` `l` the city and `,` `L` the Log.
- `,` `u` and `Ctrl+U` choose the houses. How houses are shown is part of the houses chooser.
- After `,`, Sextile waits for the letter as long as you like.
- In a charts folder that Sextile did not create, each new chart asks first, until you answer Always. A change to a chart asks too, and a dated copy keeps the old file.
- The next start opens the session you used last.
- A new session is the first row of the sessions list, and it saves the named session you leave.
- The Nodes and Lilith are the mean ones, unless you or a chart's file choose otherwise. `,` `t` chooses the true ones, and `,` `c` `d` or Keybindings keeps them as your default.
- A chart from a file shows the clock that its file states, and is cast to the second. Its angles and Moon can move by a few minutes of arc.
- A chart file's own zodiac and house system start the chart.
- `K` and `J` move a chart.
- `←` leaves Details.
- In the bodies chooser, the row "+ Restore the default bodies" brings them back.
- The panels are `1` Status, `2` Chart, `3` Bodies and `4` Aspects.

### Bug fixes

- A chart file from someone else can no longer make Astrolog write a file on your computer. Such a file does not open, and the Log says why.
- A rename changes the title and nothing else. In 0.1.3 it could delete the notes in a chart file. The dated copies hold the old file.
- No copy of a chart goes to a shared temporary folder.
- Your own Astrolog settings file no longer changes what Sextile shows.
- Every chart file in your folder is in the list, also one at sea or far from a town.
- A save keeps the second and the local clock of the place.
- A chart before 1200 opens. The bodies that Astrolog cannot place that early are left out.
- A chart that cannot be cast no longer empties the panels.
- A list that you wrote into the settings file by hand survives a save.
- The Timeline names a station of the Nodes the right way round.

### For Go importers

- In `pkg/aspect`, an `AspectKind` is a row of Astrolog's aspect list, with `Index`, `Name` and `Abbrev`, and no longer one of eleven constants. The constants, `AspectKind.Angle`, `KindForAngle` and `AllKinds` are gone.
- `RegistryAspect` holds its kind as `Kind`. `AspectRegistry` is the one list of aspects.

## [0.1.3] - 2026-11-07

The main things in this update are every body alike and results you can trust. Fortune, an asteroid, a fixed star or a cusp point now work the way the Sun does.

### New features

- `Space` in Bodies marks any object, such as Fortune or a fixed star. Marks limit Aspects, Details and the wheel.
- The Timeline searches every body you tick, on your chart and in transit. Ceres, Sedna and the cusps have rows.
- `Ctrl+P` opens Actions: every command with its key, in one list you can search.
- `,` `n` starts a new, unnamed session with your defaults.
- `sextile --moons` adds the planetary moons to the Docker image, about 240 MB.
- `Enter` on a Timeline row puts the Bodies cursor on its body.

### Extended and improved

- Details, Bodies and Aspects never show one chart's results under another's name. Stepping through time no longer flickers.
- The bodies chooser (`Ctrl+B`) shows exactly the bodies a chart is asked for, in seven groups with counts.
- On a pair tab such as `② in ①`, every aspect names the cursor chart's body first.
- The Log panel speaks only about your charts. Technical notes go to the log console.
- `,` `l` gives the keyboard to the Log panel. `,` `y` copies whatever has the keyboard.
- The key bar and the Keys popup use the same words for each key.
- An object with no short name, such as Fortune, shows its full name.
- `scripts/build-astrolog` keeps an `astrolog.as` that you changed.

### Program changes

- Going back to 0.1.2 refuses the session files of this version. The unnamed one is kept aside.
- `,` `l` focuses the Log panel. The log console is `,` `l` `l`.
- When Astrolog's list of objects cannot be read, Sextile does not start, and says why.
- The Chart report leaves fixed stars out, because Astrolog 8.00 miscounts them there.

### Bug fixes

- Starting in another charts folder no longer overwrites the session saved there.
- A body without its ephemeris file is no longer drawn at 0° Aries. The Log names the missing file.
- A chart that Astrolog cannot compute is refused, instead of showing wrong positions.
- With two or more charts, Fortune, Vertex and the fixed stars each keep their own degree and house.
- The choosers refresh Details, and Details keeps its report behind a popup.
- A held cursor key in Bodies stops when you release it.
- `Enter` in the Timeline's filter line goes to the row.
- A full key bar no longer hides a notice.
- `Space` selects nothing while only the floating chart is open.
- When Astrolog crashes, the Log says so.

### For Go importers

- In `pkg/aspect`, the `Body` enum and `ParseBody` are gone. Every reader takes an `Object` from a `Registry`.

## [0.1.2] - 2026-10-27

The main things in this update are a charts folder that holds only your charts, and named sessions.

### New features

- `,` `o` saves the open charts and their selection as a named session, and opens, renames or trashes the saved ones. `sextile -- --session NAME` starts in one.

### Extended and improved

- A chart saved with `Ctrl+S` opens at once.
- Every popup fits its content and keeps its size. Its notes show in one row at its foot.
- Every message is in short sentences.

### Program changes

- Your charts folder holds only your charts. Sextile's session, settings and backups moved to `~/.local/state`, `~/.config` and `~/.local/share`. The first start copies them over from 0.1.1.
- A session opens only in the charts folder it was made in.
- A second window starts empty.
- Opening a chart selects nothing. `Space` selects.
- `scripts/install` puts a `sextile` command into `~/.local/bin`.
- The first run proposes `~/.local/share/sextile/charts` as the charts folder.

## [0.1.1] - 2026-10-25

The main things in this update are two fixes. A saved chart reopens under its own city, and Save defaults leaves your open charts alone.

### Program changes

- 0.1.0 was cut but never tagged. Upgrading from 0.1.0 needs nothing else.

### Bug fixes

- A chart saved with `Ctrl+S` reopens under its own city, not under a district nearby, such as Mitte for Berlin.
- Save defaults (`,` `c` `d`) no longer changes the charts you have open.

## [0.1.0] - 2026-10-25

The main things in this first release are your chart files in the terminal, against the sky of any moment. Astrolog 8.00 computes every position, house and aspect, with the Swiss Ephemeris.

### New features

- `./sextile` builds a Docker image and starts Sextile. `./sextile doctor` says what is wrong. `scripts/install` fetches Sextile with one command.
- The image builds Astrolog 8.00 and the Swiss Ephemeris files from pinned and checked sources.
- Your charts are Astrolog chart files in a folder you own. `Ctrl+O` lists and filters them, and `Ctrl+R` renames one.
- `Ctrl+S` saves the floating chart as a new file. It never replaces a chart.
- The floating chart follows the clock. The step keys move it by a year down to a minute, and `n` returns to now.
- Bodies show sign, degree, house, speed and stations. Aspects are ranked by strength. `Ctrl+A` and `Ctrl+B` choose them.
- `Ctrl+H` chooses the house system and `Ctrl+Z` the zodiac, without touching the file.
- With two or more charts selected, the Aspects panel reads across them.
- Details shows the report on the body under the cursor, and a Timeline of the month's events.
- `Ctrl+X` draws the wheel in your browser, and it follows time.
- `Ctrl+L` picks a city. `,` `c` `d` keeps it as your default.
- Your charts and choices come back when you reopen.
- The key bar shows the keys that matter where you are. `?` opens Help.
- Sextile takes `--charts-dir`, `--accessible`, `--color` and `--version`.
- The log console lists the Astrolog commands behind the screen.

### Program changes

- There is no form for birth data. A chart for another moment is saved from the floating chart.
- Some bodies are not drawn: those outside their ephemeris range, the planetary moons and the planets' centres of body.
- `.sextile/` in the charts folder keeps the names and birth data of the charts last open. Sharing the folder shares them.
- One chart needs a terminal of at least 66x15.
- Names and places longer than 54 bytes are cut.
- Docker is the install. Linux and Windows through WSL are tested, macOS is not.
