# Sextile

*An instrument for the study of astrology.*

A free, open-source terminal interface for [Astrolog](https://www.astrolog.org/) 8.00 by Walter D. Pullen.

Hold a birth chart beside today's sky and move through time, watching the aspects form, become exact and separate.

![Sextile compares the solar eclipse of 12 August 2026 with the sky of 18 December 2026. Planetary positions appear side by side, with the aspects below and the month's events on the right.](docs/screenshot.svg)

As [lazygit](https://github.com/jesseduffield/lazygit) does for Git, Sextile brings Astrolog's commands into a single keyboard-driven screen. Astrolog calculates the positions, aspects and events; the few values Sextile works out itself are listed in [the register](REGISTER.md).

[Install](#install) · [Your first chart](#your-first-chart) · [Reference](docs/REFERENCE.md) · [Cheat sheet](docs/CHEATSHEET.md)

## Two moments in time

Much of astrology begins with a comparison: a birth and a transit, a question and the sky at the moment it was asked, a new moon and the weeks that follow.

In Sextile, one chart stays where it is while another moves through time. You choose which charts to compare, which planets to follow, and how far each key moves the sky.

This picture plays a little more than a minute of Sextile. Its chart is the solar eclipse of 12 August 2026.

<picture><source media="(prefers-reduced-motion: reduce)" srcset="docs/tour-still.svg"><img src="docs/tour.svg" alt="The Sextile Tour. The cursor goes from a chart to Now, a date is entered, the two charts are compared, Now moves to a transit of the Moon, and the cursor goes through the planets, without Chiron, and into the aspects."></picture>

1. `↓` moves from the chart to Now. `,` then `d` enters a date and time for Now: 18 December 2026, 13:13.
2. `Space` selects Now, and `↑` and `Space` select the eclipse too, so the two charts are compared. `↓` goes back to Now.
3. `Enter` goes into Details, on the Timeline of the month, which now lists the transits to the eclipse as well. `↓` reaches Saturday 19 December, and `Enter` opens the day to show the Moon's aspects. On the transit Moon trine natal Sun at 4:02, `Enter` moves Now to that moment: the Moon in Positions and the trine in Aspects turn bold. `Esc` goes back.
4. `3` goes to Positions. `,` then `b` opens the bodies chooser, `chi` finds Chiron, and `Space` unticks it, so Chiron leaves Positions. `↓` walks through the planets, and Details shows the aspects of the planet under the cursor.
5. `4` goes to Aspects, and Details lists every aspect.
6. `Enter` goes into Details. `/` and the letters `ura` keep the rows with Uranus. `Esc` goes back.

## Working with Sextile

<table>
<tr><td><b>Charts</b></td><td>Keep several charts open. Switch between them, or select two to compare.</td></tr>
<tr><td><b>Planets</b></td><td>Read positions, signs and houses. Follow a planet through its aspects.</td></tr>
<tr><td><b>Aspects</b></td><td>Read the aspects within a chart or between two charts. Filter the list as you type.</td></tr>
<tr><td><b>Time</b></td><td>Step by minutes, hours, days, weeks, months and years, forward or back.</td></tr>
<tr><td><b>Events</b></td><td>Read the month day by day. Follow the Moon's phases and its void-of-course times.</td></tr>
<tr><td><b>Houses and zodiac</b></td><td>Change the house system, or switch between tropical and sidereal. The chart file stays as it was.</td></tr>
<tr><td><b>Wheel</b></td><td>Open the chart wheel in your browser. It follows what you do in the terminal.</td></tr>
<tr><td><b>Sessions</b></td><td>Quit, and find your charts as you left them. Keep separate sessions for separate work.</td></tr>
</table>

The keyboard is the way around. Press `,` to see the commands of the place you are in. Press `?` to search every key and command. You can begin with those two.

## Where the project stands

**Version 0.1.5.** The screen was rebuilt from the ground up for this release. Sextile is a young project maintained by one person.

Some things to know before you install it:

- **Birth data.** There is no form for birth data. Make a chart from a date, a time and a city, or open an [Astrolog chart file](docs/REFERENCE.md#use-your-own-chart-files) of your own.
- **Coordinates.** A place's longitude and latitude cannot be typed in on the screen. A place comes from the atlas, by its city, from an Astrolog chart file, or, for Now, from the settings file.
- **Calculation.** Seven known faults give no warning on screen. One example: when a planet file is missing, Astrolog falls back on its less precise built-in formulas, and Sextile does not say so. [The changelog](CHANGELOG.md) lists all seven, under Known faults in 0.1.5, each with what you can do.
- **Its own files.** The form of sessions and settings may still change.

[Known limitations and workarounds](docs/REFERENCE.md#limits) · [What changed in each release](CHANGELOG.md)

## Your charts and your privacy

Your chart files stay as they are. When you open a chart, Sextile copies it into your session, and changes go to the copy.

Sextile asks permission before saving a new chart into a pre-existing charts folder. You can allow it once, or for every new chart from then on.

Your charts, sessions and settings stay on your computer. Sextile itself never goes online. The install, the first start, and the first start after an update download the program and Astrolog.

[Where files are](docs/REFERENCE.md#where-files-are) · [What goes online](docs/REFERENCE.md#what-goes-online)

## Install

Sextile runs in a terminal window, a text window where you work with the keyboard. Docker runs Sextile with Astrolog and everything else it needs.

| System | Status |
|---|---|
| Linux | Tested |
| Windows | Tested through the [Windows Subsystem for Linux (WSL)](https://learn.microsoft.com/en-us/windows/wsl/install) |
| macOS | Untested. Reports from macOS users are welcome |

You need Docker 28 or newer, `git` and `curl`. On Windows, type the commands below in the WSL terminal.

### 1. Install Sextile

Start Docker first. This line downloads the install script from this repository and runs it. Before running it, you can inspect the [install script for version 0.1.5](https://github.com/cruiserxyz/sextile/blob/v0.1.5/scripts/install). It puts Sextile into `~/.local/share/sextile/app` and adds a `sextile` command in `~/.local/bin`. It starts nothing and changes no settings.

```bash
curl -fsSL https://raw.githubusercontent.com/cruiserxyz/sextile/v0.1.5/scripts/install | sh
```

### 2. Check your computer

```bash
sextile doctor
```

It looks at Docker and your charts folder. It reports any problems it finds without changing your setup.

### 3. Start Sextile

```bash
sextile
```

The first start asks where your charts are, and offers a new folder. Then it sets up the calculations, which takes a few minutes. Later starts are quick, except the first after an update, which downloads the software again.

## Your first chart

Find the next Moon phase, and put the sky of this minute beside it. Sextile opens on a chart called **Now**.

The first time, Sextile asks for your city, with the city of your time zone typed in already. Press `Enter` to take it, or type another. Then `Esc` closes the settings.

| Press | What happens |
|---|---|
| `p` | Now moves to the next Moon phase. |
| `,` `s` | Save that moment as a chart. Type a title, such as `Full Moon`, and press `Enter`. |
| `n` | Now returns to this minute. Your chart stays at the Moon phase. |
| `Space` `↓` `Space` | Select both charts. They carry the numbers ① and ②. |
| `4` | The aspects between the two charts. |
| `h`, a few times | The sky moves on, one hour at each press. Watch the aspects change. |
| `H` | One hour back. |

You hold a chart, and the sky moves past it. Try the same with a birth chart.

### The keys you need first

| Press | What it does |
|---|---|
| `↑` `↓` | move through a list |
| `Enter` | open Details |
| `Esc` | go back |
| `Space` | select a chart to compare |
| `y` `o` `w` `d` `h` `m` | step a year, month, week, day, hour or minute |
| `Shift` with one of them | step back |
| `p` `P` | the next or the previous Moon phase |
| `n` | return to now |
| `,` | the commands of the place you are in |
| `?` | find a key or a command |
| `q` | quit |

## More

- [The cheat sheet](docs/CHEATSHEET.md): one page to keep beside the keyboard
- [The reference](docs/REFERENCE.md): every key, setting and file
- [For Astrolog users](docs/ASTROLOG.md): chart files, settings and switches
- [The changelog](CHANGELOG.md): each release, what changed, and the known faults

## Feedback

Sextile is made for people who study and practise astrology and like to work at the keyboard.

What were you trying to find? Where did you get stuck? What did you wish you could see? A few lines are enough: open a [GitHub issue](https://github.com/cruiserxyz/sextile/issues). You need a free GitHub account for that.

Sextile is maintained by one person and does not take pull requests.

[Reporting a security problem](SECURITY.md)

## Credits and licence

- [Astrolog](https://www.astrolog.org/) 8.00, by Walter D. Pullen, is the foundation of Sextile and calculates its positions, aspects and events.
- The Swiss Ephemeris, by Astrodienst AG, provides the astronomical data and calculation routines Astrolog uses.
- [Bubble Tea](https://github.com/charmbracelet/bubbletea), by Charm, draws the screen.
- [lazygit](https://github.com/jesseduffield/lazygit), by Jesse Duffield, is the model for Sextile's terminal interface.
- [How Sextile is made](CREDITS).

Sextile is under the [MIT licence](LICENSE). Astrolog and the Swiss Ephemeris keep their own licences.

---

*Sextile · 60°*
