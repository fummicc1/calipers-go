package report

import (
	"fmt"
	"io"
	"strconv"
	"text/tabwriter"

	"github.com/fummicc1/calipers-go/internal/config"
)

const (
	violationMark = "!"
	noMark        = " "
	missingText   = "-"
	ratioFormat   = "%.2f"

	tableMinWidth = 0
	tableTabWidth = 0
	tablePadding  = 2
	tablePadChar  = ' '
)

// WriteTable prints one table per measured area. A row that exceeds a
// threshold starts with "!". The table does not contain fix plans.
func WriteTable(w io.Writer, result Result, violations []Violation, thresholds config.Thresholds) error {
	out := &tableWriter{w: w}
	if result.Areas.Complexity {
		out.section("FUNCTIONS", noMark, "FUNCTION", "CYCLOMATIC", "COGNITIVE", "POSITION")
		for _, fn := range result.Functions {
			marked := violates(float64(fn.Cyclomatic), true, thresholds, MetricCyclomatic) ||
				violates(float64(fn.Cognitive), true, thresholds, MetricCognitive)
			out.row(mark(marked), fn.Name, strconv.Itoa(fn.Cyclomatic), strconv.Itoa(fn.Cognitive), fn.Pos.String())
		}
		out.flush()
	}
	if result.Areas.Cohesion || result.Areas.Coupling {
		out.section("TYPES", noMark, "TYPE", "LCOM4", "CBO", "POSITION")
		for _, entry := range result.Types {
			lcom4, hasLCOM4 := typeValue(entry, MetricLCOM4)
			cbo, hasCBO := typeValue(entry, MetricCBO)
			_, _, lowCohesion := typeExceeds(entry, thresholds, MetricLCOM4)
			marked := lowCohesion || violates(cbo, hasCBO, thresholds, MetricCBO)
			out.row(mark(marked), entry.Name, count(lcom4, hasLCOM4), count(cbo, hasCBO), entry.Pos.String())
		}
		out.flush()
	}
	if result.Areas.Coupling {
		out.section("PACKAGES", noMark, "PACKAGE", "CA", "CE", "CE(EXT)", "I", "A", "D")
		for _, pkg := range result.Packages {
			instability, hasInstability := packageValue(pkg, MetricInstability)
			distance, hasDistance := packageValue(pkg, MetricDistance)
			marked := violates(instability, hasInstability, thresholds, MetricInstability) ||
				violates(distance, hasDistance, thresholds, MetricDistance)
			out.row(mark(marked), pkg.Path, strconv.Itoa(pkg.Afferent), strconv.Itoa(pkg.EfferentInternal),
				strconv.Itoa(pkg.EfferentExternal), ratio(pkg.Instability), ratio(pkg.Abstractness), ratio(pkg.Distance))
		}
		out.flush()
	}
	out.printf("%d violations\n", len(violations))
	return out.err
}

type tableWriter struct {
	w    io.Writer
	tabs *tabwriter.Writer
	err  error
}

func (t *tableWriter) printf(format string, args ...any) {
	if t.err == nil {
		_, t.err = fmt.Fprintf(t.w, format, args...)
	}
}

func (t *tableWriter) section(title string, header ...string) {
	t.printf("%s\n", title)
	t.tabs = tabwriter.NewWriter(t.w, tableMinWidth, tableTabWidth, tablePadding, tablePadChar, 0)
	t.row(header...)
}

func (t *tableWriter) row(cells ...string) {
	if t.err != nil {
		return
	}
	for i, cell := range cells {
		separator := "\t"
		if i == len(cells)-1 {
			separator = "\n"
		}
		if _, err := fmt.Fprint(t.tabs, cell, separator); err != nil {
			t.err = err
			return
		}
	}
}

func (t *tableWriter) flush() {
	if t.err == nil {
		t.err = t.tabs.Flush()
	}
	t.printf("\n")
}

func mark(violated bool) string {
	if violated {
		return violationMark
	}
	return noMark
}

func count(value float64, ok bool) string {
	if !ok {
		return missingText
	}
	return strconv.Itoa(int(value))
}

func ratio(value *float64) string {
	if value == nil {
		return missingText
	}
	return fmt.Sprintf(ratioFormat, *value)
}
