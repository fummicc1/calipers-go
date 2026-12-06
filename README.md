# calipers

calipers measures the complexity, cohesion, and coupling of Go code in one run. For every value that exceeds a threshold, it also reports a fix plan: which statements raise the complexity of a function, or which groups of methods a struct could be split into. A coding agent or a developer can use the plan to decide what to refactor.

calipers analyzes type-checked code with `go/packages` and `go/types`. It does not rewrite code and does not call an LLM, so the same input always produces the same output.

## Installation

```sh
go install github.com/fummicc1/calipers-go/cmd/calipers@latest
```

calipers needs Go 1.26 or later. See [Limitations](#limitations) for the Go versions it can analyze.

## Usage

Run calipers in a Go module. Without arguments it analyzes `./...`.

```sh
calipers
calipers ./internal/...
calipers -format json ./... > report.json
```

The default output has one table for functions, one for types, and one for packages. A row that exceeds a threshold starts with `!`, and a value that cannot be calculated is shown as `-`.

```
FUNCTIONS
   FUNCTION          CYCLOMATIC  COGNITIVE  POSITION
!  Tangled           12          19         tangled.go:3
   Simple            1           0          tangled.go:34
   Mixed.Increment   1           0          types.go:14
   ...

TYPES
   TYPE     LCOM4  CBO  POSITION
!  Mixed    2      0    types.go:9
   Focused  1      0    types.go:22
   Point    -      0    types.go:27
   Catalog  -      1    types.go:32
   Record   -      0    store/store.go:3

PACKAGES
   PACKAGE                          CA  CE  CE(EXT)  I     A     D
   example.com/violations           0   1   1        1.00  0.00  0.00
   example.com/violations/isolated  0   0   0        -     -     -
   example.com/violations/store     1   0   0        0.00  0.00  1.00

3 violations
```

### Exit status

| Status | Meaning |
|---|---|
| 0 | No value exceeds its threshold. |
| 1 | At least one value exceeds its threshold. |
| 2 | calipers could not run: a package failed to load or type-check, or an argument was invalid. |

calipers stops with status 2 when any package has a type error, because cohesion and coupling cannot be measured reliably without complete type information.

### Flags

| Flag | Default | Meaning |
|---|---|---|
| `-format` | `table` | Output format: `table` or `json`. |
| `-metrics` | `complexity,cohesion,coupling` | Areas to measure. |
| `-sort` | none | Metric to sort by, highest first: `cyclomatic`, `cognitive`, `lcom4`, `cbo`, `instability`, or `distance`. Only the list that carries the metric is sorted. |
| `-top` | none | Keep the first N entries of the sorted list. Requires `-sort`. Violations are still counted over all entries. |
| `-tests` | off | Include `_test.go` files. |
| `-config` | `calipers.json` if present | Configuration file. |
| `-max-cyclomatic` | 10 | Threshold for cyclomatic complexity. |
| `-max-cognitive` | 15 | Threshold for cognitive complexity. |
| `-max-lcom4` | 1 | Threshold for LCOM4. A type over the threshold is a violation only when it is [splittable](#lcom4-cohesion). |
| `-max-cbo` | not checked | Threshold for CBO. |
| `-max-instability` | not checked | Threshold for instability. |
| `-max-distance` | not checked | Threshold for the distance from the main sequence. |

A value is a violation when it is greater than its threshold. Generated files, which start with a `// Code generated ... DO NOT EDIT.` comment, are never measured.

### Configuration file

calipers reads `calipers.json` from the working directory when the file exists. A flag takes precedence over the file, and the file takes precedence over the default.

```json
{
  "thresholds": {
    "cyclomatic": 15,
    "cognitive": 20,
    "lcom4": 1,
    "cbo": 12,
    "instability": 0.8,
    "distance": 0.7
  },
  "cohesion": {
    "noEdgeTypes": ["sync.Mutex", "sync.RWMutex", "log/slog.Logger"],
    "minComponentMethods": 2
  }
}
```

Every key is optional. An unknown key is an error.

## Metrics

### Cyclomatic complexity

Cyclomatic complexity is measured for each function and method declaration. A function literal counts as part of the declaration that contains it. The value starts at 1, and each of these elements adds 1:

- `if`, `for`, and `range`
- each `case` of a `switch` or `select`, except `default`
- `&&` and `||`

This is the definition that [gocyclo](https://github.com/fzipp/gocyclo) uses. The default threshold of 10 is the limit that McCabe proposed.

### Cognitive complexity

Cognitive complexity follows the [SonarSource specification](https://www.sonarsource.com/resources/cognitive-complexity/) as [gocognit](https://github.com/uudashr/gocognit) applies it to Go:

- `if`, `switch`, `select`, `for`, and `range` each add 1 plus their nesting depth.
- `else if` and `else` each add 1, without a nesting part.
- The body of a function literal is one nesting level deeper.
- Each run of the same logical operator adds 1. `a && b && c` adds 1, and `a && b || c` adds 2.
- A labeled `break` or `continue` and a `goto` each add 1.
- A function that takes part in a recursion cycle inside its package adds 1 once, whether it calls itself or reaches itself through other functions.

For example, this function has a cognitive complexity of 3: 1 for the `for`, and 2 for the `if` because it is nested one level deep.

```go
func sumPositive(xs []int) int {
	total := 0
	for _, x := range xs {
		if x > 0 {
			total += x
		}
	}
	return total
}
```

The tests of calipers check that its cyclomatic and cognitive values equal those of gocyclo v0.6.0 and gocognit v1.3.0 for every function in the test fixture.

### LCOM4 (cohesion)

LCOM4 is measured for each named struct type that has methods. calipers builds a graph in which each method is a vertex, and joins two methods with an edge when either condition holds:

- Both access the same field of the type.
- One calls the other or refers to it as a method value.

LCOM4 is the number of connected components of the graph. A value of 1 means that the methods form one unit. A value of 2 or more means that the type has groups of methods that share no state, so it may be possible to split it.

Access through any value of the type counts, not only through the receiver. Access through an embedded field, including a promoted field or method, counts as access to the embedded field.

Applied without adjustment, LCOM4 reports many types that nobody would split. calipers therefore changes the graph in three ways:

| Rule | What it does | Why |
|---|---|---|
| Accessors | A method is removed when its body is one `return` statement that uses the type, or one assignment of a parameter to a field. A call to an accessor counts as a use of everything the accessor uses. A removed accessor still connects the methods that access its fields: `avail() int { return f.max - f.used }` connects the methods that use `max` with those that use `used`. | A method that only reads or sets state would otherwise form a component by itself, which gives a DTO one component per field. |
| Methods without fields | A connected component in which no method accesses a field is removed. | Such methods use none of the state of the type. An `Error()` method that returns a fixed string is an example. |
| Fields that create no edge | Access to a `sync.Mutex` or `sync.RWMutex` field creates no edge. `cohesion.noEdgeTypes` in the configuration file replaces this list. | When every method locks the same mutex, all methods would be connected, and a splittable type would be missed. |

A type with fewer than two methods left in the graph is not measured. The JSON output lists every removed method with the reason.

A type is splittable when at least two of its components have two or more methods. An LCOM4 above the threshold is a violation only when the type is splittable. The table shows the LCOM4 of every measured type and marks only the violations with `!`.

```go
type File struct {
	sections []Section
	closer   io.Closer
}

func (f *File) Section(name string) *Section { ... } // uses sections
func (f *File) Symbols() []Symbol            { ... } // uses sections
func (f *File) Close() error {
	err := f.closer.Close()
	f.closer = nil
	return err
}
```

This type has an LCOM4 of 2, and `Close` is a component of one method. Nobody would move `Close` to a type of its own, so calipers does not report the type. `cohesion.minComponentMethods` in the configuration file changes the required number of methods, and a value of 1 reports every type over the threshold.

### Coupling between packages

| Metric | Definition |
|---|---|
| Ca | Number of analyzed packages that import the package |
| Ce | Number of packages that the package imports, counted separately for internal and external packages |
| I (instability) | Ce (internal) / (Ca + Ce (internal)) |
| A (abstractness) | Number of interface types / number of named types declared at package level |
| D (distance) | \|A + I - 1\| |

A package is internal when it is one of the analyzed packages or lies in the main module. Standard-library and third-party packages are external. Instability uses only internal imports, because Ca cannot be observed for external packages and including their imports would push I toward 1.

I and D have no value for a package that has no internal imports and is imported by no analyzed package. A and D have no value for a package without named types.

Go code usually declares an interface in the package that uses it, so A does not always reflect how abstract a design is. For this reason D has no default threshold.

### CBO (coupling between types)

CBO is measured for each named type declared at package level. It is the number of distinct other named types that the type refers to in these places:

- the fields of a struct
- method signatures, including the methods of an interface type
- method bodies: the types named in the body and the types of its expressions
- the declaration itself, for a type such as `type IDs []ID`

A type inside a pointer, slice, array, channel, map, function type, or type argument is counted. Built-in types such as `int` and `error` are not. Types in internal and external packages are counted separately, and the threshold applies to the internal count.

## JSON output and fix plans

`-format json` prints every measurement and a list of violations. The `version` field is 1 and changes when the format changes incompatibly. Positions are paths relative to the working directory, followed by a line number.

An entry carries a fix plan only for a metric on which it exceeds the threshold.

A function over a complexity threshold lists each element that adds to the value. `nesting` is the part of `value` that comes from the nesting depth, and it disappears when an early return or an extracted function makes the code shallower.

```json
{
  "name": "Tangled",
  "package": "example.com/violations",
  "pos": "tangled.go:3",
  "cyclomatic": 12,
  "cognitive": 19,
  "increments": {
    "cognitive": [
      {"kind": "range", "pos": "tangled.go:5", "value": 1},
      {"kind": "range", "pos": "tangled.go:6", "value": 2, "nesting": 1},
      {"kind": "if", "pos": "tangled.go:7", "value": 3, "nesting": 2}
    ]
  }
}
```

`splittable` is present when LCOM4 is 2 or more. A splittable type over the LCOM4 threshold lists its connected components. Each component is a candidate for a separate type: its methods and the fields they use can move together. `sharedFields` lists the accessed fields that create no edge, such as a mutex, which every new type would need.

```json
{
  "name": "Mixed",
  "package": "example.com/violations",
  "pos": "types.go:9",
  "lcom4": 2,
  "splittable": true,
  "components": [
    {
      "methods": [
        {"name": "Increment", "pos": "types.go:14"},
        {"name": "Reset", "pos": "types.go:15"}
      ],
      "fields": ["count"]
    },
    {
      "methods": [
        {"name": "Rename", "pos": "types.go:16"},
        {"name": "Shout", "pos": "types.go:17"}
      ],
      "fields": ["name"]
    }
  ],
  "cbo": {"internal": 0, "external": 0}
}
```

A type over the CBO threshold lists the types it depends on with the places that refer to each one (`field`, `declaration`, `signature`, or `body`). A package over the instability or distance threshold lists the packages that import it and the packages it imports.

### Using calipers with a coding agent

Give the agent the JSON report and ask it to work through `violations`. Each violation names a target and a position, and the matching entry in `functions`, `types`, or `packages` holds the fix plan. For example:

```sh
calipers -format json ./... > calipers.json
```

Then ask the agent to read `calipers.json`, refactor the first violation by following its fix plan, and run the tests and calipers again.

## Limitations

- **Go version.** calipers reads the export data that the installed Go toolchain writes, through `golang.org/x/tools`. A calipers binary built with an older `golang.org/x/tools` cannot analyze code with a newer Go release and fails with an "export data version" error. Reinstalling calipers with a current `golang.org/x/tools` fixes this. This release uses v0.53.0, which was tested with Go 1.27.3.
- **Cohesion still needs judgment.** On the Go 1.27.3 standard library, calipers measures 885 structs. 59 have an LCOM4 of 2 or more, and calipers reports the 11 that are splittable. `net/textproto.Pipeline`, whose request methods and response methods share no field, is one of the 11. In the other 48, every extra component is a single method, for one of three reasons:
  - Another type in the same package reads or writes the field directly, as `crypto/tls.Conn` does with `halfConn.err`.
  - The type holds independent options and each method reads one of them, as in `testing/quick.Config`.
  - The methods are independent. `seen` and `seenLossy` of `internal/bisect.dedup` are two implementations with separate state. calipers reports such a type only when `cohesion.minComponentMethods` is 1.

  The first reason can also make a reported type a false positive, because calipers looks only at the methods of the type itself. Before splitting a type, check how the rest of the package uses the fields of each component.
- **Accessor rule.** Because single-`return` methods are removed from the graph, a type whose separate parts consist of such methods is not reported. A single-`return` method that uses every field, such as a `String` method, connects all of them.
- **Recursion.** Only recursion inside one package is detected.
- **Out of scope.** calipers analyzes Go only. It does not produce HTML reports or SARIF, does not limit analysis to a diff, and is not a `go vet` or golangci-lint plugin.

## Performance

On an Apple Silicon laptop with Go 1.27.3, `calipers -format json std` analyzes the standard library (381 packages and 18,970 functions) in 13.3 seconds on the first run and in 5.5 to 7.9 seconds on later runs, when the Go build cache already holds the export data.

## Development

```sh
go vet ./...
go test -race ./...
go -C tools/oracle test ./...
```

`tools/oracle` is a separate module that compares calipers with gocyclo and gocognit. It keeps the two tools out of the dependencies of calipers, which are limited to `golang.org/x/tools`.

### Examples

`examples/examples.json` pins one commit of each of three open-source projects: [spf13/cobra](https://github.com/spf13/cobra), [cli/cli](https://github.com/cli/cli), and [microsoft/typescript-go](https://github.com/microsoft/typescript-go). The test below fetches each commit, runs calipers on it, and compares a summary of the report with `examples/testdata/<name>.json`. The summary holds the number of packages, functions, and types, the number of violations of each metric, the types reported for LCOM4, and the five functions with the highest complexity.

```sh
go test -tags examples -timeout 30m ./examples/
```

The test needs network access, and it measures the code as built for `linux/amd64` so that the result does not depend on the machine. Set `CALIPERS_EXAMPLES_DIR` to a directory to keep the checkouts between runs. After a change that is meant to alter the results, add `-update` to rewrite the summaries, and review the difference before committing it.

The sources of the projects are not part of this repository. CI runs cobra and cli on every push, and all three once a week.

## License

[MIT](LICENSE)
