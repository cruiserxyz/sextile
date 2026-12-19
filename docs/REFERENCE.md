# Sextile reference

This is the reference for Sextile 0.1.6. It covers the screen, the keyboard, chart files, calculations, settings and known limitations.

For a first walk through the program, start with [Your first chart](../README.md#your-first-chart) in the README. For a page to keep beside the keyboard, see the [cheat sheet](CHEATSHEET.md).

## I want to ...

**Work with charts**

- [Open a chart](#open-a-chart)
- [Save a moment as a chart](#save-a-moment)
- [Use existing Astrolog chart files](#use-your-own-chart-files)
- [Compare two charts](#compare-two-charts)
- [Draw the wheel](#the-wheel)
- [Remove a chart from the list and keep its file](#take-a-chart-off-the-list)

**Explore the sky**

- [Move through time](#move-through-time)
- [Go to a particular date and time](#go-to-a-moment)
- [Follow the Moon](#follow-the-moon)
- [Change the house system or zodiac](#houses-and-zodiac)
- [Choose the mean or true forms of the Nodes and Lilith](#the-nodes-and-lilith)
- [Choose which planets and aspects appear](#planets-and-aspects-on-screen)
- [Set the city](#the-city)

**Find a command or examine a result**

- [Find a key](#keys)
- [Run a command](#the-leader-key)
- [Inspect or copy an Astrolog calculation](#the-calculation-and-the-log)
- [Copy what is on screen](#copy-what-you-see)
- [Understand a message](#messages)
- [Check the known limitations](#limits)

**Manage settings, sessions and files**

- [Change a setting](#settings)
- [See where a session is kept](#sessions)
- [Find where Sextile keeps its files](#where-files-are)
- [Know when Sextile writes into the charts folder](#when-sextile-writes-into-your-charts-folder)
- [See what goes online](#what-goes-online)

**Install and update**

- [Install Sextile](#install-and-start)
- [Update Sextile](#update)
- [Run Sextile without Docker](#without-docker)

Already familiar with Astrolog's chart files, switches and `astrolog.as`? See [For Astrolog users](ASTROLOG.md).

## The screen

Sextile runs in a terminal, a text window where you work with the keyboard. The screen is divided into six panels.

Start in **Chart**. Move the cursor from one chart to another and follow the changes in **Positions**, **Aspects** and **Details**. Select two charts to see the aspects between them.

| Panel | What it shows |
|---|---|
| `1` Status | The current session and the folder where it is kept. |
| `2` Chart | One row for each open chart, including **Now**, the chart you can move through time. |
| `3` Positions | Each planet's sign, degree and house, together with a bar showing its speed. |
| `4` Aspects | Aspects in order of strength by Astrolog's measure, each marked applying or separating. |
| Details | A report, a timeline or further information about the item under the cursor. |
| Log | A record of Sextile's actions. |

Press `1`, `2`, `3` or `4` to go directly to the corresponding panel. `Enter` takes you into Details. Press `0` to see the next tab of Details.

**Reading the panels**

- **Status.** Its Details has two tabs. **Credits** gives Sextile's version, licence and the programs it builds on. **Session** gives the session name, its folder and your charts folder.
- **Chart.** Each row ends with a short code for the house system and zodiac. See [Frame codes](#frame-codes).
- **Positions.** At a planetary station, `S/R` or `S/D` replaces the speed bar.
- **Aspects.** With two charts selected, the list shows aspects between the charts.
- **Details.** With the cursor on Now, the first tab is the Timeline. It takes its name from the chart and lists the events of the month, with the Moon's events grouped under each day. The next tab, **Influence**, holds Astrolog's report.

The last line of the screen is the **key bar**. It shows the keys available where you are. A scroll mark at the right edge of a panel indicates that more rows are available.

**Working in a smaller window**

A wide window shows Details and the Log on the right. A narrower window shows two panels at a time, the panel with the cursor and its neighbour. The others fold down to their titles.

Press `Enter` to open Details below the current panel. Leave Details to return to the two-panel view. [Limits](#limits) gives the window sizes.

**Where the numbers come from**

[Astrolog](https://www.astrolog.org/) 8.00 by Walter D. Pullen calculates the positions, houses, aspects and events. The [register](../REGISTER.md) lists the few values Sextile works out itself. You can inspect the Astrolog commands behind the results in [the Log](#the-calculation-and-the-log).

## Keys

Three keys help you find your way around Sextile.

| Key | What it does |
|---|---|
| `?` | Lists the keys available where you are, together with every command. |
| `,` | Shows the commands available in the current panel or popup. |
| `Esc` | Goes back or closes a popup. |

A **popup** is a small window that opens over the main screen. It may contain a list, a form or a question.

The same key can have different meanings in different places. For example, `s` on the main screen moves the sky forward one second. Pressing `,` then `s` saves the moment as a chart.

The key bar shows which actions are available at the time.

### How keys are written

| Written | What you press |
|---|---|
| `p` | The P key on its own. |
| `P` | Hold Shift and press P. |
| `Ctrl+S` | Hold Ctrl and press S. |
| `,` `s` | Press the comma key, release it, then press S. |
| `↑` `↓` `←` `→` | The up, down, left and right arrow keys. |
| `PgUp` `PgDn` | Page Up and Page Down. |
| `Space` `Enter` `Esc` `Tab` `Delete` | The keys with these names. |

A plus sign means pressing keys together. In a command sequence, press the keys one after another.

On a Mac keyboard, `Ctrl` is the Control key, not the Command key. `Enter` is the Return key.

### Move on the screen

These keys work on the main screen.

**Go to a panel or change its view**

| Key | What it does |
|---|---|
| `1` `2` `3` `4` | Go to Status, Chart, Positions or Aspects, respectively. |
| `Tab` or `→` | Go to the next panel. |
| `Shift+Tab` or `←` | Go to the previous panel. |
| `Enter` | Enter [Details](#details). In a narrower window, open it below the current panel. |
| `0` | Show the next tab of Details. In a narrower window, open Details below the current panel first. |
| `[` `]` | Switch tabs. In a comparison, [choose the other chart](#compare-two-charts). |
| `Ctrl+PgUp` `Ctrl+PgDn` | Scroll Details up or down from any panel. |

**Move through rows**

| Key | What it does |
|---|---|
| `↑` `↓` | Move up or down one row. |
| `k` `j` | Move up or down one row, like the arrow keys. |
| `PgUp` `PgDn` | Move up or down one page. |
| `Home` `End` | Go to the first or last row. |
| `g` `G` | Go to the first or last row, like `Home` and `End`. |

**Select and arrange charts or planets**

| Key | What it does |
|---|---|
| `Space` | Select the chart or planet under the cursor. |
| `K` `J` | Move the chart up or down in the list. |
| `Shift+↑` `Shift+↓` | Move the chart up or down, like `K` and `J`. |
| `Delete` | Remove the chart from the list. Its file stays in place. |

In Chart, `Space` starts a [comparison](#compare-two-charts). In Positions, it lets you [show only some planets](#show-only-some-planets).

**Find help, go back or quit**

| Key | What it does |
|---|---|
| `?` | Open [Keybindings](#every-command-in-one-list), the searchable list of keys and commands. |
| `Esc` | Close a popup or go back. |
| `q` | Quit Sextile. In Details or the log console, close that view instead. |
| `Ctrl+C` | Quit Sextile from anywhere. |

### Move through time

The time keys move **Now**. A chart you opened or saved keeps its moment.

Use a lowercase letter to move forward. Hold `Shift` with the same letter to move back. Hold the key down to repeat the step.

| Step | Forward | Back |
|---|---|---|
| One year | `y` | `Y` |
| One month | `o` | `O` |
| One week | `w` | `W` |
| One day | `d` | `D` |
| One hour | `h` | `H` |
| One minute | `m` | `M` |
| One second | `s` | `S` |
| One Moon phase | `p` | `P` |

Press `n` to return to the present minute.

These keys work in every panel and in Details. For example, you can stay in Aspects and press `h` several times to follow an aspect from one hour to the next.

A step that would take Now before the year 4713 BC leaves it unchanged. The Log explains why.

See [Now follows the clock](#now-follows-the-clock) for the relationship between Now and the current time.

### Go to a moment

On the main screen, press `Ctrl+D` or `,` `d` to enter a date and time. The city of Now stays the same.

For example, type or paste `1987-03-14 16:30` and press `Enter`. Now moves to 14 March 1987 at 16:30 in that city.

Enter the date in year, month, day order and use the 24-hour clock. As you finish each part, the cursor moves to the next one.

| Key | What it does |
|---|---|
| `Tab` | Move to the next part of the date or time. |
| `↑` `↓` | Increase or decrease the current part by one. |
| `Backspace` | Clear the current part. |
| `Enter` | Move Now to the moment shown. |
| `Esc` | Close the popup without moving Now. |

The line beneath the date and time shows how the moment will appear in Chart. If the moment does not exist, the line explains why and `Enter` has no effect.

**Dates and times that need particular care**

| When entering | How Sextile reads it |
|---|---|
| A year BC | Begin with a minus sign. Year 0 is 1 BC, so `-0044` is 45 BC. The popup also shows the year in BC. |
| A date up to and including 4 October 1582 | Sextile uses the Julian calendar and says so in the popup. The next day is 15 October 1582. |
| A date such as 30 February | The date is invalid. The popup explains why. |
| A time skipped when the clocks went forward | The time does not exist. The popup explains why. |
| A time that occurred twice when summer time ended | Sextile takes the first occurrence. |

### The leader key

The comma key <kbd>,</kbd> starts a command. It is called the **leader key** because it comes before the command itself.

For example, to open a chart, press <kbd>,</kbd> and then <kbd>o</kbd>.

After the comma, the key bar shows the available command letters in bold, as many as fit on the screen. There is no time limit.

| After pressing `,` | What happens |
|---|---|
| A command letter | The command runs. |
| `?` | Keybindings opens with the full list of commands. |
| `Esc` | The command is cancelled. |
| An unlisted letter | The command list closes without running anything. |

In a popup, the comma offers that popup's own commands, such as renaming a chart in the chart list. Where there are no commands, the comma has no effect.

**Commands with a Ctrl shortcut**

For a lowercase command letter, you can also hold `Ctrl` and press the letter. For example, `Ctrl+O` and `,` `o` both open a chart.

The capital letter `L` after the comma has no Ctrl equivalent. Neither do the commands beginning with `,` `c`.

**Commands with a second letter**

Some commands take another step. To open Settings, press `,` `c` `s`.

The key bar first shows `c settings…`. After you press `c`, it shows `s settings`.

You can also find and run commands through [Keybindings](#every-command-in-one-list), opened with `?` or `Ctrl+P`.

**Choosing another leader key**

Choose a single key in the **Commands key** row of the settings popup. You can also set it in `settings.toml`, under `[keys]`.

```toml
[keys]
leader = ","
```

Replace the comma with your chosen key. If the key cannot start a command, Sextile refuses it and records the reason in the Log.

The examples throughout this reference use the default comma key.

### Commands

A command opens a popup or performs an action. The tables below give the main-screen shortcuts and a link to the corresponding instructions.

**Charts, sessions and time**

| Command | Leader | Ctrl | Where to read more |
|---|---|---|---|
| Open a chart | `,` `o` | `Ctrl+O` | [Open a chart](#open-a-chart) |
| Save Now as a chart | `,` `s` | `Ctrl+S` | [Save a moment](#save-a-moment) |
| Sessions | `,` `e` | `Ctrl+E` | [Sessions](#sessions) |
| Go to a moment | `,` `d` | `Ctrl+D` | [Go to a moment](#go-to-a-moment) |
| Choose the city | `,` `l` | `Ctrl+L` | [The city](#the-city) |

**Chart settings and the wheel**

| Command | Leader | Ctrl | Where to read more |
|---|---|---|---|
| Choose the houses | `,` `u` | `Ctrl+U` | [Houses and zodiac](#houses-and-zodiac) |
| Choose the zodiac | `,` `z` | `Ctrl+Z` | [Houses and zodiac](#houses-and-zodiac) |
| Choose the Nodes and Lilith | `,` `t` | `Ctrl+T` | [The Nodes and Lilith](#the-nodes-and-lilith) |
| Choose the planets | `,` `b` | `Ctrl+B` | [Planets and aspects on screen](#planets-and-aspects-on-screen) |
| Choose the aspects | `,` `a` | `Ctrl+A` | [Planets and aspects on screen](#planets-and-aspects-on-screen) |
| Draw the wheel | `,` `x` | `Ctrl+X` | [The wheel](#the-wheel) |

**Copying, commands and settings**

| Command | Leader | Ctrl | Where to read more |
|---|---|---|---|
| Copy | `,` `y` | `Ctrl+Y` | [Copy what you see](#copy-what-you-see) |
| The Log | `,` `L` | None | [The calculation and the Log](#the-calculation-and-the-log) |
| List every command | `,` `?` | `Ctrl+P` | [Every command in one list](#every-command-in-one-list) |
| Settings | `,` `c` `s` | None | [Settings](#settings) |
| Protect the charts folder, or not | None. Run from Keybindings. | None | [When Sextile writes into your charts folder](#when-sextile-writes-into-your-charts-folder) |

### Every command in one list

Press `?` to open **Keybindings**. You can also use `Ctrl+P` or `,` `?`.

Keybindings lets you find a command by name or by key and run it without memorising the shortcut.

| Section | Contents |
|---|---|
| Local | Keys available where the cursor is. |
| Global | Commands. |
| Navigation | Keys for moving through time and across the screen. |

**Find and run a command**

1. Type a few letters to narrow the list to matching rows.
2. To search the keys themselves, begin with `@`. For example, `@ctrl` finds rows with a Ctrl shortcut.
3. Move to the row you want and press `Enter` to run it.

If you have typed a search, `Esc` clears it. Press `Esc` again to close Keybindings. You can also close the list with `?`.

**Reading the list**

- A struck-through row is unavailable in the current context. With colour turned off, the row ends in `(n/a)`.
- A row ending in `…` opens a popup.
- Keybindings writes keys as `<ctrl+l>`, `<enter>` and `<up>`. This reference writes the same keys as `Ctrl+L`, `Enter` and `↑`.

### Lists and choosers

Most commands open a popup containing a list. A **chooser** is a list with a search line.

When the cursor is in a search line, letters become text. For example, `q`, `j` and `k` enter those letters. Use the arrow keys to move through the results.

**Choosing an item**

| Key | What it does |
|---|---|
| A letter | In a chooser, narrow the list to rows matching what you type. |
| `↑` `↓` | Move up or down one row. |
| `PgUp` `PgDn` | Move up or down one page. |
| `Home` `End` | Go to the first or last row. |
| `Enter` | Choose the row under the cursor. |
| `Space` | Mark or tick a row in a list that supports marks. |
| `Tab` | Move to the next field in a form, such as the rename form. |
| `Esc` | Close the popup. |

**Managing charts and sessions**

| Key | What it does |
|---|---|
| `Ctrl+R` | Rename the chart or session under the cursor. |
| `Ctrl+D` | In Sessions, ask for confirmation before deleting the session under the cursor. |

**Take care with `Ctrl+D`.** On the main screen it opens the date and time popup. In Sessions it starts the deletion of a session.

**Answering a question**

Some popups ask a question and offer a choice of buttons.

| Key | What it does |
|---|---|
| `←` `→` | Highlight the button to the left or right. |
| `Enter` | Choose the highlighted button. |
| `y` | Yes. |
| `n` | No. |
| `a` | Always, in the [question before saving a new chart](#when-sextile-writes-into-your-charts-folder). |
| `Esc` | No. |

### Details

Details lets you examine a chart, planet or aspect while keeping the main panels in view.

Press `Enter` on the main screen to move into Details. The time keys and commands remain available. You can also scroll Details from another panel with `Ctrl+PgUp` and `Ctrl+PgDn`.

**Read a report or explore the Timeline**

| Key | What it does |
|---|---|
| `↑` `↓` | Move one row in a list or scroll one line in a report. |
| `Enter` | On a Timeline event, move Now to its moment. On a day row, expand or collapse that day. |
| `Space` | Mark a row on the Timeline. |
| `/` | [Filter the rows](#filter-the-rows-of-details). |
| `[` `]` | Switch tabs. |

**Move between Details and the other panels**

| Key | What it does |
|---|---|
| `1` `2` `3` `4` | Go to Status, Chart, Positions or Aspects. In a narrower window, Details follows to that panel. |
| `Tab` | Go to the next panel. In a narrower window, Details follows. |
| `→` | No action. |
| `Esc`, `q` or `←` | Leave Details. |

**In a narrower window**

Details opens below the panel with the cursor. That panel shows the current row, one row above and one below. When you leave Details, it closes and the previous layout returns.

### The Log and the log console

The **Log** records what Sextile has done. The **log console** lists the Astrolog commands behind the calculations.

Press `,` `L` to enter the Log panel, then `l` to open the log console. In a narrow window there is no separate Log panel, so `,` `L` opens the log console directly.

**In the Log panel**

| Key | What it does |
|---|---|
| `↑` `↓` | Move up or down one line. |
| `Enter` | Copy the line under the cursor. |
| `,` `y` | Copy every line. |
| `l` | Open the log console. |
| `Esc` or `q` | Return to the main screen. |

Any other key first returns to the main screen and then performs its usual action there.

**In the log console**

| Key | What it does |
|---|---|
| `↑` `↓` | Move up or down one line. |
| `Enter` | Copy the complete Astrolog command under the cursor. |
| `,` `y` | Copy every command. |
| `Esc` or `q` | Close the log console. |

To examine a calculation independently, copy its command and run it with Astrolog 8.00.

[The calculation and the Log](#the-calculation-and-the-log) explains what the lines mean. [For Astrolog users](ASTROLOG.md#the-command-behind-every-number) walks through an example.

## Charts

Sextile works with two kinds of chart. **Now** is the sky at a moment and place you can change. A chart you open or save keeps its own moment and place.

Each saved chart is a plain text file in Astrolog's format. When you open one, Sextile makes a working copy in your session. Your original file stays in the charts folder.

Sextile writes into the charts folder only when you save a new chart. If the folder existed before Sextile, it asks permission first. See [When Sextile writes into your charts folder](#when-sextile-writes-into-your-charts-folder).

### Open a chart

1. Press `Ctrl+O` or `,` `o` to open the chart list.
2. Type a few letters to narrow the list.
3. Move to the chart you want and press `Enter`.

Each row gives the chart's name, place and date. The number in brackets after the name counts the full years from the chart's date to today.

**To open several charts at once**, press `Space` on each chart you want, then `Enter`. Ticked charts stay at the top of the list while you search for others.

Each chart opens on a separate row in the Chart panel. Opening a chart does not select it for comparison. To compare it with another chart, see [Compare two charts](#compare-two-charts).

### Save a moment

Saving a chart preserves the moment and city of Now. You can then move Now through time while the saved chart stays where it is.

1. Move Now to the moment you want to keep. [Enter a date and time](#go-to-a-moment), use the [time keys](#move-through-time) or press `Enter` on an event in [the Timeline](#the-timeline).
2. Check the city. Press `Ctrl+L` to change it if necessary.
3. Put the cursor on Now in the Chart panel.
4. Press `Ctrl+S` or `,` `s`. Type a title and press `Enter`.

The new chart opens immediately, with the cursor on its row.

**The chart file**

Sextile takes the filename from the title. For example, `Full Moon` becomes `full-moon.as`.

Letters from a to z are kept in lowercase, and digits are kept as they are. Other characters between them become a single `-`. A save never replaces an existing chart.

The file preserves the moment to the second, expressed in the local time of the city. For dates before the introduction of standard time, it uses local mean time.

In a charts folder that existed before Sextile, each save [asks permission until you choose Always](#when-sextile-writes-into-your-charts-folder).

### Use your own chart files

Copy your Astrolog chart files into the charts folder and press `Ctrl+O`.

Sextile recognises a chart by its contents. The filename and extension do not matter. Keep each chart in a separate file.

| What Sextile finds | What happens |
|---|---|
| An Astrolog chart file | The chart appears in the list. |
| A filename beginning with a dot | The file is left out of the list. |
| A file that is not a chart | Sextile reads only the first few bytes to identify it and leaves it alone. |
| A chart with no title | Sextile asks for a title when you open it. Type one and press `Enter`. The title goes into the session's copy. |
| A chart that cannot be opened | A red `!` appears beside it. Move the cursor to its row to see the reason. `Enter` has no effect. |

**Which settings come with a chart**

Sextile reads the moment, place, title, house system and zodiac. It also reads the chart's choices for the Nodes and Lilith.

A file's own selection of bodies, aspects and orbs is left out. The Log reports the omission once.

**Why some files do not open**

- An Astrolog file can contain instructions that do more than describe a chart. Sextile refuses files containing such instructions.
- Other kinds of chart, including heliocentric and harmonic charts, are not supported.
- A title or place name longer than 54 bytes cannot be read. An accented letter can take two bytes.

Your original files remain unchanged.

Sextile saves new charts as `name.as` files that Astrolog itself can open. [For Astrolog users](ASTROLOG.md#your-chart-files) shows an example and explains how Sextile handles the individual lines and switches.

### The clock and the place of a chart

Each row in the Chart panel shows the date, local time and time zone recorded in the chart file. Every clock includes seconds.

**Reading the time zone**

| On the chart row | Meaning |
|---|---|
| `+1` | One hour ahead of Greenwich. |
| `+5:30` | Five hours and thirty minutes ahead of Greenwich. |
| `-4` | Four hours behind Greenwich. |
| `+2 DT` | Two hours ahead of Greenwich, including the extra hour of daylight saving time. |
| `LMT` | Local mean time, based on the place itself. Used for dates before standard time. |

To find Universal Time, subtract the displayed offset from the local time. For example, 14:00 at `+2 DT` is 12:00 Universal Time. The daylight saving hour is already included.

Sextile avoids time zone abbreviations such as CET because the same letters can stand for different zones in different countries.

Astrolog's report in Details gives the underlying zone and daylight saving designation separately. For a summer date in Berlin, the report reads `DT Zone 1E` and the chart row reads `+2 DT`.

Some historical time zones include seconds. Astrolog writes the zone to the whole minute. The clock time in a saved file can consequently differ from the legal clock time by up to 59 seconds, while preserving the moment itself.

[Limits](#limits) describes the rare cases where the displayed offset is shortened.

**Reading the place**

The place name comes from the chart file. The coordinates determine where the chart was cast.

| In the chart file | On the chart row |
|---|---|
| A place name that agrees with a nearby city | The place name from the file. |
| A place name with no city of that name near the coordinates | The coordinates first, followed by the name in brackets, as in `3°12'W 55°57'N (Amsterdam)`. |
| Coordinates without a place name | The coordinates alone. |

Charts cast at sea or far from a town appear in the list like any other chart.

For a chart saved from Now, the coordinates come from the city chosen at the time of saving. For an existing chart, they come from its file.

You can change the name of the place in the [rename form](#rename-a-chart). The form displays the coordinates, but Sextile cannot change them.

The chart also opens with the house system and zodiac specified in its file. See [Houses and zodiac](#houses-and-zodiac).

### Take a chart off the list

In the Chart panel, move the cursor to the chart and press `Delete`.

The row disappears from the panel. The chart file stays in your charts folder, and you can open it again with `Ctrl+O`.

Now always remains in the Chart panel.

### Rename a chart

You can change a chart's title, the name of its place, or both.

1. Press `Ctrl+O` and move to the chart.
2. Press `Ctrl+R` to open the rename form.
3. Use `Tab` to move between the title and place name. The coordinates are shown for reference.
4. Edit the text and press `Enter`.

The change takes effect without a separate confirmation. It changes only the `-zi` line in the session's copy of the chart. The previous version stays in the session's revisions.

The original chart file in your charts folder remains unchanged. See [When Sextile writes into your charts folder](#when-sextile-writes-into-your-charts-folder).

## Time

### Now follows the clock

Now has two ways of moving through time. It can follow the clock, or it can stay at a moment you have chosen.

| On the chart row | What Now does |
|---|---|
| `~ Now` | Follows the clock, advancing automatically at the start of each minute. |
| `~` | Stays at the chosen moment until you move it again. |

Now starts at the present minute. A [time key](#move-through-time), a jump to a Moon phase with `p` or a jump to an event with `Enter` on the Timeline stops it at the new moment.

Press `n` to return to the present minute and resume following the clock.

The time keys always move Now, wherever the cursor is. You can examine a saved chart while the sky moves past it.

There is no undo for a change of time. If you want to return to a particular moment later, you can [save it as a chart](#save-a-moment).

For dates before your city adopted standard time, Now shows local mean time. Moving through October 1582 follows the change from the Julian to the Gregorian calendar.

### The Timeline

The Timeline lists the astrological events of the calendar month of Now. It is the first tab of Details when the cursor is in the Chart panel on Now, or on a chart selected together with Now.

The tab takes its name from the chart. The next tab, **Influence**, holds the chart report.

**Choose which events to see**

| Selection | What the Timeline includes |
|---|---|
| Now on its own | Events in the sky during the month. |
| Now together with other charts | The month's events, plus transits and returns for each selected chart. |

The Moon's events are grouped under a row for each day. Press `Enter` on a day to expand or collapse it.

**Find your place in the month**

The Timeline has two indicators. The cursor is the row you are reading. The `»` mark follows the moment of Now.

- `»` marks the event you moved Now to. Otherwise it marks the first event at or after Now.
- While Now follows the clock, `»` advances with it. The cursor stays where you left it.
- After a time step, `p` or `n`, the cursor moves to the event nearest the new moment of Now. It keeps its position on the screen.
- Opening or closing days above or below the cursor also keeps it on the same screen line, except near the beginning or end of the list.
- If you close a day while the cursor is on one of its Moon events, the cursor moves to the day row.

Use `PgUp` and `PgDn` to move a page at a time, or `Home` and `End` to reach the first and last rows.

**Go to an event**

Press `Enter` on an event to move Now to its minute. Details stays open.

The second within that minute is chosen according to the event.

| Event | Where Now lands |
|---|---|
| Most events | The last second of the event's minute, showing the sky just after the event. |
| A station where a planet turns retrograde (`S/R`) | The first second of the event's minute. |

The `»` mark stays on the event while Now remains there.

The other panels follow the event so you can examine it in the chart.

- **Chart** moves its cursor to the chart named on the event row.
- **Positions** moves its cursor to the planet involved.
- **For an aspect**, Aspects shows the aspect in bold, in Astrolog's colour for it. Positions shows the planet's name and degrees in the same colour.
- **For a station**, Positions shows `S/R` or `S/D` beside the planet.

These marks disappear when Now moves again.

**Mark events**

| Press `Space` on | What happens |
|---|---|
| An event | Mark the row or remove its mark. |
| An open day | Mark all the Moon's events for that day. |
| A closed day | Nothing changes. |

The first mark moves all rows one cell to the right to make room for the marks. Removing the last mark moves them back.

### Follow the Moon

Use the Moon phase keys to move from one quarter of the lunar cycle to the next.

| Key | What it does |
|---|---|
| `p` | Move Now to the next Moon phase. |
| `P` | Move Now to the previous Moon phase. |

The four phases are New Moon, first quarter, Full Moon and last quarter.

**The Moon on the Timeline**

Open a day on the Timeline to see the Moon's aspects, changes of sign and phases. With other charts selected, the list includes the Moon's contacts with each of them.

A Moon event carries Astrolog's void-of-course mark where one applies.

**The Moon in Positions**

The Moon's row tells you whether the chart's moment falls within a void-of-course period.

| Mark | Meaning |
|---|---|
| `v/c` | The Moon is void of course. |
| Faint `·` | The result is still being calculated. |
| Faint `?` | Astrolog's search failed. |

### Filter the rows of Details

You can search the Timeline and any report arranged as a single list.

Press `/` and type a few letters. Only rows containing the text remain. For example, type `ura` to find rows containing Uranus.

**Choose how closely the text must match**

Press `/` once, twice or three times before entering the search text.

| Keys | Match |
|---|---|
| `/` | The text occurs in the row. Uppercase and lowercase letters count alike. |
| `/` `/` | The letters occur in the same order, with other letters allowed between them. |
| `/` `/` `/` | The text matches exactly, including uppercase and lowercase letters. |

**Apply or change a filter**

| Key | What it does |
|---|---|
| `Enter` | Finish typing and keep the filter. The search line turns faint and the cursor returns to the list. |
| `Esc` while typing | Close the search line and restore the filter that was in effect when you opened it. |
| `Backspace` on an empty search line | Close the search line. |
| `Esc` in the list | Leave the filter in effect. |

While the search line is open, it accepts text. The list has no cursor row, and the arrow and page keys have no effect.

When you finish typing, the cursor returns to its previous row if that row still appears. Otherwise it moves to the next event after Now, or to the last row if there is no later event.

On the Timeline, press `Enter` again on an event to move Now to its moment. Details stays open.

If the search finds nothing, the list reads `no row matches`. In a report, lines below the list, such as the sum of powers, are hidden while the filter contains text.

**To clear a filter**, delete its text. A change to the time or place of Now also clears it.

## Compare two charts

A comparison lets you read the planets of one chart in the houses of another and examine the aspects between them.

For example, select a birth chart and Now to follow transits through the houses of the birth chart.

1. Move to the birth chart in the Chart panel and press `Space`.
2. Move to Now and press `Space` again.
3. Press `4` to examine the aspects between the two charts.
4. Use the [time keys](#move-through-time) to follow the changing sky.

Press `Space` on a selected chart to remove it from the comparison.

**Which chart is read against which?**

The order of the charts in the Chart panel determines their numbers. The upper selected chart is ①. The charts below it are read against it.

The chart you read against supplies the house system and zodiac of the comparison. Now is never the chart you read against.

A tab labelled `② in ①` means that you are reading chart ② against chart ①. With colour turned off, the same tab reads `2 in 1`.

**Choose the comparison**

The cursor and the selected tab determine what appears in Aspects and on the wheel.

| Cursor position | What appears |
|---|---|
| On the lower of two selected charts | The comparison opens. Aspects lists the contacts between the charts, and the wheel shows both. |
| On chart ① | Its own aspects and wheel appear first. Press `]` to choose a comparison. |
| On a saved chart selected only with Now | The saved chart's own tab appears. Now cannot supply the chart to read it against. |

Use `[` and `]` to move between tabs. A chart read against ① has a tab for its own aspects and a tab for the comparison.

**Read the comparison**

- **Aspects** names the planet of the chart being read first and the planet of the other chart second.
- **Positions** shows the position of each planet in every selected chart, side by side. The position belonging to the chart you are reading appears in brackets. The panel title names the pair.
- **Houses** appear twice on each row, once for the planet's own chart and once for its position in the other chart's houses. See [House display](#house-display).

**Compare more than two charts**

You can select up to six charts. On the row of ①, its own aspects come first, followed by a separate comparison tab for each of the other selected charts.

## The view

### Houses and zodiac

The house system and zodiac belong to the individual chart. You can change either while keeping the other charts as they are.

| Key | Choice |
|---|---|
| `Ctrl+U` | House system |
| `Ctrl+Z` | Zodiac |

The title of the chooser names the chart under the cursor.

Move to the choice you want and press `Enter` to apply it and close the chooser. Press `Esc` to close it without changing anything.

The choice affects that chart in the session. Its original file remains unchanged.

**Which settings does a chart open with?**

| Setting | If the chart file specifies it | If the chart file leaves it open |
|---|---|---|
| House system | The system in the file. | Your default, initially Whole Sign. |
| Zodiac | The zodiac, ayanamsa or individual offset in the file. | Your default, initially tropical. |

Choosing a house system or zodiac for a chart does not change the default for other charts. See [Settings](#settings) to keep a different default.

To change how house positions appear in Positions, open Settings with `,` `c` `s` and see [House display](#house-display).

**Comparing sidereal charts**

Astrolog defines its sidereal zodiacs as fixed offsets from Fagan-Bradley. Each chart is precessed to its own date. A sidereal comparison therefore differs from the tropical comparison by the precession between the two dates.

### Frame codes

At the end of each chart row, a short code identifies the house system and zodiac Astrolog used.

Most codes have four letters. Read the first two as the house system and the last two as the zodiac.

| Example | Meaning |
|---|---|
| `WhTr` | Whole Sign houses, tropical zodiac. |
| `Wh+2.5` | Whole Sign houses, sidereal zodiac at Fagan-Bradley plus 2.5°. |

A sidereal zodiac is identified by its ayanamsa. If a chart file specifies an offset that matches no named ayanamsa, the code gives the offset in degrees from Fagan-Bradley.

The following tables use Astrolog's own order.

**House systems**

| House code | House system |
|---|---|
| `Pl` | Placidus |
| `Ko` | Koch |
| `Eq` | Equal |
| `Ca` | Campanus |
| `Me` | Meridian |
| `Re` | Regiomontanus |
| `Po` | Porphyry |
| `Mo` | Morinus |
| `To` | Topocentric |
| `Al` | Alcabitius |
| `Ks` | Krusinski |
| `EM` | Equal (MC) |
| `PR` | Pullen (S.Ratio) |
| `PD` | Pullen (S.Delta) |
| `Wh` | Whole Sign |
| `Ve` | Vedic |
| `Sr` | Sripati |
| `Hz` | Horizon |
| `AP` | APC |
| `CP` | Carter P.Equat. |
| `Su` | Sunshine |
| `Sa` | Savard-A |

**Zodiacs**

| Zodiac code | Zodiac |
|---|---|
| `Tr` | Tropical |
| `Fa` | Fagan-Bradley |
| `La` | Lahiri |
| `De` | Deluce |
| `Ra` | Raman |
| `Us` | Usha-Shasi |
| `Kr` | Krishnamurti |
| `Dj` | Djwhal Khul |
| `Yu` | Yukteshwar |
| `Bh` | J.N. Bhasin |
| `Gc` | Galactic Center |

**Other marks**

Some charts use a setting outside the tables, or require Astrolog to use a different house system.

| Example | Meaning |
|---|---|
| `#23Tr` | A house system outside the table, identified by Astrolog's number. The houses chooser gives its name. |
| `3PlTr` | 3D houses, here with Placidus. |
| `Pl+2.5` | Placidus with a sidereal offset of 2.5° from Fagan-Bradley, in place of a named ayanamsa. |
| `Po*Tr` | Astrolog used Porphyry in place of the requested house system. The Log explains why. |

The code always identifies the system Astrolog actually used. For example, in the far north Astrolog cannot cast Placidus or Koch houses. It uses Porphyry instead. The code reads `Po*`, and the Log records which system was requested.

### House display

The house column in Positions can show a simple house number, the angularity of a house or its position within a group of houses.

Open Settings with `,` `c` `s`. Move to **Houses shown as** and press `Enter` to cycle through the four forms. The choice applies to every chart and is saved immediately.

**Angularity at a glance** — `angularity`, the default

The houses are grouped around the Ascendant, IC, Descendant and Midheaven.

```text
12 1 2 | 3 4 5 | 6 7 8 | 9 10 11
```

Within each group, the middle house is angular, the house to its left is cadent and the house to its right is succedent.

**True quadrants** — `quadrants`

The houses are grouped into the four quadrants, counted from the Ascendant.

```text
1 2 3 | 4 5 6 | 7 8 9 | 10 11 12
```

**Plain number** — `number`

The house number alone.

**Number + angularity** — `marked`

A letter after the house number identifies its angularity.

| Letter | Meaning | Example |
|---|---|---|
| `A` | Angular | `1A`, `4A` |
| `s` | Succedent | `2s` |
| `c` | Cadent | `3c` |

All four forms occupy the same 18 cells of the terminal, so changing the display keeps the Positions panel at the same width.

**Reading two houses in a comparison**

Each row gives the planet's house in its own chart first, in faint text. Its house in the chart it is being read against follows in bold.

The order stays the same in all four forms, so you can distinguish the two houses even with colour turned off.

**In the settings file**

Sextile stores the choice as `houses_shown_as` under `[chart]` in `settings.toml`. The accepted values are `angularity`, `quadrants`, `number` and `marked`. An unrecognised value is reported in the Log, and Sextile uses `angularity`.

### The Nodes and Lilith

Press `Ctrl+T` to choose the forms of the Moon's Nodes and Lilith for the chart under the cursor.

The chooser offers four combinations.

| Nodes | Lilith |
|---|---|
| Mean | Mean |
| True | True |
| Mean | Natural |
| True | Natural |

The `●` marks the combination currently shown. The right column identifies the combination supplied by the chart file with `from its file`, or the default with `your default`.

Move to a combination and press `Enter` to apply it and close the chooser. [Limits](#limits) explains why two other combinations are unavailable.

**What the three forms mean**

| Form | Astronomical basis |
|---|---|
| Mean | The Moon's average orbit. The Swiss Ephemeris uses the mean node and mean apogee. Mean Lilith is the common Black Moon Lilith. |
| True | The Moon's orbit at the chart's moment. The Swiss Ephemeris uses the true node and the osculating apogee. True Lilith can jump by up to 30°. |
| Natural | Available for Lilith only. The Swiss Ephemeris uses the interpolated apogee to address the jumps of True Lilith. |

**Which combination a chart uses**

Sextile takes the first available choice in this order.

1. Your choice for this chart in the current session.
2. The combination specified in the chart file.
3. Your default.
4. Mean Nodes and mean Lilith.

If the chart file contains several Node settings, their order matters. Sextile reads them in the order Astrolog does.

**Reading the result**

In Positions, a letter follows the names of the North Node, South Node and Lilith.

| Letter | Form |
|---|---|
| `m` | Mean |
| `t` | True |
| `n` | Natural |

The letter identifies the form Astrolog used for that row. Details gives the full name in its title, for example `North Node (true)`.

**In a comparison**

The chart you read against supplies the forms of the Nodes and Lilith for both charts in the comparison.

The following distinctions matter when the charts have different settings.

| Where | Which settings apply |
|---|---|
| The comparison | Both charts use the Node and Lilith forms of the chart being read against. |
| Houses | Each chart keeps its own house system. |
| Zodiac | While the comparison is shown, every chart, Details and the Timeline use the zodiac of the chart being read against, including any individual offset from its file. |
| Timeline | Each chart's events use its own forms of the Nodes and Lilith. |
| Sky events | The forms belonging to Now. |

The session keeps your choice. No chart file changes, and a chart saved from Now contains no Node line.

### Planets and aspects on screen

Choose which bodies and aspects to include in your work.

| Key | Opens |
|---|---|
| `Ctrl+B` | Planets and other bodies. |
| `Ctrl+A` | Aspects. |

In either chooser, press `Space` to tick a row or remove its tick. The screen changes immediately.

Both `Enter` and `Esc` close the chooser and keep your changes.

The aspect chooser offers all 24 aspects in Astrolog's list.

**Choosing bodies**

Sextile remembers the bodies you have ticked the next time it starts.

The first row, **+ Restore the default bodies**, restores the default selection.

Seven group rows let you select several bodies together.

| Group | | |
|---|---|---|
| Planets | Angles | Points |
| House cusps | Asteroids | Uranians |
| Other | | |

A group row shows how many of its bodies are ticked. Use it to change the selection for the group as a whole.

**When a body is unavailable**

A body that Astrolog cannot draw appears at the end of the list with a `!`. Move the cursor to its row to read Astrolog's own message on the last line.

See [Limits](#limits) for the available remedies and the coverage of the ephemeris files.

### Show only some planets

You can concentrate on a few planets without changing the full selection in the bodies chooser.

1. Go to Positions with `3`.
2. Move to a planet and press `Space`.
3. Repeat for any other planets you want to include.

The wheel, the aspects and the report of that chart now show only the selected planets. Positions keeps all its rows available so you can continue selecting.

With no planets selected, the full set of bodies enabled in the chooser appears again.

The two ways of choosing planets serve different purposes.

| Where you choose | What the choice does |
|---|---|
| `Ctrl+B` in the bodies chooser | Determines which bodies are available. An unticked body stays hidden. |
| `Space` on a planet in Positions | Restricts the wheel, aspects and chart report to the selected planets. |

In a comparison, this selection does not restrict the aspects between the two charts.

### The city

The city determines the place of Now. Each chart you open keeps its own place and uses the local time of that place.

**Choose a city**

1. Press `Ctrl+L` or `,` `l`.
2. Type the name of a city. To narrow the list to one country, add its two-letter country code after the name, for example `Paris FR`.
3. Move to the city you want and press `Enter`.

The city becomes the default immediately, for this session and future starts. Sextile saves its name, country and coordinates in your settings file.

Changing the city does not relocate any chart you have already opened.

**At the first start**

If no city has been set, Sextile opens Settings with the city chooser in front of it. The city associated with your time zone is already entered. Press `Enter` to accept it or type another name.

You can return to the same chooser through the **Default city** row in Settings.

## Sessions

A session keeps the charts you have open, their house systems and zodiacs, and the selection you have made for comparison.

Sextile keeps the session up to date as you work. When you quit and start again, your charts return and Now follows the clock from the present minute.

Your first session is called **scratch**. You can continue working in it or keep separate sessions for different studies and consultations.

The Status panel shows the name and folder of the current session. For scratch, the folder is `~/.local/share/sextile/sessions/s_scratch/`. See [Where files are](#where-files-are) for its contents.

**Open, name or switch sessions**

Press `,` `e` or `Ctrl+E` to open Sessions.

The list shows your sessions, the charts in each and when you last left it. The most recently left session comes first. The session open in the current window carries the mark `(this window)`.

| To do this | In Sessions |
|---|---|
| Start a new session | Choose the first row. The new session starts without a name. |
| Give the current session a name | Choose **Save this session as…** while the session is unnamed. |
| Open an existing session | Move to its row and press `Enter`. |
| Name or rename a session | Move to its row and press `Ctrl+R`. |
| Delete a session | Move to its row and press `Ctrl+D`. Confirm the deletion. |

Switching sessions preserves the one you leave and restores the one you open.

Deleting a session moves it to the `.trash` folder beside the sessions. You cannot delete scratch or the session currently open in your window.

A session open in another window cannot be opened, renamed or deleted here. Sextile explains why and leaves your current window as it was.

**Choose the session at startup**

Normally, Sextile opens the session you last worked in. To start in a particular session, replace `NAME` with its name in the following command.

```bash
sextile -- --session NAME
```

If no session has that name, Sextile tells you and starts as usual.

If the last session is gone or already open in another window, Sextile starts a new session and explains why.

**How a session keeps your charts**

When you open a chart, Sextile copies it from your charts folder into the session's folder. The chart on screen is the working copy.

This allows you to keep changes within a session while preserving the original chart file.

| What happens | What Sextile does |
|---|---|
| You rename a chart or change its place name | Changes the session's copy and keeps the previous version in the session. |
| The original file changes in its moment, place or name | At the next start, asks whether to take the new version. **No** is selected initially. |
| The session's copy differs from the original in its moment, place or name | Shows `≠` after the chart title, regardless of which copy changed. |
| You accept a newer version of the original | Keeps the version it replaces in the session's `.revisions` folder. |

The `≠` mark tells you that the two versions differ. It does not tell you which one changed.

**Remove a chart from the session**

Press `Del` in the Chart panel to remove a chart from the list.

If you have marked bodies in the chart, selected it for comparison or made it the base of a comparison, Sextile asks first. **No** is selected initially. A chart with none of these choices in effect leaves the list immediately.

What happens to the working copy depends on whether it is still needed.

- If you never changed the copy and the charts folder still contains the same file, Sextile moves the copy to the session's `.trash` folder.
- Otherwise, the copy stays in the session. Opening the chart again brings back that copy.

In either case, the original chart file stays in your charts folder.

**An earlier version of a chart.**

Earlier versions are kept read-only in the session's `.revisions` folder.

Close Sextile before restoring a version. The commands below use the scratch session. For another session, use the folder shown in Status.

The first two commands open the session's folder and list the revisions with the charts they belong to. The last one copies a version back: replace `<id>` with its identifier and `<of>` with the chart filename shown in the list, angle brackets included.

```
cd ~/.local/share/sextile/sessions/s_scratch
grep -A1 'id: ' index
cp .revisions/<id> <of>
```

This replaces the current working copy in the session with the earlier version. The copy it replaces is not kept, so restore only a version you want in its place. The original in your charts folder remains unchanged.

**A chart in the session's trash.**

Close Sextile first. The following commands again use scratch as the example.

The first two commands list the charts in the session's trash and the files they came from. The third copies one into your charts folder and the last shows the recovered file. Replace `<id>` with the identifier from the list and `<new file>` with a path in your charts folder that does not yet exist.

```
cd ~/.local/share/sextile/sessions/s_scratch
grep -A4 'id: t_' index
cp .trash/<id> <new file>
ls -l <new file>
```

**Working in more than one window**

Each session can be open in only one window at a time. What a second window does depends on the session it would open.

| The session it would open | What the second window does |
|---|---|
| Scratch, open in another window | It does not start. It explains why in the terminal and changes nothing. Close the first window, then start again. |
| Any other session, open in another window | It starts a new session and explains why. |

Separate sessions can share a charts folder. There are additional rules for [saving charts from more than one window](#when-sextile-writes-into-your-charts-folder).

**Do not share a sessions folder between computers.** The session lock keeps windows on the same computer apart. It cannot coordinate two computers using separate copies of a synchronised folder.

**When a session cannot be opened**

If the last session was a session other than scratch and cannot be opened, Sextile starts a new one and explains why.

If scratch cannot be opened, or a new session cannot be created, Sextile prints `Sextile can't start:` in the terminal and names the folder involved. When nothing in the session has been touched, the message also confirms that the session was not changed.

Possible causes include the following.

- Another window holds the session.
- The session cannot be read in full, or an unfinished change cannot be resolved.
- The folder is on a network drive, or the disk cannot lock files or save a folder safely.
- The sessions folder lies inside the charts folder, or the charts folder lies inside the sessions folder.
- A file or link obstructs a required path.

<a id="protect-the-charts-folder"></a>

## When Sextile writes into your charts folder

Sextile writes into your charts folder only when you save a new chart. It never renames, changes or removes an existing chart file there.

The distinction between the charts folder and the session matters when you work with an existing chart.

| Action | In your charts folder | In the session |
|---|---|---|
| Open a chart | Read the original. | Make a working copy. |
| Change a title or place name | Leave the original unchanged. | Change the working copy and keep the previous version. |
| Change houses or zodiac | Leave the original unchanged. | Keep the new choices. |
| Remove a chart from the panel | Leave the original unchanged. | Keep the copy or move it to the session's trash. |
| Save Now as a new chart | Add a new chart file. | Open the new chart. |

Changes to a working copy require no permission to write into the charts folder.

**Permission to save a new chart**

If your charts folder existed before Sextile, the first save asks for permission. **No** is selected initially.

| Answer | Key | What happens |
|---|---|---|
| Yes | `y` | Save this chart. Ask again for the next new chart. |
| Always | `a` | Save this chart and allow future new charts in this folder without asking. |
| No | `n` or `Esc` | Return to the title without writing a file. |

In a folder created by Sextile, new charts can be saved without this question.

You can change the protection later.

- Open Keybindings with `?` and choose **Protect the charts folder, or not** to prevent writes or return to asking for permission.
- Start Sextile with `sextile --originals WORD` to set and remember the write policy. [Settings](#settings) lists the accepted words.

**A record of writes**

Each charts folder has a journal. Sextile adds a line for each write or failed attempt.

| Recorded | Meaning |
|---|---|
| Time | When the write was attempted, in UTC. |
| Action | `add` for a new file, `failed` for a write that did not take place. |
| Filename | The chart file involved. |
| SHA-256 before and after | The file's fingerprints before and after the operation. |

[Where files are](#where-files-are) gives the locations of the journal and the session copies.

**Saving from more than one window**

Several Sextile windows can read the same charts folder. Only one can write into it at a time.

The first window to write keeps the right to write until it quits. If you try to save from another window, Sextile explains why the save cannot proceed and writes nothing.

Once the first window quits, the next window to write takes its place.

## The calculation and the Log

Astrolog 8.00 by Walter D. Pullen calculates the positions, aspects and events shown in Sextile. The [register](../REGISTER.md) identifies the few values Sextile works out itself.

You can inspect the Astrolog commands behind a chart, copy them and run them independently.

Sextile keeps two views of this information.

| View | What it contains |
|---|---|
| **Log** | A record of your actions, changes to charts and settings, and messages about the work you requested. |
| **Log console** | The commands Sextile sent to Astrolog, together with messages about those calls. |

**Inspect a calculation**

1. Press `,` `L` or choose Log in Keybindings.
2. In the Log panel, press `l` to open the log console.
3. Move to the command you want to examine.
4. Press `Enter` to copy the complete command.

In a narrow terminal window, `,` `L` opens the log console directly.

The console displays each command from the part that identifies the chart, omitting the beginning shared by the commands. A line ending in `…` continues beyond the available width. In both cases, `Enter` copies the whole command.

A command on which Astrolog failed carries a red `!`. The mark remains visible with colour turned off.

**Run a calculation in Astrolog**

What you need depends on whether the command describes one chart or a comparison.

| Command | What it contains | What you need to supply |
|---|---|---|
| One chart | The moment, place, title, houses and zodiac as Astrolog switches. | No separate chart file. |
| A comparison | References to temporary copies of the chart files made for that call. | Replace the temporary paths with your own chart files. The temporary copies are gone after the call. |

Run the copied command with Astrolog 8.00. When comparing results, take account of the settings and ephemeris files available to each installation.

For a value listed in the register, the command shows Astrolog's contribution to the result. The register describes the part Sextile works out itself.

[For Astrolog users](ASTROLOG.md#the-command-behind-every-number) walks through an example using the eclipse chart from the README.

**Following Now in the console**

While Now follows the clock, the console keeps one `now:` line at the end of the list. It updates that line as the minutes pass.

This leaves the current command and the steps you took available for inspection without adding a separate entry for every minute of the clock.

**Reading messages**

Each message begins with a group name, such as `Chart`, `Folder`, `Settings` or `Astrolog`. The log console identifies the same groups in its own form, for example `chart: 3 rows copied`.

| Colour | Meaning |
|---|---|
| Cyan | A group name in the usual colour. |
| Yellow | Settings. |
| Magenta | Astrolog. |
| Red | An error. |

With colour turned off, an error message begins with `! `.

### How the numbers are checked

The tests use 36 chart files. Their dates range from the first century BC to the present, and their locations from near the equator to beyond the polar circle.

For each chart, the tests compare two ways of obtaining the same positions. In one, Astrolog reads the chart file directly. In the other, Sextile supplies the chart to Astrolog through its commands.

The tests then check the positions as they appear on screen.

| What is checked | Scope | Resolution of the comparison |
|---|---|---|
| Positions requested through Sextile | 21 bodies, both angles and all twelve house cusps. | One second of arc. |
| Positions displayed on screen | Planets and angles. | One minute of arc. |

A release does not pass these checks if the results differ.

These comparisons establish agreement with Astrolog's own output at the stated resolutions. They do not establish the astronomical accuracy of the underlying ephemeris data.

Aspects, the Timeline and the picture of the wheel are outside these particular checks.

**What can affect the results**

The chart's moment, place, time zone, house system and zodiac are independent of Astrolog's `astrolog.as` settings file.

The folders named in that file can affect which ephemeris files Astrolog finds and therefore the precision of a calculation.

For the planets and the Moon, a missing ephemeris file can cause Astrolog to use its less precise built-in formulas without a warning on screen. The same applies before the year 1200 and from 2400 onwards.

See [For Astrolog users](ASTROLOG.md#your-settings-file) for the settings that remain in effect, and [Limits](#limits) for known limitations.

### Copy what you see

Press `,` `y` to copy from the panel or view where you are working. Each row becomes a line of text.

What gets copied depends on the panel and your selection.

| Where you are | What is copied |
|---|---|
| Chart | The selected charts. With none selected, every row. |
| Positions or Aspects | Every row as displayed, without colour. |
| Details, on the Timeline | The marked rows. With no marks, every row. |
| Details, on a report | The complete report. |
| Log | Every line. |
| Log console | Every command, including the moment and place of every open chart. |

To copy a single line in the Log or a single command in the log console, move to it and press `Enter`.

**Before sharing a command**, remember that it can contain a chart's title, date, time and place. The log console can contain information about several people.

Sextile displays `Copied` when it has sent the text to your terminal. The message confirms that the text was sent. Whether it reaches the clipboard also depends on the terminal.

[Limits](#limits) explains what to check if nothing arrives and what a clipboard program with a history can retain.

## The wheel

Press `Ctrl+X` to see the chart as a wheel in your browser. Astrolog draws the wheel. As you move through time, the picture redraws.

**Choose what the wheel shows**

The wheel follows the active tab in Aspects.

| In Aspects | On the wheel |
|---|---|
| A chart's own tab | That chart alone. |
| A comparison tab, such as `② in ①` | Both charts together. |

Use `[` and `]` to switch tabs. Sextile draws up to two charts on a wheel, even when more charts are selected.

With planets selected in Positions, a single-chart wheel shows only those planets. A two-chart wheel shows all planets.

**Open, close and reopen the wheel**

When you start Sextile with `sextile`, the first `Ctrl+X` opens the browser. The Log gives the address.

```text
Wheel at http://localhost:5307 (Ctrl+X again closes it)
```

The address is local to your computer. Other computers cannot reach it.

Press `Ctrl+X` a second time to close the wheel. Press it a third time to open the wheel again at the same address.

The browser opens automatically only the first time. If you leave its tab open, it reconnects when the wheel returns. Reload the tab if necessary. If your system has no program to open the browser for you, enter the address from the Log yourself.

Starting the program directly as `bin/sextile` has a different default for the wheel. See [Without Docker](#without-docker).

**Change the wheel settings**

| To change | What to do |
|---|---|
| The port when 5307 is in use | Start with `sextile --port 5308`. |
| Whether the browser opens automatically | Start with `sextile --no-open` to open the address yourself. |
| The picture format | Set `format = "png"` under `[wheel]` in `settings.toml`. The default is `svg`. |

A second Sextile window takes the next free port and reports which one it uses.

## Install and start

The usual installation uses Docker to run Sextile and Astrolog together. The [Install](../README.md#install) section of the README gives the installation command.

This section explains what the installer changes, what happens at the first start and how to choose other ways of running Sextile.

### What the install script does

The installation script needs `git` and `curl`. Running Sextile with Docker requires Docker 28 or newer. The script can complete the installation before Docker is running.

**What it installs**

- Sextile goes into its own folder under your home folder. The default is `~/.local/share/sextile/app`. Set `SEXTILE_DIR` to choose another folder.
- The script adds a `sextile` command, in `~/.local/bin/sextile` (see [Where files are](#where-files-are)). It never replaces a command file it did not create.
- If your terminal cannot yet find `sextile`, the script prints a line to add to your shell configuration. Follow the instructions it prints.

**What it leaves alone**

- The script changes no settings and starts no programs. If Docker is not running, it warns you and continues.
- It refuses an existing installation folder that does not belong to Sextile.
- If you have changed files inside the Sextile installation folder, the script stops.
- An older copy in `~/sextile` is no longer used. The script points it out and leaves its removal to you.

### The first start

Start Docker, then run `sextile`.

1. **Choose a charts folder.** Sextile offers a new folder first, then a folder called `Sextile` in your documents. It remembers your choice.
2. **Prepare Astrolog.** Sextile fetches Astrolog 8.00 from its source archive and checks every file against a checksum. The preparation takes a few minutes.
3. **Choose a city.** Sextile opens on Now with the city associated with your time zone already entered. Accept it or [choose another city](#the-city).

Ordinary later starts skip the preparation. The first start after an update prepares the software again.

**Ephemeris files**

The files supplied at the first start cover different ranges of dates.

| Bodies | Coverage |
|---|---|
| Planets and the Moon | 1200 to 2400 |
| Hygiea | About 1500 to 2100 |
| Seven dwarf planets | About 1500 to 2100 |

The seven dwarf planets are Eris, Haumea, Makemake, Gonggong, Quaoar, Sedna and Orcus.

The files for planetary moons are available separately with `sextile --moons`.

See [How the numbers are checked](#how-the-numbers-are-checked) and [Limits](#limits) for what happens when a required file is missing or a date falls outside its coverage.

**Older Docker images**

A Docker image holds a prepared copy of the software. After a start, `sextile` removes older Sextile images that it built itself and that are no longer in use. It leaves other images alone.

### Options of the sextile command

Run these commands in a terminal.

**Start and check Sextile**

| You type | What it does |
|---|---|
| `sextile` | Start Sextile. |
| `sextile doctor` | Check Docker, the port and your folders. Report problems without changing anything. |
| `sextile --rebuild` | Prepare Sextile and Astrolog again. |
| `sextile --no-docker` | Run [without Docker](#without-docker). |

**Charts and ephemeris files**

| You type | What it does |
|---|---|
| `sextile --charts-dir DIR` | Use `DIR` as the charts folder for this start only. |
| `sextile --originals WORD` | Set and remember how Sextile may write into the charts folder. [Settings](#settings) lists the accepted words. |
| `sextile --moons` | Add the files for planetary moons, about 240 MB, and remember the choice. |
| `sextile --no-moons` | Leave out the files for planetary moons from now on. |

**The wheel**

| You type | What it does |
|---|---|
| `sextile --port N` | Use port `N` for the wheel. Choose a number from 1024 to 65535. |
| `sextile --no-open` | Leave the browser closed at the first `Ctrl+X`. |

**Options for Sextile itself**

The command that starts Sextile also prepares its surroundings. To pass an option directly to the program, put it after `--`.

| You type | What it does |
|---|---|
| `sextile -- OPTION` | Pass `OPTION` to Sextile itself. |

For example, `sextile -- --session NAME` starts in a particular session.

| Option after `--` | What it does |
|---|---|
| `--session NAME` | Start in the session called `NAME`. See [Sessions](#sessions). |
| `--color auto`, `always` or `never` | Choose when Sextile uses colour. The default is `auto`. |
| `--accessible` | Use plain characters, Astrolog's names in place of sign symbols and its speeds in place of speed bars. |
| `--version` | Print the versions of Sextile and Astrolog, then stop. |

### Update

Run the installation command from the README of the release you want to install.

The script updates Sextile to that release. The first start afterwards prepares the software again, which takes a few minutes. Your charts stay where they are.

### By hand

The `sextile` command normally handles the Docker build and run commands for you. To perform these steps yourself, first download the source and build the image.

```bash
git clone https://github.com/cruiserxyz/sextile
cd sextile
docker build -t sextile --build-arg SEXTILE_VERSION="$(git describe --tags --always)" .
```

Create separate folders for charts and session data, then start Sextile.

```bash
mkdir -p ~/.charts ~/.sextile-docker
docker run -it --rm --user "$(id -u):$(id -g)" -v ~/.charts:/charts -v ~/.sextile-docker:/data \
  -e XDG_DATA_HOME=/data --tmpfs /tmp -p 127.0.0.1:5307:5307 sextile
```

**Where this installation keeps your files**

| Folder on your computer | Purpose |
|---|---|
| `~/.charts` | Chart files that Sextile reads and saves. |
| `~/.sextile-docker` | Session data. |

The sessions folder must be outside the charts folder. Sextile cannot start without the separate data folder. The usual `sextile` command also prepares the other folders Sextile needs.

**Change the port or time zone**

- If port 5307 is in use, change the left-hand port number in `-p 127.0.0.1:5307:5307`. The Log still names port 5307. Use the number you chose when entering the address in your browser.
- Add `-e TZ=<zone>` to set the time zone, for example `-e TZ=Europe/Amsterdam`. Sextile then proposes the corresponding city at the first start.

To run without Docker, install Astrolog 8.00 on your computer as described below.

### Without Docker

A native build requires Go 1.25 or newer and a C compiler for Astrolog. The script `scripts/build-astrolog` expects Linux. On a Mac, use Docker. macOS has not been tested.

**Build from source**

```bash
git clone https://github.com/cruiserxyz/sextile
cd sextile
scripts/build-astrolog          # Astrolog 8.00 into ~/.local, from the pinned archive
mkdir -p bin
go build -o bin/sextile ./cmd/sextile
bin/sextile --charts-dir ~/.charts
```

Add `~/.local/bin` to your `PATH`, the list of folders your terminal searches for programs. This lets Sextile find the Astrolog installed by `scripts/build-astrolog`.

Run `bin/sextile --version` to see both versions and the location of the Astrolog program Sextile found.

**Astrolog files and settings**

- `scripts/build-astrolog --moons` also installs the files for the planetary moons, about 240 MB.
- The script preserves an `astrolog.as` you have modified. It places Astrolog's own copy beside it as `astrolog.as.stock`.

See [Your settings file](ASTROLOG.md#your-settings-file) for the settings that remain in effect when Sextile runs without Docker.

**Start through the launcher**

With Go and Astrolog installed on your system, you can also start Sextile with `./sextile --no-docker`. The launcher keeps your files in the same places as a Docker installation.

**Start the program directly**

When you run `bin/sextile` directly, the following differences apply.

| Feature | Behaviour |
|---|---|
| Charts folder | Taken from `--charts-dir DIR` or `SEXTILE_CHARTS_DIR`. With neither, the default is `~/.local/share/sextile/charts`. |
| Wheel | `Ctrl+X` opens the wheel picture through `xdg-open` in a new terminal window. This requires the `TERMINAL` variable. |
| A second `Ctrl+X` | Redraws the picture. |
| Wheel in the browser | Start with `SEXTILE_PREVIEW_MODE=serve` and open the address shown in the Log. |

## Settings

Press `,` `c` `s` to open Settings.

The popup lists each setting, its current value and where that value comes from. A value can come from Sextile's built-in defaults, your settings file, Astrolog, the system environment or an option supplied at startup.

You can change many settings directly from this popup. The others are set in a file or when you start Sextile.

**Change a setting**

Move to a row under **Changed here** and press `Enter`. Some settings change immediately. Others open a list of choices. Sextile writes the new value to your settings file as soon as you choose it.

| Setting | What opens |
|---|---|
| Default city | The [city chooser](#the-city). |
| House system, zodiac, Nodes and Lilith, aspects or bodies | A chooser for the corresponding default. |
| Commands key | A list of printable keys that have no other action on the screen. |
| Focus colour or Cursor row colour | A list of colours from 0 to 255, each displayed in its own colour. |

Type to narrow the list of keys or colours. A new command key or colour takes effect immediately.

**Defaults and individual charts**

The five choosers for houses, zodiac, Nodes and Lilith, aspects and bodies set defaults. Their titles identify them as such.

A default applies when a chart or session has no choice of its own. Changing a default leaves the charts already open as they are.

For example, you can keep Whole Sign as your default house system while using Placidus for a particular chart. To change only the chart under the cursor, use `Ctrl+U` in the main screen.

A selection made in a session's own list leaves the corresponding default in Settings unchanged. Its source still reads `your file`.

**Charts, files and planetary moons**

| Setting | How to change it | Choices |
|---|---|---|
| Charts folder | Choose at the first start or use `--charts-dir DIR`. | A folder. |
| Permission to write into the charts folder | Run **Protect the charts folder, or not** from Keybindings or use `--originals WORD`. | `protected`, `ask`, `add`, `allow`. See the permissions table below. |
| Planetary moons | `--moons` or `--no-moons`. | On or off. |
| Visible planets and aspects | `Ctrl+B` and `Ctrl+A`. | Tick the bodies and aspects you want to see. |

**Place and time zone**

The [city chooser](#the-city) sets the place of Now. You can also specify the following values under `[place]` in `settings.toml`. None has a built-in default.

| Setting | File key | Value |
|---|---|---|
| Default place | `name` | The city's name as Astrolog's atlas spells it. |
| Default country | `country` | A two-letter country code to distinguish cities of the same name. |
| Default latitude | `latitude` | Degrees, positive north. |
| Default longitude | `longitude` | Degrees, positive east. |
| Default time zone | `zone` | A name from the time zone database. |

Together, latitude and longitude allow you to place Now without using the atlas.

**Chart defaults and display**

Change these settings with `Enter` in the settings popup or edit the corresponding line under `[chart]` in `settings.toml`.

| Setting | File key | Values and defaults |
|---|---|---|
| House system | `houses` | The house system for a chart whose session and file specify none. The default is Whole Sign. |
| Zodiac | `zodiac` | Astrolog's name for the zodiac, such as `"Tropical"`, `"Lahiri"` or `"Fagan-Bradley"`. The default is `"Tropical"`. |
| Node | `nodes` | `"mean"` or `"true"`. The default is `"mean"`. |
| Lilith | `lilith` | `"mean"`, `"true"` or `"natural"`. The default is `"mean"`. |
| Houses shown as | `houses_shown_as` | `"angularity"`, `"quadrants"`, `"number"` or `"marked"`. The default is `"angularity"`. |
| Aspects drawn | `aspects` | A one-line list of quoted aspect names as Astrolog spells them. No built-in list. |
| Bodies drawn | `bodies` | A one-line list of quoted body names as Astrolog spells them. No built-in list. |

The true Node can be combined with true or natural Lilith. See [The Nodes and Lilith](#the-nodes-and-lilith) for all four available combinations.

The `aspects` and `bodies` lists apply to sessions without a selection of their own. If the corresponding line is absent, Astrolog supplies the initial selection.

[House display](#house-display) illustrates the four ways of displaying house positions in Positions.

**Clock and dates**

Change these settings with `Enter` in Settings or edit the lines under `[clock]` in `settings.toml`.

| Setting | File key | Values | Default |
|---|---|---|---|
| Clock | `hours` | `24` or `12` | `24` |
| Dates | `dates` | `"month-first"` or `"day-first"` | `"month-first"` |

For example, the following settings give a 24-hour clock and dates with the day first.

```toml
[clock]
hours = 24
dates = "day-first"
```

**Keyboard and colours**

| Setting | Section and key in `settings.toml` | Values and defaults |
|---|---|---|
| Commands key | `[keys]` → `leader` | A single key that opens the commands. The default is `,`. A key already in use, such as `q` for quit, is unavailable. |
| Focus colour | `[colours]` → `focus` | The frame of the panel receiving your keystrokes. A colour from 0 to 255 or `"#rrggbb"`. The default is `10`. |
| Cursor row colour | `[colours]` → `cursor_row` | The background of the row under the cursor. A colour from 0 to 255 or `"#rrggbb"`. The default is `4`. |

You can also choose the commands key and numbered colours in the settings popup.

Two startup options change how the terminal displays Sextile.

| Setting | How to change it | Choices |
|---|---|---|
| Colour | `--color` or `SEXTILE_COLOR` | `auto`, `always`, `never`. The default is `auto`. |
| Plain characters only | `--accessible` | On or off. |

**The wheel and aspect symbols**

| Setting | Section and key in `settings.toml` | Values and defaults |
|---|---|---|
| Wheel image | `[wheel]` → `format` | `"svg"` or `"png"`. The default is `"svg"`. A picture displayed in the terminal is always a PNG. |
| Wheel shown in | `[wheel]` → `shown` | `"terminal"`, `"browser"` or `"address"`. The default is `"terminal"`. `SEXTILE_PREVIEW_MODE` takes precedence. |
| Your own aspect symbol | `[symbols.aspects]` → `<Astrolog's name for it>` | A quoted symbol of one to three characters. |

For example, to display a quintile as `Q`, use the following lines.

```toml
[symbols.aspects]
Quintile = "Q"
```

**Inspect the settings from a terminal**

| Command | What it prints |
|---|---|
| `sextile settings` | The settings currently in effect and the source of each value. |
| `sextile settings --defaults` | A settings file containing the built-in values, with one comment per line. |

**Permission to write into the charts folder**

Sextile keeps a separate permission for each charts folder. It governs one operation, saving a new chart into that folder.

Changes to a chart's working copy in a session are independent of this permission.

The four values below are listed from the most restrictive to the least restrictive.

| Value | When you save a new chart | How the folder gets this value |
|---|---|---|
| `protected` | Sextile refuses the save. | **Protect the charts folder, or not**, or `--originals protected`. |
| `ask` | Sextile asks for permission. | The folder existed before Sextile. |
| `add` | Sextile saves without asking. | Sextile created the folder, or you chose **Always**. |
| `allow` | Sextile saves without asking. | `--originals allow` or a change made by hand. |

`add` and `allow` save in the same way. They differ in what **Protect the charts folder, or not** does with them, described below. Under every value, a new chart is the only file Sextile writes into the folder. See [When Sextile writes into your charts folder](#when-sextile-writes-into-your-charts-folder).

**Change the protection**

Open Keybindings with `?` and run **Protect the charts folder, or not**.

- Running it once sets the folder to `protected`.
- Running it again returns the folder to `ask`, even if it was previously at `add`.
- A folder at `allow` stays at `allow`. Use `--originals protected` to protect it.
- No key in Sextile sets a folder to `allow`.

A session started with the charts folder at `protected` retains read-only access for the entire run. A change of permission made during that run takes effect at the next start.

With `--originals protected`, Docker gives Sextile read-only access to the folder. Running **Protect the charts folder, or not** then sets `ask` for the next start.

`sextile doctor` shows the permission currently recorded for your folder.

**The permissions file**

Sextile stores these choices in `launcher-originals.conf`, with one line of the form `<folder>=<word>` for each charts folder.

You can edit this file by hand. Sextile preserves empty lines and comments beginning with `#`.

| What Sextile finds | Permission used |
|---|---|
| No entry for the folder | `ask` |
| A permissions file it cannot read | `protected` |
| Two entries for the same folder | `protected` |
| An unknown permission word | `protected` |

The log console explains why a folder was placed under protection.

**Editing `settings.toml`**

Sextile reads `settings.toml` when it starts. When it saves a setting, it changes only the corresponding line. The rest of the file, including comments, stays as it was.

| What Sextile finds | What happens |
|---|---|
| A line it cannot use | Startup stops. The screen identifies the file, line and fault and says `Your settings file was not changed.` |
| An invalid value outside `[place]` and `[chart]` | Sextile uses the default value and reports the problem once in the Log. |
| An unknown key | Sextile keeps the key and reports it once in the Log. |

[Where files are](#where-files-are) gives the full paths of the settings files.

**Environment variables**

An environment variable is a value supplied by your system or terminal to a program when it starts. The following names can be set for a single start.

| Name | What it does |
|---|---|
| `SEXTILE_CHARTS_DIR` | Sets the charts folder for `bin/sextile`. With the `sextile` command, use `--charts-dir` instead. |
| `SEXTILE_CHARTS_READONLY=1` | Prevents writes into any charts folder for one run of `bin/sextile`. Leaves `launcher-originals.conf` unchanged. The `sextile` command does not read this variable. Use `--originals protected` there. |
| `SEXTILE_MOONS=1` or `0` | Has the effect of `--moons` or `--no-moons` for this start only. |
| `SEXTILE_COLOR` | Has the same effect as `--color`. |
| `NO_COLOR` | Turns colour off. |
| `SEXTILE_PREVIEW_MODE=serve` | When running `bin/sextile`, serves the wheel for your browser. The Log gives the address. |
| `SEXTILE_DIR` | Chooses the folder where the installation script puts Sextile. |

## Where files are

Your charts folder contains the Astrolog chart files you keep there. Sextile adds only new charts to that folder. Other files you keep alongside your charts remain unchanged.

Sextile keeps its settings, sessions, working copies and journal separately. With the usual installation, these are under your home folder. The instructions for running Docker [by hand](#by-hand) use a different arrangement.

In the paths below, `~` stands for your home folder.

**Charts and installation**

| What | Where | Contents |
|---|---|---|
| Your charts | The folder you chose. The first offer is `~/.local/share/sextile/charts`. | One Astrolog file per chart. |
| Sextile itself | `~/.local/share/sextile/app` | The program downloaded by the installation script. |
| The `sextile` command | `~/.local/bin/sextile` | Three lines that start Sextile. |

**Settings and startup choices**

| What | Where | Contents |
|---|---|---|
| Charts folder | `~/.config/sextile/launcher.conf` | One line containing the chosen folder. Delete this file to have `sextile` ask again. |
| Planetary moons | `~/.config/sextile/launcher-moons.conf` | One line recording your choice. |
| Charts folder permissions | `~/.config/sextile/launcher-originals.conf` | One line per charts folder. |
| Settings | `~/.config/sextile/settings.toml` | Your defaults and the values described under [Settings](#settings). |
| Settings lock | `~/.config/sextile/settings.lock` | An empty file held while Sextile writes settings. |

**Sessions and working copies**

Each session has a folder of its own. The first session, scratch, illustrates how they are arranged.

| What | Where | Contents |
|---|---|---|
| Scratch | `~/.local/share/sextile/sessions/s_scratch/` | Working copies of the open charts and an `index` containing their titles, dates, times and places. |
| Scratch lock | `~/.local/share/sextile/sessions/s_scratch.lock` | The number of the window holding the session. |
| Other sessions | `~/.local/share/sextile/sessions/s_…/` | One folder per session, arranged like scratch, with the session's name in its `index`. |
| Session to open next | `~/.local/share/sextile/sessions/last` | One line containing the session's folder name. Without it, Sextile opens scratch. |
| Deleted sessions | `~/.local/share/sextile/sessions/.trash/` | Each session's folder as it was, with the time of deletion added to the folder name. |

Within a session, `.revisions` holds earlier versions of charts and `.trash` holds discarded working copies. These are separate from the `.trash` folder for whole sessions.

See [Sessions](#sessions) for how to recover a chart or an earlier version.

Only your own user account can open the session folders and the copies.

**Journal and temporary files**

| What | Where | Contents |
|---|---|---|
| Journal | `~/.local/share/sextile/backup/<folder code>.journal` | One line for each write into the corresponding charts folder. |
| Working files | `~/.cache/sextile/tmp` | Files needed temporarily. With Docker, these stay in memory inside the container. |
| Build without Docker | `~/.cache/sextile/native/` | Files built by `./sextile --no-docker`. |

The folder code is a long identifier derived from the full path of a charts folder. Separate charts folders have separate records and copies.

After a crash, files ending in `.sextile-tmp` can remain in the charts folder. The Log identifies them. Sextile leaves them in place.

**If you have moved your system's folders**

Your system can use different locations for application data, configuration and temporary files. If you have never changed the variables below, the preceding tables give the usual paths.

| Variable | Replaces |
|---|---|
| `XDG_DATA_HOME` | `~/.local/share` |
| `XDG_CONFIG_HOME` | `~/.config` |
| `XDG_STATE_HOME` | `~/.local/state` |
| `XDG_CACHE_HOME` | `~/.cache` |
| `XDG_DOCUMENTS_DIR` | `~/Documents`, for the second charts folder offered at the first start. |

Each value must be a full path.

- An invalid `XDG_CONFIG_HOME` prevents `sextile` from starting.
- With `--no-docker`, an invalid `XDG_CACHE_HOME` also prevents startup.
- Invalid values of the other variables are ignored.
- Sextile refuses to start if one of these folders is a link or a file.

Run `sextile doctor` to see which folders Sextile uses.

## What goes online

Sextile itself works offline. It sends nothing over the internet and fetches nothing from it.

The installation script and the preparation of the software before startup are the steps that need an internet connection.

**What is downloaded**

| When | What is downloaded | From where |
|---|---|---|
| Installation | Sextile | GitHub |
| First start with Docker | Astrolog 8.00, Swiss Ephemeris files and the tools needed to build the Docker image | Astrolog from astrolog.org, Swiss Ephemeris files from GitHub, and the sources of the build tools |
| First start after an update | The software and files needed to build the updated Docker image | The same sources as at the first start |
| [First build without Docker](#without-docker) | The components needed to build Sextile and Astrolog | The sources used by the build scripts |

**What stays on your computer**

| Feature | What happens |
|---|---|
| Charts and sessions | Sextile reads and saves them on your computer. |
| The wheel | In browser mode, `Ctrl+X` starts a small local server that provides the wheel of the chart on screen and nothing else. Only your computer can reach it. |
| Copying | Sextile sends the text to your terminal window for the clipboard. The copy does not require an internet connection. |
| Addresses on the Credits tab | These are displayed as text. Sextile opens none of them. |

The wheel can appear in a browser while Sextile is offline. The browser reads the picture from your own computer at the address shown in the Log.

**When working with personal chart data**

A copied Astrolog command can contain a person's birth date, time and place. A clipboard program that keeps a history can retain those details after you have finished working.

See [Copy what you see](#copy-what-you-see) for what each panel copies, and [Where files are](#where-files-are) for the locations of working copies and earlier versions.

## Messages

The tables below give the messages and marks you may encounter, what they mean and what to do next.

If Sextile cannot start, run `sextile doctor`. It checks the installation and reports the problems it finds without changing anything.

**While working with a chart**

| You see | What it means | What to do |
|---|---|---|
| `The window is too small` | The terminal has too few columns or rows. | Enlarge the window or reduce the text size. Sextile continues immediately. |
| `loading` at the lower edge of Details | Astrolog is preparing the result. | Wait a moment. |
| Faint rows and `…` after a title | The previous result remains visible while the new one is being calculated. | Wait for the new result before reading the figures. |
| `Couldn't read <name>'s report.` | Astrolog returned no report. | Read the reason in the Log. |
| `Astrolog crashed.` | Astrolog stopped during a command. | Find the command in the log console and open a [GitHub issue](https://github.com/cruiserxyz/sextile/issues). Check for personal chart data before sharing it. |
| `!` beside a body in the chooser | Astrolog has no file for that body. | See [Limits](#limits) under **Some dates lack some planets**. |
| `v/c` in the Moon's row | The Moon is void of course at that moment. | No action is needed. See [Follow the Moon](#follow-the-moon). |

**When saving a chart**

| You see | What it means | What to do |
|---|---|---|
| `This charts folder is protected. Nothing was written.` | The folder is at `protected`. | Close the popup and run **Protect the charts folder, or not** from Keybindings. If the folder is writable in this run, save again. |
| `This charts folder is read-only for this run.` | Sextile received read-only access at startup. | Start Sextile again. If the log console identifies a fault in `launcher-originals.conf`, repair that file first. |
| `Another Sextile window writes this charts folder. Nothing was written.` | Another window holds the right to write. | Save in the first window or quit it before saving here. |

**When opening a session**

The following messages begin with `Sextile can't start:`.

| You see | What it means | What to do |
|---|---|---|
| `Another Sextile window holds the session in <folder>.` | The session is open in another window. | Close that window and start Sextile again. |
| `The session in <folder> cannot be read whole.` or `cannot be used` | The session may be damaged, on a network drive, on a disk that cannot lock files or save a folder safely, or inside your charts folder. | Move the affected folder somewhere safe or choose another location, then start again. Moving the folder causes Sextile to start a new session. |

When startup stops before anything in the session has been touched, Sextile confirms that the session was not changed.

**The terminal and Docker**

| You see | What it means | What to do |
|---|---|---|
| `Copied`, but nothing pastes | The terminal did not accept the copied text. | See [Limits](#limits) under **Copying depends on your terminal window**. |
| `command not found: sextile` | The terminal cannot find the `sextile` command. | Add the line printed by the installation script. |
| `Docker is not running.` | Docker is not open. | Start Docker, then run `sextile` again. |

## Limits

**Seven known faults give no warning on screen.** The [changelog](../CHANGELOG.md) lists all seven under **Known faults** in 0.1.6, together with what you can do about each.

The remaining limits and their remedies are grouped below.

**Entering birth data**

There is no form for birth data. You can enter a date and time, choose a city and [save the moment](#save-a-moment), or [open an existing Astrolog chart file](#use-your-own-chart-files).

**Entering coordinates**

Coordinates cannot be typed in on the screen. A place comes from the atlas, by its city, or from an [Astrolog chart file](#use-your-own-chart-files) that holds its longitude and latitude. For Now, `latitude` and `longitude` in `settings.toml` set a place without the atlas; see [Settings](#settings).

**Historical time zones**

Some legal time zones included seconds, as in Amsterdam before 1937. Astrolog writes a time zone to the whole minute.

The saved moment remains exact, but the clock time in the file can differ from the legal clock time by up to 59 seconds. If a hand-written chart file contains a zone with seconds, Sextile displays only the hours and minutes.

A daylight saving shift other than one hour appears as `AT`. Details names the zone.

**When `DT` appears**

`DT` requires a clock one hour ahead of standard time. Ireland counts winter as the shifted time. Dublin therefore reads `+0` in winter and `+1` in summer, without `DT`.

**The moment of a Timeline event**

Pressing `Enter` on a Timeline event normally moves Now to the last second of the event's minute. The event itself can have occurred up to 59 seconds earlier.

A station where a planet turns retrograde is the exception. Now moves to the first second of that minute. See [The Timeline](#the-timeline).

**Astrolog's aspect settings**

When you run Sextile without Docker, your own `astrolog.as` can determine which aspects appear.

To choose the aspects yourself, press `,` `a` or set the default aspects in Settings. Whether custom orbs from `astrolog.as` continue to apply after that choice has not been established.

See [For Astrolog users](ASTROLOG.md#your-settings-file).

**The Nodes and Lilith**

Astrolog 8.00 sets the Node and Lilith together. It has no switch for two combinations.

- True Node with mean Lilith.
- Mean Node with true Lilith.

Sextile supports the other four combinations. See [The Nodes and Lilith](#the-nodes-and-lilith).

**Some dates lack some planets**

Bodies that require their own ephemeris files, including asteroids and dwarf planets, are available only within the dates those files cover. For asteroids and dwarf planets, the coverage is about 1500 to 2100.

Outside the available dates, the affected body is omitted from the panels and the Timeline. The bodies chooser marks it with `!`, and the log console names it.

Move to a date within the file's range to see the body again.

The planets and the Moon have different behaviour when their files are unavailable. See the [known faults in the changelog](../CHANGELOG.md) and [For Astrolog users](ASTROLOG.md#where-sextile-differs-on-purpose).

**The planetary moons**

The planetary moons need additional ephemeris files. Run `sextile --moons` once to add about 240 MB of files. Sextile remembers the choice.

Without these files, the moons carry a `!` in the chooser and are never drawn. With the moons ticked, a month of the Timeline takes about ten seconds.

**Fixed stars in the Chart report**

Astrolog 8.00 counts fixed stars incorrectly in this particular report, so Sextile leaves them out of the Chart report in Details.

Fixed stars remain available in Positions, Aspects, the wheel and the Timeline.

**Long titles and place names**

A title or place name longer than 54 bytes ends in `…`. The limit counts bytes, so an accented letter can take two bytes.

A chart file from another program with a longer place name may fail to open. Shorten the place name in that file.

**Charts and session copies**

A session keeps its own copies of the charts you open. Renaming or removing an original file in your charts folder leaves the session's copy available at the next start.

Avoid renaming or removing files inside a session folder by hand. A chart can disappear from the screen, or the session can become unreadable.

See [Sessions](#sessions) for the supported ways to remove a chart or restore an earlier version.

**Compatibility between releases**

The format of Sextile's session and settings files may still change. Your original chart files remain in Astrolog's format.

**Several windows**

Each session can be open in only one window. Several windows can read the same charts folder, but only one can write into it at a time.

See [Sessions](#sessions) and [When Sextile writes into your charts folder](#when-sextile-writes-into-your-charts-folder).

**Terminal window size**

The minimum window size is 66 columns by 15 rows.

| Available width | Layout |
|---|---|
| From 132 columns | Details and the Log appear beside the main panels. Each further selected chart requires another 12 columns. |
| Below the required width | Details opens below the current panel. `,` `L` opens the log console directly. |

Enlarge the window or reduce the text size. Sextile adjusts immediately.

**When a Ctrl shortcut does nothing**

Some terminals reserve a Ctrl shortcut for their own use. Use the corresponding comma command instead. For example, `,` `s` saves the current moment when `Ctrl+S` is unavailable.

Commands with capital letters have no Ctrl equivalent. Use `,` `L` for the Log.

**Copying depends on your terminal window**

Sextile sends copied text to the terminal, which puts it on the clipboard. Some terminals refuse this operation. Sextile cannot tell whether the terminal accepted it.

If nothing pastes, read the text on screen or allow clipboard access in your terminal's settings.

**The log console contains birth data**

Pressing `,` `y` in the log console copies the moment and place of every open chart. A clipboard program with a history can retain this information.

If you use such a program, clear its history after copying personal chart data.

**Installation and supported systems**

Sextile has no separate installer app. A script downloads the program. Docker is the install, on Linux or macOS, and on Windows from a WSL terminal. On any other system the script stops and says so.

| System | Status |
|---|---|
| Linux | Tested. |
| Windows | Tested through the Windows Subsystem for Linux (WSL). |
| macOS | Untested. |

See [Install and start](#install-and-start).

**Astrolog version**

Sextile requires Astrolog 8.00. The Docker installation provides it. [Without Docker](#without-docker), you install it yourself.

**Docker's detach key**

Pressing `Ctrl+^` twice disconnects the terminal from a running Sextile. The program continues running. Use `docker attach` to reconnect.

**Rare faults of the disk**

There are three situations in which Sextile cannot guarantee the usual protection of your charts folder.

- **Creating a new file.** Some disks support neither linking a file nor moving it without replacing an existing file. Sextile reserves the new chart's name first. Another program could still put a file under that name at the last instant and lose it.
- **Another program changing a file.** A program with write access to your charts folder could exchange a file while Sextile is changing a chart. Such a program already has permission to change the chart files directly.
- **Two windows writing at once.** Some disks cannot lock a file. On those disks a second window can also write into the charts folder. The log console reports this.

Keep your charts folder on a local disk and maintain a backup of it.
