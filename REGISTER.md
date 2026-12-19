# The register of synthetic values

Astrolog 8.00 calculates the positions, aspects and events. This register records the values Sextile derives in Go and the conditions under which each derivation can be retired.

A **synthetic value** is a value Sextile works out itself instead of obtaining it from Astrolog. The register covers both astronomical quantities and the handling of dates, times, time zones and aspect classifications.

An entry records a dependency on Go code. It does not establish that Astrolog is unable to supply the value.

**How to read the register**

- `id`: the identifier linking the entry to its implementation.
- `function`: the Go function that derives the value.
- `file`: its source file, relative to the repository root.
- `reason`: why the derivation exists. One of four: `quick solution`, `hotfix`, `temporary workaround` and `Astrolog cannot`.
- `owner`: the area the value belongs to.
- `attempt`: the attempt to obtain the value from Astrolog or AstroExpression, and its outcome so far. `not yet made` leaves that possibility open.
- `retires when`: the condition under which the Go derivation can be removed. It describes the replacement needed, without implying that the replacement has been shown to work.

**What is checked**

Each registered function carries this comment on the line above its `func` declaration:

```go
// derivation: <id>
```

`internal/register` checks both directions: every entry has its mark on its function, and every mark has an entry. It cannot find a function that computes a moment, time zone, date, house or aspect class and carries no mark. Finding those remains part of code review.

**Current status**

The 20 entries below came in on 2026-11-26 with code copied unchanged from the earlier version of Sextile. All 20 are temporary workarounds.

One attempt has been made. For `house.of-body`, Astrolog supplies the house positions within a single chart. Obtaining the house of a body from one chart in the houses of another is not yet tested. The other 19 entries have no attempt yet.

| id | function | file | reason | owner | attempt | retires when |
|---|---|---|---|---|---|---|
| moment.jd | GregorianToJD | internal/astrolog/julian.go | temporary workaround | moment | not yet made | Astrolog accepts the date directly in every call |
| moment.jd-slot | SlotJD | internal/astrolog/julian.go | temporary workaround | moment | not yet made | as moment.jd |
| moment.calendar-label | Label | internal/astrolog/calendar.go | temporary workaround | moment | not yet made | Sextile reads the date from Astrolog's own date line |
| moment.slot-label | SlotLabel | internal/astrolog/calendar.go | temporary workaround | moment | not yet made | as moment.calendar-label |
| moment.timeline-month | TimelineMonth | internal/astrolog/calendar.go | temporary workaround | moment | not yet made | Sextile reads the Timeline's month from Astrolog's output |
| moment.step | Step | internal/astrolog/calendar.go | temporary workaround | moment | not yet made | Astrolog performs the time step |
| zone.daylight | DaylightHour | internal/astrolog/local_moment.go | temporary workaround | zone | not yet made | Astrolog's time zone output supplies the daylight saving information |
| zone.now-lmt | NowZone | internal/astrolog/local_moment.go | temporary workaround | zone | not yet made | Sextile asks for the place of Now once and reads its time zone from Astrolog's atlas |
| zodiac.ayanamsa | AyanamsaOffset | internal/astrolog/ayanamsa.go | temporary workaround | zodiac | not yet made | Sextile reads the offset from Astrolog's sidereal output |
| house.of-body | HouseFor | pkg/aspect/house.go | temporary workaround | houses | 2026-11-26: Astrolog supplies house positions within one chart through the `-v` listing and `LonHouse` after the cast. A body of chart 2 in the houses of chart 1 is not yet tested. | Astrolog supplies the house of a body in another chart's frame |
| aspect.circle-division | CircleDivision | pkg/aspect/harmonics.go | temporary workaround | aspects | not yet made | Astrolog's aspect list supplies the classification |
| aspect.families | Families | pkg/aspect/harmonics.go | temporary workaround | aspects | not yet made | as aspect.circle-division |
| question.source-form | source | internal/question/lens.go | temporary workaround | moment | not yet made | The asked place determines the form without a separate Go rule |
| question.stamp | StampMoment | internal/question/clock.go | temporary workaround | moment | not yet made | as moment.calendar-label |
| question.place-zone | PlaceZone | internal/question/clock.go | temporary workaround | zone | not yet made | as zone.now-lmt |
| question.step | StepMoment | internal/question/clock.go | temporary workaround | moment | not yet made | as moment.step |
| question.moment-at | MomentAt | internal/question/moment_at.go | temporary workaround | moment | not yet made | Sextile passes the entered local time and place to Astrolog and reads back the instant at which the chart was cast |
| question.gregorian-day | GregorianDay | internal/question/clock.go | temporary workaround | moment | not yet made | as moment.calendar-label |
| question.timeline-month | TimelineMonth | internal/question/clock.go | temporary workaround | moment | not yet made | as moment.timeline-month |
| question.daylight | DaylightHour | internal/question/clock.go | temporary workaround | zone | not yet made | as zone.daylight |
