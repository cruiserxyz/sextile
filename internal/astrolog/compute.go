package astrolog

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"

	"github.com/cruiserxyz/sextile/internal/astrologstyle"
	"github.com/cruiserxyz/sextile/internal/payload"
	"github.com/cruiserxyz/sextile/internal/recipe"
	"github.com/cruiserxyz/sextile/pkg/aspect"
)

// ComputeChart compiles a chart's positions + aspects from a validated semantic
// spec and runs astrolog. It is the entry for the natal-UNSET + location-known
// first frame: lookup builds the recipe.ChartSpec (who/when/where + reference
// frame + body policy) and this lowers it through Compile, which owns switch
// ordering and the toggle/last-wins semantics. Run appends `-a` for the second
// (aspects) invocation, so the positions argv and the aspects argv share one
// chart prefix.
//
// Returns Run's payload.RawOutput unchanged: Positions, Aspects, and the merged
// Raw stdout for diagnostics.
func ComputeChart(ctx context.Context, spec recipe.ChartSpec) (payload.RawOutput, error) {
	if err := requireAspectRegistry(spec.AspectRegistry); err != nil {
		return payload.RawOutput{}, fmt.Errorf("astrolog: ComputeChart: %w", err)
	}
	if spec.AspectRegistry.Refusal() != "" {
		// The aspect list refuses (the panels say so); the positions do not
		// depend on it, so the chart is cast without asking for the list.
		return ComputeChartPositionsOnly(ctx, spec)
	}
	plan, err := CompileAt(spec, recipe.Positions{}, ClockOf(ctx))
	if err != nil {
		return payload.RawOutput{}, fmt.Errorf("astrolog: ComputeChart: %w", err)
	}
	// A chart cast from its file reads a staged copy (recipe.FileChart); for a
	// moment at a place this is a no-op.
	call, _, cleanup, err := stageCall(plan.Invocations[0])
	defer cleanup()
	if err != nil {
		return payload.RawOutput{}, fmt.Errorf("astrolog: ComputeChart: %w", err)
	}
	return Run(ctx, call)
}

// ComputeChartPositionsOnly is ComputeChart minus the second `-aa` invocation:
// positions only, Aspects empty. It backs ComputeCrossAspects' ephemeris
// probe and the lookup Probers seam (the t+ε applying probes that motivated
// it, the, were retired by an earlier change).
//
// argv comes from the same Compile path as ComputeChart (so the switch ordering
// and toggle semantics are identical); only the Run vs RunPositionsOnly choice
// differs.
func ComputeChartPositionsOnly(ctx context.Context, spec recipe.ChartSpec) (payload.RawOutput, error) {
	plan, err := CompileAt(spec, recipe.Positions{}, ClockOf(ctx))
	if err != nil {
		return payload.RawOutput{}, fmt.Errorf("astrolog: ComputeChartPositionsOnly: %w", err)
	}
	// A chart cast from its file reads a staged copy (recipe.FileChart); for a
	// moment at a place this is a no-op.
	call, _, cleanup, err := stageCall(plan.Invocations[0])
	defer cleanup()
	if err != nil {
		return payload.RawOutput{}, fmt.Errorf("astrolog: ComputeChartPositionsOnly: %w", err)
	}
	return RunPositionsOnly(ctx, call)
}

// rawReportColourSwitch is `-k`: Astrolog's colours and its degree
// character, the switch the chart call passes.
const rawReportColourSwitch = "-k"

// ComputeRawReport runs one typed RawReport projection and returns Astrolog's
// stdout as a Report, its text and the same text in Astrolog's colours,
// together with the command it executed. It deliberately bypasses
// Run/RunPositionsOnly, which parse typed chart payloads: Details shows
// Astrolog's own text, and astrologstyle.ReportOf is all that touches it.
//
// The command is returned on the failure path too whenever the spawn
// happened; it is empty when the error came before any process started.
func ComputeRawReport(ctx context.Context, spec recipe.ChartSpec, projection recipe.RawReport) (report astrologstyle.Report, command string, err error) {
	plan, err := CompileAt(spec, projection, ClockOf(ctx))
	if err != nil {
		return astrologstyle.Report{}, "", fmt.Errorf("astrolog: ComputeRawReport: %w", err)
	}
	inv := plan.Invocations[0]
	if inv.Artifact != TextStdout || inv.Parser != ParseRawReport {
		return astrologstyle.Report{}, "", fmt.Errorf("astrolog: ComputeRawReport: projection compiled to artifact=%d parser=%d", inv.Artifact, inv.Parser)
	}
	call, _, cleanup, err := stageCall(inv)
	defer cleanup()
	if err != nil {
		return astrologstyle.Report{}, "", fmt.Errorf("astrolog: ComputeRawReport: %w", err)
	}
	if err := validateArgv(call.argv); err != nil {
		return astrologstyle.Report{}, "", fmt.Errorf("astrolog: ComputeRawReport: %w", err)
	}
	// The same colours and degree character the chart call prints: every
	// orb reads a0°04', never 0:04'. The one byte translation is ReportOf's
	// (the specification C8).
	call, err = call.with(rawReportColourSwitch)
	if err != nil {
		return astrologstyle.Report{}, "", fmt.Errorf("astrolog: ComputeRawReport: %w", err)
	}
	out, command, err := spawn(ctx, call)
	if err != nil {
		return astrologstyle.Report{}, command, fmt.Errorf("astrolog: ComputeRawReport: %w (output: %.400s)", err, out)
	}
	if spec.Pair != nil {
		cross, err := parseCrossAspects(out, spec.Registry, spec.AspectRegistry)
		if err == nil {
			err = pairRowsInSets(ctx, spec, out, cross)
		}
		if err != nil {
			return astrologstyle.Report{}, command, fmt.Errorf("astrolog: ComputeRawReport: %w", err)
		}
	}
	return astrologstyle.ReportOf(out), command, nil
}

// pairPrintedRow is every aspect row Astrolog prints in a cross list,
// whatever its sign tags and power: a numbered line with "with" and an orb (a
// chart's place line has no orb).
var pairPrintedRow = regexp.MustCompile(`(?m)^\s*\d+:.*\swith\s.*-\s+orb:`)

// pairRowsInSets refuses a pair's answer (out, read as rows) when Astrolog
// printed a row the pair's hook (pairExpression) never lets through: one
// the parser could not read (a negative power), one with a body the registry
// cannot name (two names that cut alike), or one with the first chart's body
// outside the first set or the second's outside the second. Every other part of the answer (the totals, the
// counts by aspect and body) follows from its rows, so an answer that
// passes is the one the hook gives. Earth resolves, as number 0. A spec with
// no pair has nothing to check.
func pairRowsInSets(ctx context.Context, spec recipe.ChartSpec, out string, rows []aspect.CrossAspect) error {
	if spec.Pair == nil {
		return nil
	}
	if printed := len(pairPrintedRow.FindAllString(astrologstyle.StripSGR(out), -1)); printed != len(rows) {
		return refuseSuspect(ctx, needSwitchable, fmt.Errorf("astrolog: a pair's answer prints %d rows and reads %d", printed, len(rows)))
	}
	sets := *spec.Pair
	outside := func(o aspect.Object, set []int) bool {
		return o.Name == "" || !slices.Contains(set, o.Number)
	}
	for _, r := range rows {
		if outside(r.PrimaryObject, sets.First) || outside(r.SecondaryObject, sets.Second) {
			return refuseSuspect(ctx, needSwitchable, fmt.Errorf("astrolog: a pair's row outside its chosen bodies: %s with %s", r.PrimaryObject.Name, r.SecondaryObject.Name))
		}
	}
	return nil
}

// ComputeChartProbe is ComputeChartPositionsOnly for the availability question:
// the missing-ephemeris lines come back as file names instead of refusing the
// result (RunPositionsProbing).
func ComputeChartProbe(ctx context.Context, spec recipe.ChartSpec) (payload.RawOutput, error) {
	plan, err := CompileAt(spec, recipe.Positions{}, ClockOf(ctx))
	if err != nil {
		return payload.RawOutput{}, fmt.Errorf("astrolog: ComputeChartProbe: %w", err)
	}
	// A chart cast from its file reads a staged copy (recipe.FileChart); for a
	// moment at a place this is a no-op.
	call, _, cleanup, err := stageCall(plan.Invocations[0])
	defer cleanup()
	if err != nil {
		return payload.RawOutput{}, fmt.Errorf("astrolog: ComputeChartProbe: %w", err)
	}
	return RunPositionsProbing(ctx, call)
}

// ComputeCrossAspects runs astrolog's -r0 relationship aspect list for a
// Comparison spec and returns the cross-aspects between the two charts — Primary
// from the first chart, Secondary from the second (roles preserved). Unlike
// ComputeChart it is a SINGLE invocation: the -r0 -a output IS the cross-aspect
// list, so there is no separate positions run (and thus no 0Ari sanity scan —
// there is no positions block to scan). It stages the two charts as temp chart
// files, runs under ctx (a superseded run SIGKILLs cleanly), and parses with the
// role-preserving cross-aspect parser. The spec's Source must be a Comparison.
func ComputeCrossAspects(ctx context.Context, spec recipe.ChartSpec) (payload.CrossAspectOutput, error) {
	if err := requireReadableAspects(spec.AspectRegistry); err != nil {
		return payload.CrossAspectOutput{}, fmt.Errorf("astrolog: ComputeCrossAspects: %w", err)
	}
	plan, err := CompileAt(spec, recipe.Aspects{}, ClockOf(ctx))
	if err != nil {
		return payload.CrossAspectOutput{}, fmt.Errorf("astrolog: ComputeCrossAspects: %w", err)
	}
	inv := plan.Invocations[0]
	if inv.Parser != ParseCrossAspects {
		return payload.CrossAspectOutput{}, fmt.Errorf("astrolog: ComputeCrossAspects: spec source is not a Comparison. Use ComputeChart for a single chart")
	}
	// Commands accumulate in spawn order — the ephemeris probe first, then
	// the relationship run — and every return after a spawn started carries
	// what ran so far. A relationship command names staged chart
	// paths that cleanup removes below: it is exactly what ran, but not
	// replayable (documented non-goal, an earlier change).
	var commands []string
	// Ephemeris guard (parity with Run/RunPositionsOnly): the -r0 -a output is an
	// aspect list with no positions block to sanity-scan, and a disabled Swiss
	// Ephemeris collapses every body to 0°Aries — turning the cross-aspects into
	// a flood of bogus 0-orb conjunctions whose <Ari> tags the parser silently
	// drops to empty. Probe the PRIMARY chart's positions first and reuse
	// checkPositionSanity, so an ephemeris failure surfaces as
	// ErrEphemerisDisabled rather than silent/garbage cross-aspects.
	if comp, ok := spec.Source.(recipe.Comparison); ok {
		// A pair moved to local-clock chart files keeps this probe: the
		// primary's UT moment is what the probe casts (the specification N27).
		primarySrc := comp.Primary
		if l, isLocal := primarySrc.(recipe.LocalMomentAtPlace); isLocal {
			primarySrc = recipe.MomentAtPlace{JD: l.JD, Lon: l.Lon, Lat: l.Lat}
		}
		if primary, ok := primarySrc.(recipe.MomentAtPlace); ok {
			// The probe uses a GUARANTEED multi-body policy (AstrologDefault),
			// NOT the caller's spec.Objects: checkPositionSanity needs >=2 bodies
			// rendering 0Ari00 to detect a collapse, so a restrictive policy
			// (e.g. one that removes all but one body) must not blind the guard.
			// The probe only verifies ephemeris liveness; the body SET is
			// irrelevant to that, while the actual -r0 run honors spec.Objects.
			// The probe never carries -zZ, whatever the source names.
			primary.TZ = ""
			// Nor a name: the probe's command is shown in the console, and a
			// pair's names travel in its staged files alone.
			primary.Name, primary.Place = "", ""
			probe := recipe.ChartSpec{
				Source:         primary,
				Houses:         spec.Houses,
				Zodiac:         spec.Zodiac,
				Objects:        recipe.ObjectPolicy{Baseline: recipe.AstrologDefault},
				Registry:       spec.Registry,
				AspectRegistry: spec.AspectRegistry,
			}
			probed, err := ComputeChartPositionsOnly(ctx, probe)
			commands = append(commands, probed.Commands...)
			if err != nil {
				return payload.CrossAspectOutput{Commands: commands}, fmt.Errorf("astrolog: ComputeCrossAspects: ephemeris probe: %w", err)
			}
		}
	}
	staged, _, cleanup, err := stageCall(inv)
	defer cleanup()
	if err != nil {
		return payload.CrossAspectOutput{Commands: commands}, fmt.Errorf("astrolog: ComputeCrossAspects: %w", err)
	}
	call, err := staged.derive(colorAspectsArgv)
	if err != nil {
		return payload.CrossAspectOutput{Commands: commands}, fmt.Errorf("astrolog: ComputeCrossAspects: %w", err)
	}
	if err := validateArgv(call.argv); err != nil {
		return payload.CrossAspectOutput{Commands: commands}, fmt.Errorf("astrolog: ComputeCrossAspects: %w", err)
	}
	out, command, err := spawn(ctx, call)
	commands = recordCommand(commands, command)
	if err != nil {
		return payload.CrossAspectOutput{Commands: commands}, fmt.Errorf("astrolog: ComputeCrossAspects: %w", err)
	}
	cross, err := parseCrossAspects(out, spec.Registry, spec.AspectRegistry)
	if err != nil {
		return payload.CrossAspectOutput{Commands: commands}, fmt.Errorf("astrolog: ComputeCrossAspects: %w", err)
	}
	if err := pairRowsInSets(ctx, spec, out, cross); err != nil {
		return payload.CrossAspectOutput{Commands: commands}, fmt.Errorf("astrolog: ComputeCrossAspects: %w", err)
	}
	if err := checkCrossAspectSanity(out); err != nil {
		return payload.CrossAspectOutput{Commands: commands}, fmt.Errorf("astrolog: ComputeCrossAspects: %w (output: %.400s)", err, out)
	}
	rows, err := astrologstyle.ParseCrossAspectRows(out)
	if err != nil {
		return payload.CrossAspectOutput{Commands: commands}, fmt.Errorf("astrolog: ComputeCrossAspects: %w", err)
	}
	listed := astrologstyle.ReportOf(out)
	return payload.CrossAspectOutput{Aspects: cross, AspectStyles: mapCrossAspectStyles(rows, spec.Registry, spec.AspectRegistry), Report: listed.Text, Colour: listed.Colour, Commands: commands, Command: command}, nil
}

// formatLon emits astrolog's "<deg>:<arcmin><E|W>" form. Atlas convention
// rounds to whole arcminutes — sub-arcminute precision (≈1.8 km at the
// equator) is below astrolog's input resolution anyway.
func formatLon(lon float64) string {
	cardinal := "E"
	if lon < 0 {
		cardinal = "W"
		lon = -lon
	}
	deg, min := splitDegMin(lon)
	return fmt.Sprintf("%d:%02d%s", deg, min, cardinal)
}

// formatLat emits astrolog's "<deg>:<arcmin><N|S>" form.
func formatLat(lat float64) string {
	cardinal := "N"
	if lat < 0 {
		cardinal = "S"
		lat = -lat
	}
	deg, min := splitDegMin(lat)
	return fmt.Sprintf("%d:%02d%s", deg, min, cardinal)
}

// splitDegMin splits a non-negative decimal-degree value into integer
// degree + arcminute, with minute carry on rounding (59.6 → deg=60, min=0).
func splitDegMin(d float64) (int, int) {
	deg := int(math.Floor(d))
	min := int(math.Round((d - float64(deg)) * 60))
	if min == 60 {
		deg++
		min = 0
	}
	return deg, min
}

// ErrAspectsUnread is the refusal of a computation that lists aspects while the
// aspect registry has not been read: no chart file is staged and no process is
// started, because no row of the list could be given an identity.
var ErrAspectsUnread = errors.New("the aspect registry has not been read")

// AspectsRefusedError is the refusal of an aspect list whose aspects cannot all
// be read: the registry holds an aspect renamed to letters the lists cannot be
// matched with. It is decided from the registry, before a list is read, so no
// list is ever shown with a row missing. Text is the sentence the screen shows.
type AspectsRefusedError struct{ Text string }

func (e *AspectsRefusedError) Error() string { return "astrolog: " + e.Text }

// requireAspectRegistry is the check every aspect-producing entry point makes
// before it compiles, stages a chart file or starts Astrolog: the registry has
// been read.
func requireAspectRegistry(reg aspect.AspectRegistry) error {
	if !reg.Ready() {
		return ErrAspectsUnread
	}
	return nil
}

// requireReadableAspects is requireAspectRegistry and, beyond it, refuses a
// registry holding an aspect whose letters no list can be read with.
func requireReadableAspects(reg aspect.AspectRegistry) error {
	if err := requireAspectRegistry(reg); err != nil {
		return err
	}
	if text := reg.Refusal(); text != "" {
		return &AspectsRefusedError{Text: text}
	}
	return nil
}
