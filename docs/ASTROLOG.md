# For Astrolog users

Sextile is a terminal interface for [Astrolog](https://www.astrolog.org/) 8.00 by Walter D. Pullen, much as [lazygit](https://github.com/jesseduffield/lazygit) is for Git. Astrolog calculates the positions, houses, aspects and events. Sextile brings them together on one keyboard-driven screen.

If you already use Astrolog, much of what you know carries over. This page explains which parts of your chart files and `astrolog.as` remain in effect, how Sextile uses Astrolog's switches and how to reproduce a calculation in Astrolog itself.

The [reference](REFERENCE.md) covers the same program from the keyboard. No knowledge of Astrolog is needed to use it.

- [What Sextile is beside Astrolog](#what-sextile-is-beside-astrolog)
- [Your chart files](#your-chart-files)
- [What Sextile writes](#what-sextile-writes)
- [Your settings file](#your-settings-file)
- [The command behind every number](#the-command-behind-every-number)
- [Where Sextile differs on purpose](#where-sextile-differs-on-purpose)
- [The Astrolog that Sextile runs](#the-astrolog-that-sextile-runs)

## What Sextile is beside Astrolog

Sextile gives access to a small part of Astrolog's repertoire. You can follow the planets through the houses, compare charts, examine aspects and transits, follow the Moon and draw the wheel.

Three things make it possible to move between the two programs.

- **Chart files.** Sextile reads Astrolog chart files and uses Astrolog's own writer to save new ones. You can open a chart saved by Sextile in Astrolog.
- **Commands.** The Log records the Astrolog commands behind the results on screen. You can inspect them, copy them and run them independently.
- **Calculations.** Astrolog's own output is the point of comparison when a release of Sextile is checked. [How the numbers are checked](REFERENCE.md#how-the-numbers-are-checked) describes the procedure. The [register](../REGISTER.md) lists the few values Sextile works out itself.

The main differences arise from the switches Sextile accepts, the settings it supplies and the way it presents Astrolog's results.

## Your chart files

Copy your Astrolog chart files into the charts folder. Sextile recognises a chart by the opening characters `@AI`, regardless of the filename.

Keep one chart per file. Sextile does not read list files containing several charts. A settings file such as `astrolog.as` in the same folder is left alone.

For example, this is the solar eclipse chart in the README. Its title is empty, so Sextile displays the filename.

```text
@AI800  ; Astrolog chart info.
; The solar eclipse: Moon at the Sun, 17:37 UTC per Astrolog 8.00.
-qb Aug 12 2026 19:37 DT 1E   8:43E 52:51N
-zi "" "Bassum, Germany"
```

**What carries over**

| In your chart file | In Sextile |
|---|---|
| `-qb`, `-qa`, `-qj` and the other forms of the moment | The moment and place as Astrolog reads and reports them. |
| `-zi` | The chart title and place name. |
| `-c` | The initial house system. |
| `-s` and its offset | The initial zodiac settings. |
| `-Yn`, `-Ynn` | The initial forms of the Nodes and Lilith. Sextile reads these switches itself and omits the original lines when calling Astrolog. |
| A comment line beginning with `;` | Preserved in the file and omitted from the screen. |

You can change the house system and zodiac for the session without changing the original chart file.

**What Sextile leaves out**

| In your chart file | What happens |
|---|---|
| A line that changes only how Astrolog prints | Ignored without a warning. |
| A line that selects bodies, aspects or orbs | Ignored. The Log reports the omission once. |

**What prevents a chart from opening**

| In your chart file | Reason |
|---|---|
| A different centre or kind of chart, such as `-h` or `-x` | Sextile does not support it. |
| A line combining the moment, place, title, houses or zodiac with any other switch | Sextile requires these settings on separate lines. Astrolog's own chart writer never combines them this way. |
| Any other switch, including one that writes a file | Sextile accepts only the switches described above. |
| A title or place name longer than 54 bytes | Astrolog cannot read it. |

A chart that cannot be opened carries a red `!` in the chart list. The list gives the reason.

**Why these restrictions exist**

An Astrolog chart file is a sequence of switches. Some switches do more than describe the sky. A chart received from someone else could, for example, instruct Astrolog to write a file on your computer.

Sextile passes on only the lines that describe the chart.

## What Sextile writes

**Saving a chart**

Astrolog writes the chart in its own file format. Sextile adds no lines of its own.

The time in the file is the local time in effect at the place and date of the chart. Before the introduction of standard time, this is local mean time.

Astrolog writes time zones to the whole minute. Some historical time zones include seconds. In those cases, the clock time written in the file can differ from the legal clock time by up to 59 seconds. The moment itself is preserved exactly.

**Renaming a chart**

A rename changes only the `-zi` line in the session's working copy. The previous version remains in the session's revisions.

The original chart file in your charts folder stays unchanged.

**Keeping your choices**

The house system, zodiac, bodies and aspects you choose in Sextile belong to the session. Sextile stores them in its session file. They do not become part of the chart file.

## Your settings file

Astrolog reads `astrolog.as` each time it starts. Which copy it reads depends on how you run Sextile.

| How you run Sextile | Which `astrolog.as` Astrolog reads |
|---|---|
| With Docker | The settings file supplied with Astrolog in the Docker image. |
| [Without Docker](REFERENCE.md#without-docker) | Your own Astrolog settings file. |

**What Sextile sets explicitly**

Before each call, Sextile restores a set of Astrolog's default settings, one by one. It checks these against Astrolog's own list, then supplies the settings for the calculation and its presentation.

- The moment, place and time zone.
- The house system and zodiac.
- The date and clock formats, taken from Sextile's settings.
- The settings that govern how Astrolog prints, searches and draws the wheel.

The chart's moment, place, time zone, house system and zodiac are independent of `astrolog.as`.

**What `astrolog.as` still controls**

| Setting | Where it matters |
|---|---|
| Aspects and their orbs | Which aspects appear when you first open a chart. Choosing aspects in Sextile determines which aspect types are shown. |
| Initial selection of bodies | Which rows appear in Positions. The selection does not change a planet's position. |
| Objects defined with `-YeO` | Your own definitions of objects, including Nodes and Lilith. |
| Colours | The appearance of the wheel and Astrolog's colours on screen. |
| Weights for influence and rays | The values in the influence and rays report in Details. |
| Ephemeris folders | Which ephemeris files Astrolog finds. This can affect the precision of a calculation. |
| Font folders | Where Astrolog looks for fonts. |

**When comparing results from two computers**

Start with the aspects, their orbs and the available ephemeris files. Two installations can show different aspects for the same chart. They can also calculate positions to different levels of precision.

Choosing aspects in Sextile determines which aspect types appear. Whether custom orbs from `astrolog.as` continue to apply after that choice has not been established.

Set your houses, zodiac, planets and aspects in Sextile. [Settings](REFERENCE.md#settings) explains how to keep those choices.

If a setting from your own `astrolog.as` is important to your work, you can [describe its use](https://github.com/cruiserxyz/sextile/issues).

## The command behind every number

The log console records each Astrolog command Sextile runs. This gives you a way to examine a calculation in the terms you already know, down to the individual switches.

For a single chart, the command contains the chart data itself. You can run it without supplying the original chart file.

The commands are long because Sextile spells out the settings that can affect a result, apart from those listed under [Your settings file](#your-settings-file).

**Try it with the eclipse chart**

1. Save the [eclipse chart above](#your-chart-files) in your charts folder and open it in Sextile.
2. Open the chart report in Details.
3. Press `,` then `L` to open the Log. Press `l` to enter the log console.
4. Find the Astrolog command that was run last, for the chart on screen.
5. Press `Enter` on that line to copy the complete command.
6. Run the copied command with Astrolog 8.00.
7. Compare Astrolog's report with the chart in Sextile. Start with the moment and place, then compare the planetary positions, houses and aspects.

If the results differ, check the version of Astrolog, the settings that remain in effect and the ephemeris files available to each installation.

The [register](../REGISTER.md) lists the values that Sextile works out itself. For those values, the copied command shows Astrolog's part of the result, not the whole of it.

[The calculation and the Log](REFERENCE.md#the-calculation-and-the-log) describes the controls in detail.

## Where Sextile differs on purpose

Some of Astrolog's choices belong to the individual chart in Sextile. Others appear in a different form on screen.

**Nodes and Lilith**

| In Sextile | In Astrolog's terms |
|---|---|
| Each chart has its own choice of Nodes and Lilith. Both start as mean. Sextile specifies their forms on every call. | `_Yn` / `=Yn` and `_Ynn` / `=Ynn`. |
| The combination of the true Node and mean Lilith is unavailable. | Astrolog has no switch for this combination. |
| A Node or Lilith of your own follows the selected form and carries no letter. | An object defined in `astrolog.as` with `-YeO`. |

**Aspects and reports**

| In Sextile | In Astrolog's terms |
|---|---|
| The aspect chooser offers all 24 aspect types. | The complete list of aspects in Astrolog 8.00. |
| The Chart report in Details omits fixed stars. | Astrolog 8.00 counts fixed stars incorrectly in this particular report. |

**Time zones**

The chart row shows the offset in effect at the moment of the chart. Astrolog's report gives the zone and the daylight-time designation separately.

| In Sextile | In Astrolog's report |
|---|---|
| `+2 DT` | `DT Zone 1E` |
| `AT` for a daylight shift other than one hour | Astrolog prints no amount for the shift. |

**Ephemeris coverage**

Astrolog uses the Swiss Ephemeris by Astrodienst AG. What happens when a file is missing or a date falls outside its coverage depends on the body.

| Bodies | File coverage | When data are unavailable |
|---|---|---|
| Planets and the Moon | 1200 to 2400 | Astrolog falls back on its less precise built-in formulas. Sextile gives no warning on screen. |
| Hygiea and seven dwarf planets | About 1500 to 2100 | The body is omitted. The bodies chooser marks it with `!`. |
| Other bodies that require a file, such as asteroids | Depends on the available file | The body is omitted. The bodies chooser marks it with `!`. |

For the planets and the Moon, the fallback applies before 1200, from 2400 onwards, or whenever a required file is missing. This is one of the known faults recorded in the [changelog](../CHANGELOG.md).

A body omitted for lack of ephemeris data is never placed at 0° Aries.

**Astrolog's printed reports**

Sextile works around several issues that occur in particular Astrolog 8.00 printouts. A list is kept for Astrolog's author. [Limits](REFERENCE.md#limits) describes those that can affect your work in Sextile.

## The Astrolog that Sextile runs

Sextile requires Astrolog 8.00.

- **With Docker**, Astrolog is built from its source archive. Every file is checked against a checksum.
- **Without Docker**, install Astrolog 8.00 yourself. The script described in [Without Docker](REFERENCE.md#without-docker) preserves an `astrolog.as` that you have modified.
- **To check the versions**, run `sextile --version`. It prints the versions of both Sextile and Astrolog.

Astrolog is developed by Walter D. Pullen. The Swiss Ephemeris is developed by Astrodienst AG. Each retains its own licence.
