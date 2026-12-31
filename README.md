# Monty / MIMIC

Monty is a reproducible numerical and, in later milestones, discrete-event simulation engine. MIMIC is the browser-based visual modelling workbench.

The implementation follows the canonical specification and task tracker in [`docs/spec.md`](docs/spec.md).

## Prerequisites

- GNU Make
- Go 1.27 or later
- Node.js 22.7 or later (frontend tests)
- Python 3 (local server and existing conformance checks)
- Wails v2.17.2 or later (optional desktop build)

## Common commands

```sh
make                 # List available targets
make build           # Build ./monty and the browser WASM assets
make build-desktop   # Build the native Wails desktop application
make test            # Run Go and frontend tests
make serve           # Build WASM and serve the app at http://127.0.0.1:8000/
make run-example     # Run the shop revenue example
make conformance     # Compare the native and WASM shop results
```

Run `make help` for individual build and test targets. To choose another
port, use `make serve PORT=8080`.

The canonical correlated portfolio example is `examples/portfolio.json`.
It can request empirical portfolio-loss VaR with an experiment `valueAtRisk`
entry specifying `output`, `confidence`, and `horizon`. Loss is
`initialValue - terminalValue`, positive values represent losses, and VaR uses
linear interpolation over retained loss samples; JSON and CSV preserve the
confidence, horizon, method, sign convention and observed/retained counts.
It can also request empirical expected shortfall with an experiment
`expectedShortfall` entry specifying the same fields. Expected shortfall is
the mean loss at or above the interpolated empirical VaR threshold; ties are
included and tail/sample counts are reported. It uses retained samples and
does not claim a confidence interval or sampling uncertainty.

The canonical discounted-cash-flow example is `examples/discounted-cash-flow.json`.
It uses bounded paired `times` and `amounts` arrays in years and a decimal annual
discount rate. `"annual"` compounding discounts each amount by
`(1 + discountRate) ^ time`; `"continuous"` compounding uses
`exp(-discountRate * time)`. A zero rate sums the dated amounts without
discounting.

The canonical European-option example is `examples/european-option.json`.
It simulates call and put terminal spots under risk-neutral geometric Brownian
motion using spot, strike, maturity, risk-free rate, dividend yield and
volatility. `"continuous"` discounting uses `exp(-riskFreeRate*maturity)`;
`"annual"` discounting uses `(1+riskFreeRate)^maturity`. The put-call
assumptions and analytic benchmark are descriptive of a single maturity and
do not imply an exercise schedule or path-dependent payoff.

The canonical inventory example is `examples/inventory-stockout.json`.
It models a bounded periodic stock balance with seeded demand, replenishment
lead time and continuous-review reorder policy. Unfilled demand is lost;
`stockout` is 0/1 per replication and its Monte Carlo mean is the stockout
probability. The example reports ending stock and the retained stock balance.

The staffing example is `examples/staffing-capacity.json`. It is a fixed
capacity baseline for separate scenario runs; change the resource pool capacity
to compare staffing levels. Discrete-event sweep configuration remains
unsupported. Each run reports per-replication capacity, throughput and
utilisation plus replication-mean wait summaries with independent-replication
uncertainty.

The supply-chain example is `examples/supply-chain-delays.json`. It routes
orders through supplier, factory and delivery stages with seeded Poisson and
Exponential durations. Set `experiment.deadline` to a non-negative integer in
the configured time unit. Results report completed-entity lead times and the
strict probability that lead time exceeds the deadline.

The project-completion example is `examples/project-completion-risk.json`.
It sums fixed and triangular task-duration estimates across explicit Add-node
dependencies. The `experiment.thresholds` entry reports the strict probability
that the project exceeds its 12-day deadline, and a fixed-task known-duration
fixture provides an exact 12-day boundary check.

The component-reliability example is `examples/component-reliability.json`.
Failure arrivals are repaired for 10 hours by one repair crew over an explicit
200-hour observation horizon. Availability is uptime divided by the horizon,
where uptime is horizon minus time-weighted repair downtime; JSON reports
per-replication uptime, downtime and availability. The example also includes
one scheduled 10-hour maintenance window; JSON distinguishes failure,
maintenance and combined downtime, with overlapping intervals counted once.

The sampling-distribution example is `examples/sampling-distribution.json`.
It represents a Bernoulli population with probability 0.5, draws 30 trials per
replication, and measures the sample proportion (the binomial count divided by
30). The 1,000 seeded replications demonstrate the Monte Carlo distribution of
the sample mean for this population: its theoretical mean is 0.5 and its
theoretical variance is `0.5 * 0.5 / 30`.

The statistical-power example is `examples/statistical-power.json`. It
documents a two-sided one-proportion z-test with null probability 0.5,
alternative probability 0.6, sample size 100 and significance 0.05. Each
replication emits a 0/1 rejection result; the measured mean estimates power,
and the existing threshold summary reports rejection count, probability and
binomial-Wald uncertainty.

The hypothesis-test behavior example is `examples/hypothesis-test-behavior.json`.
Its common-random sweep compares the null model (alternative probability 0.5)
with moderate (0.6) and strong (0.8) alternatives using a two-sided
one-proportion z-test, sample size 100 and significance 0.05. Rejecting the
null in the null scenario is Type I error; failing to reject in an alternative
scenario is Type II error. The rejection threshold is descriptive Monte Carlo
output with binomial-Wald uncertainty, not a single simulated p-value or proof.

The conformance script checks native shop summary values against the golden
fixture using an absolute tolerance of 1e-12, then executes the WASM protocol
bridge in Node.js and compares the complete result with native output. Object
keys, array lengths, integers and non-numeric values must match exactly;
floating-point values use relative and absolute tolerances of 1e-12. The
browser worker has no simulation backend dependency.

The checkout example runs in the CLI, browser and desktop through graph-routed
discrete-event execution. The workbench supports the canonical graph subset:
one each of arrival, queue, resource pool and service, with the validated
acquire/release route and no mixed numerical nodes or parameter sweeps.
Unsupported structures report terminal errors. The expandable Results panel
below the canvas shows wait statistics and distributions, paginated replication
summaries and event traces, and numerical-output distributions. Charts use
available samples; numerical histogram counts can cover fewer observations
than the total when sample retention is capped. JSON exports include event traces.
The panel uses the vendored WDS assets in `web/wds/`; update them from the
canonical WDS repository rather than editing the copy.
The workbench currently uses a light theme independently of saved WDS or OS
theme preferences; it does not change those preferences.

Select a node and choose **Inspect node and schemas** to see its current
configuration, input and output contracts, field requirements, illustrative
values and expandable JSON schemas. Event entities represent items such as
checkout customers; their IDs are scoped to a replication. Schemas currently
come from the editor's descriptors; the engine is the final authority.
Inspecting a schema does not change how ports are connected.
Select a graph edge to open a read-only connection inspector showing the
source and target ports, both engine-owned schemas and the resolved JSON
Pointer selector for object-to-scalar wiring.
Use **Inspect model structure** in the inspector to review model identity,
experiment fields, sweep metadata and supported submodel definitions. Editing
model or submodel structure remains identified as unsupported when the
workbench does not provide an editor for that information.

The component palette groups numerical and event components. Click a labeled
icon to add a node at the canvas center, or drag it to a specific position.
Canvas nodes show the same icons alongside their component names and IDs.
Registry categories organize palette sections as numerical basics, probability
distributions, stochastic processes, quantitative finance, business and
operations, and discrete event modeling.

Set the optional experiment time unit in the workbench or as `timeUnit` in the
model's `experiment` object. The checkout example uses minutes; models without
a unit display generic time units. The label applies to arrival intervals,
service durations and wait times; variance uses squared units. Changing the
label does not convert values. Wait counts cover all replications, and displayed
statistics are rounded while JSON and CSV exports retain their full precision.
Discrete JSON results include the configured time unit; CSV includes a unit
column. Numerical outputs are not assigned time units.

Time-series path results show retained process samples over the configured time grid.
The chart labels the time unit, indicates retained versus total paths, and displays mean,
minimum and maximum at each time across retained paths. The results table and JSON/CSV
exports preserve the available bounded paths and time values.

To try trajectory charts, add a Random Walk node and run it, or import
`examples/trajectories.json`. Adding a path-producing node enables a time-series grid
with start 0, step 1, horizon 30, unit `steps`, 100 retained paths and a 1,000-point
limit. Edit these settings in **Time-series grid**; they are saved as the top-level
`timeSeries` object in model JSON. Imported grids and correlation definitions are
preserved. When a result contains paths, enter an
optional threshold and choose at-or-below or at-or-above to highlight paths and their
first recorded crossing. The displayed rate uses complete retained paths, not all
replications when retention is capped, and checks only recorded grid points. The chart
draws at most 100 paths and 500 points per path; the rate uses all retained points.
Threshold controls do not change the simulation or its exported data.

Set **Simulation decimal places** in the inspector to override result display
precision for a model; it is saved as `experiment.decimalPlaces` in model JSON.
Leave it blank to use **Application default decimal places**, saved on this device
and initially 3. Values from 0 through 12 are supported. Result numbers are
displayed with up to that many decimal places; very small nonzero values use
scientific notation. Counts stay whole, and calculations and downloaded JSON/CSV
results keep full precision.

An experiment can request configurable percentiles with `percentiles` (levels
from 0 to 100) and bound retained scalar samples with `maxSamples` (up to
10,000,000). Omitted settings preserve P25/P50/P75/P95 and the 1,000,000
sample default. Result summaries identify linear-interpolation percentiles,
observed versus retained counts and whether retention was capped.
The Results panel and CSV export also identify configured threshold counts,
probabilities and Wald 95% uncertainty, normal or Student-t mean intervals,
sample sizes and quantile methods; JSON exports retain the complete result
payload without reconstructing unretained samples.

Numerical sweep results compare scenario parameters and scalar output summaries
side by side. Common-random-number sweeps identify the baseline and show
baseline-relative paired differences with uncertainty; independent sweeps
remain explicitly labeled. Existing per-scenario results remain available, and
JSON or CSV exports preserve the sweep payload and comparison data.

If a previously opened workbench still shows an empty Results panel after an
update, hard-refresh the page (or restart the desktop app) to load the latest
frontend assets. When changing the results module, update its versioned URL
in `web/js/main.js` and the entry-point URL in `web/index.html`.
