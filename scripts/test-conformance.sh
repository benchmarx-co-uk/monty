#!/usr/bin/env sh
set -eu

ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
TMP_RESULT=$(mktemp "${TMPDIR:-/tmp}/monty-native-result.XXXXXX")
TMP_WASM=$(mktemp "${TMPDIR:-/tmp}/monty-wasm-result.XXXXXX")
trap 'rm -f "$TMP_RESULT" "$TMP_WASM"' EXIT HUP INT TERM

cd "$ROOT"
go run ./cmd/monty run examples/shop-revenue.json >"$TMP_RESULT"
python3 - "$TMP_RESULT" tests/conformance/shop-revenue.expected.json <<'PY'
import json
import math
import sys

with open(sys.argv[1], "r", encoding="utf-8") as source:
    result = json.load(source)
with open(sys.argv[2], "r", encoding="utf-8") as source:
    expected = json.load(source)

summary = result["summaries"][expected["output"]]
histogram = result["histograms"][expected["output"]]
actual = {
    "count": result["count"],
    "output": expected["output"],
    "mean": summary["mean"],
    "variance": summary["variance"],
    "min": summary["min"],
    "max": summary["max"],
    "histogramBins": len(histogram["bins"]),
}
if actual["count"] != expected["count"] or actual["histogramBins"] != expected["histogramBins"]:
    raise SystemExit(f"conformance shape mismatch: {actual}")
for field in ("mean", "variance", "min", "max"):
    if math.isclose(actual[field], expected[field], rel_tol=0.0, abs_tol=1e-12):
        continue
    raise SystemExit(
        f"conformance mismatch for {field}: {actual[field]!r} "
        f"!= {expected[field]!r}"
    )
print("shop revenue native conformance passed")
PY

"$ROOT/scripts/build-wasm.sh"
node tests/conformance/run-wasm.mjs >"$TMP_WASM"
python3 - "$TMP_RESULT" "$TMP_WASM" <<'PY'
import json
import math
import sys

with open(sys.argv[1], encoding="utf-8") as source:
    native = json.load(source)
with open(sys.argv[2], encoding="utf-8") as source:
    wasm = json.load(source)

def compare(native, wasm, path="$"):
    if isinstance(native, dict) and isinstance(wasm, dict):
        if native.keys() != wasm.keys():
            raise SystemExit(f"{path}: object keys differ")
        for key in native:
            compare(native[key], wasm[key], f"{path}.{key}")
    elif isinstance(native, list) and isinstance(wasm, list):
        if len(native) != len(wasm):
            raise SystemExit(f"{path}: array lengths differ")
        for index, (left, right) in enumerate(zip(native, wasm)):
            compare(left, right, f"{path}[{index}]")
    elif type(native) is int and type(wasm) is int:
        if native != wasm:
            raise SystemExit(f"{path}: {native!r} != {wasm!r}")
    elif type(native) in (int, float) and type(wasm) in (int, float):
        if not (math.isfinite(native) and math.isfinite(wasm)
                and math.isclose(native, wasm, rel_tol=1e-12, abs_tol=1e-12)):
            raise SystemExit(f"{path}: {native!r} != {wasm!r}")
    elif type(native) is not type(wasm) or native != wasm:
        raise SystemExit(f"{path}: {native!r} != {wasm!r}")

compare(native, wasm)
print("shop revenue native/WASM conformance passed")
PY
TMP_DISTRIBUTIONS_NATIVE=$(mktemp)
TMP_DISTRIBUTIONS_WASM=$(mktemp)
trap 'rm -f "$TMP_RESULT" "$TMP_WASM" "$TMP_DISTRIBUTIONS_NATIVE" "$TMP_DISTRIBUTIONS_WASM"' EXIT HUP INT TERM
go run ./cmd/monty run tests/conformance/distributions.json >"$TMP_DISTRIBUTIONS_NATIVE"
node tests/conformance/run-wasm.mjs tests/conformance/distributions.json >"$TMP_DISTRIBUTIONS_WASM"
python3 - "$TMP_DISTRIBUTIONS_NATIVE" "$TMP_DISTRIBUTIONS_WASM" <<'PY'
import json
import math
import sys

native = json.load(open(sys.argv[1]))
wasm = json.load(open(sys.argv[2]))

if native["count"] != wasm["count"] or native["count"] != 64:
    raise SystemExit("distribution conformance count mismatch")
for name in ("measureBernoulli/value", "measureBinomial/value", "measurePoisson/value", "measureExponential/value"):
    if len(native["samples"][name]) != len(wasm["samples"][name]):
        raise SystemExit(f"distribution conformance sample length mismatch: {name}")
    for actual, expected in zip(native["samples"][name], wasm["samples"][name]):
        if actual != expected:
            raise SystemExit(f"distribution conformance mismatch: {name}: {actual} != {expected}")
for name in ("measureTriangular/value", "measureLognormal/value", "measureEquity/value", "measureRates/value", "measureBootstrapEstimate/value", "measureBootstrapLower/value", "measureBootstrapUpper/value"):
    if len(native["samples"][name]) != len(wasm["samples"][name]):
        raise SystemExit(f"distribution conformance sample length mismatch: {name}")
    for actual, expected in zip(native["samples"][name], wasm["samples"][name]):
        if not math.isclose(actual, expected, rel_tol=1e-12, abs_tol=1e-12):
            raise SystemExit(f"distribution conformance mismatch: {name}: {actual} != {expected}")
for name in ("measureEmpirical/value",):
    if len(native["samples"][name]) != len(wasm["samples"][name]):
        raise SystemExit(f"distribution conformance sample length mismatch: {name}")
    for actual, expected in zip(native["samples"][name], wasm["samples"][name]):
        if actual != expected:
            raise SystemExit(f"distribution conformance mismatch: {name}: {actual} != {expected}")
for name in ("measureBernoulli/value", "measureBinomial/value", "measurePoisson/value", "measureExponential/value", "measureTriangular/value", "measureLognormal/value", "measureEmpirical/value", "measureBootstrapEstimate/value", "measureBootstrapLower/value", "measureBootstrapUpper/value", "measureEquity/value", "measureRates/value"):
    native_summary = native["summaries"][name]
    wasm_summary = wasm["summaries"][name]
    if native_summary["count"] != 64 or native_summary["retained"] != 32:
        raise SystemExit(f"retention conformance mismatch: {name}: {native_summary}")
    if native_summary["quantileMethod"] != "linear-interpolation" or native_summary["quantileBasis"] != "retained-samples-capped":
        raise SystemExit(f"quantile metadata mismatch: {name}: {native_summary}")
    if native_summary["quantiles"].keys() != {"P10", "P50", "P90"}:
        raise SystemExit(f"custom percentile mismatch: {name}: {native_summary['quantiles']}")
    for percentile, native_value in native_summary["quantiles"].items():
        wasm_value = wasm_summary["quantiles"][percentile]
        if not math.isclose(native_value, wasm_value, rel_tol=1e-12, abs_tol=1e-12):
            raise SystemExit(f"quantile conformance mismatch: {name}.{percentile}: {native_value} != {wasm_value}")

bootstrap_estimate = native["summaries"]["measureBootstrapEstimate/value"]
bootstrap_lower = native["summaries"]["measureBootstrapLower/value"]
bootstrap_upper = native["summaries"]["measureBootstrapUpper/value"]
if not math.isclose(bootstrap_estimate["mean"], 2.5, rel_tol=0.0, abs_tol=1e-12):
    raise SystemExit(f"bootstrap known mean mismatch: {bootstrap_estimate['mean']}")
if bootstrap_lower["mean"] > bootstrap_estimate["mean"] or bootstrap_upper["mean"] < bootstrap_estimate["mean"]:
    raise SystemExit("bootstrap percentile interval does not contain the observed mean")

equity = native["samples"]["measureEquity/value"]
rates = native["samples"]["measureRates/value"]
n = len(equity)
mean_equity = sum(equity) / n
mean_rates = sum(rates) / n
covariance = sum((x - mean_equity) * (y - mean_rates) for x, y in zip(equity, rates)) / n
std_equity = math.sqrt(sum((x - mean_equity) ** 2 for x in equity) / n)
std_rates = math.sqrt(sum((y - mean_rates) ** 2 for y in rates) / n)
empirical_correlation = covariance / (std_equity * std_rates)
if not math.isclose(empirical_correlation, 0.75, rel_tol=0.0, abs_tol=0.20):
    raise SystemExit(f"correlatedNormal empirical correlation mismatch: {empirical_correlation}")
print("All distribution native/WASM conformance passed")
PY
TMP_PAIRED_SWEEP_NATIVE=$(mktemp)
TMP_PAIRED_SWEEP_WASM=$(mktemp)
trap 'rm -f "$TMP_RESULT" "$TMP_WASM" "$TMP_DISTRIBUTIONS_NATIVE" "$TMP_DISTRIBUTIONS_WASM" "$TMP_PAIRED_SWEEP_NATIVE" "$TMP_PAIRED_SWEEP_WASM"' EXIT HUP INT TERM
go run ./cmd/monty run tests/conformance/paired-sweep.json >"$TMP_PAIRED_SWEEP_NATIVE"
node tests/conformance/run-wasm.mjs tests/conformance/paired-sweep.json >"$TMP_PAIRED_SWEEP_WASM"
python3 - "$TMP_PAIRED_SWEEP_NATIVE" "$TMP_PAIRED_SWEEP_WASM" <<'PY'
import json
import math
import sys

native = json.load(open(sys.argv[1]))
wasm = json.load(open(sys.argv[2]))

if native["pairing"]["mode"] != "common-random-numbers":
    raise SystemExit("paired sweep mode mismatch")
if native["pairing"]["baselineScenarioId"] != "scenario-0001":
    raise SystemExit("paired sweep baseline mismatch")
if len(native["scenarios"]) != 4:
    raise SystemExit("paired sweep scenario count mismatch")

for left, right in zip(native["scenarios"], wasm["scenarios"]):
    if left["id"] != right["id"] or left["seed"] != right["seed"]:
        raise SystemExit("paired sweep scenario identity mismatch")
    left_difference = left.get("pairedDifferences", {}).get("measure/value")
    right_difference = right.get("pairedDifferences", {}).get("measure/value")
    if left_difference is not None:
        if not math.isclose(left_difference["mean"], right_difference["mean"], rel_tol=1e-12, abs_tol=1e-12):
            raise SystemExit("paired difference mean mismatch")
        if not math.isclose(left_difference["variance"], right_difference["variance"], rel_tol=1e-12, abs_tol=1e-12):
            raise SystemExit("paired difference variance mismatch")

baseline = native["scenarios"][0]
shifted = native["scenarios"][3]
shifted_difference = shifted["pairedDifferences"]["measure/value"]
if shifted_difference["count"] != 64:
    raise SystemExit("paired difference count mismatch")
if not math.isclose(shifted_difference["mean"], 10.0, rel_tol=1e-12, abs_tol=1e-12):
    raise SystemExit(f"paired difference mean mismatch: {shifted_difference['mean']}")
if not math.isclose(shifted_difference["variance"], 0.0, rel_tol=0.0, abs_tol=1e-12):
    raise SystemExit(f"paired difference variance mismatch: {shifted_difference['variance']}")
if baseline["seed"] != shifted["seed"]:
    raise SystemExit("paired scenarios did not use aligned master seed")
print("Paired sweep native/WASM conformance passed")
PY
TMP_PROCESSES_NATIVE=$(mktemp)
TMP_PROCESSES_WASM=$(mktemp)
trap 'rm -f "$TMP_RESULT" "$TMP_WASM" "$TMP_DISTRIBUTIONS_NATIVE" "$TMP_DISTRIBUTIONS_WASM" "$TMP_PAIRED_SWEEP_NATIVE" "$TMP_PAIRED_SWEEP_WASM" "$TMP_PROCESSES_NATIVE" "$TMP_PROCESSES_WASM"' EXIT HUP INT TERM
go run ./cmd/monty run tests/conformance/processes.json >"$TMP_PROCESSES_NATIVE"
node tests/conformance/run-wasm.mjs tests/conformance/processes.json >"$TMP_PROCESSES_WASM"
python3 - "$TMP_PROCESSES_NATIVE" "$TMP_PROCESSES_WASM" <<'PY'
import json
import math
import sys

native = json.load(open(sys.argv[1]))
wasm = json.load(open(sys.argv[2]))

for name in ("walk/value", "gbm/value", "ou/value"):
    left = native["timeSeries"][name]
    right = wasm["timeSeries"][name]
    if left["count"] != 4 or left["retained"] != 4 or left["capped"]:
        raise SystemExit(f"process path retention mismatch: {name}: {left}")
    if left["time"] != right["time"] or left["unit"] != "years" or right["unit"] != "years":
        raise SystemExit(f"process path grid mismatch: {name}")
    if len(left["paths"]) != 4:
        raise SystemExit(f"process path count mismatch: {name}")
    for left_path, right_path in zip(left["paths"], right["paths"]):
        if left_path["replication"] != right_path["replication"]:
            raise SystemExit(f"process replication mismatch: {name}")
        if len(left_path["values"]) != 5:
            raise SystemExit(f"process point count mismatch: {name}")
        for left_value, right_value in zip(left_path["values"], right_path["values"]):
            if not math.isclose(left_value, right_value, rel_tol=1e-12, abs_tol=1e-12):
                raise SystemExit(f"process native/WASM mismatch: {name}: {left_value} != {right_value}")
print("Process native/WASM conformance passed")
PY
TMP_PORTFOLIO_NATIVE=$(mktemp)
TMP_PORTFOLIO_WASM=$(mktemp)
trap 'rm -f "$TMP_RESULT" "$TMP_WASM" "$TMP_DISTRIBUTIONS_NATIVE" "$TMP_DISTRIBUTIONS_WASM" "$TMP_PAIRED_SWEEP_NATIVE" "$TMP_PAIRED_SWEEP_WASM" "$TMP_PROCESSES_NATIVE" "$TMP_PROCESSES_WASM" "$TMP_PORTFOLIO_NATIVE" "$TMP_PORTFOLIO_WASM"' EXIT HUP INT TERM
go run ./cmd/monty run examples/portfolio.json >"$TMP_PORTFOLIO_NATIVE"
node tests/conformance/run-wasm.mjs examples/portfolio.json >"$TMP_PORTFOLIO_WASM"
python3 - "$TMP_PORTFOLIO_NATIVE" "$TMP_PORTFOLIO_WASM" <<'PY'
import json
import math
import sys

native = json.load(open(sys.argv[1]))
wasm = json.load(open(sys.argv[2]))

if native["count"] != 4:
    raise SystemExit("portfolio conformance count mismatch")
summary = native["summaries"]["portfolio/value"]
if not math.isclose(summary["mean"], 2250.0, rel_tol=0.0, abs_tol=1e-12):
    raise SystemExit(f"portfolio known-value mismatch: {summary['mean']}")
drawdown_summary = native["summaries"]["portfolio/drawdown"]
if not math.isclose(drawdown_summary["mean"], 0.0, rel_tol=0.0, abs_tol=1e-12):
    raise SystemExit(f"portfolio known drawdown mismatch: {drawdown_summary['mean']}")
loss_summary = native["summaries"]["portfolio/loss"]
if not math.isclose(loss_summary["mean"], -1250.0, rel_tol=0.0, abs_tol=1e-12):
    raise SystemExit(f"portfolio known loss mismatch: {loss_summary['mean']}")
risk = native["valueAtRisk"]["portfolio/loss@confidence-95"]
if risk["horizon"] != 2 or risk["horizonUnit"] != "years" or risk["confidence"] != 95:
    raise SystemExit(f"portfolio VaR metadata mismatch: {risk}")
if not math.isclose(risk["value"], -1250.0, rel_tol=0.0, abs_tol=1e-12):
    raise SystemExit(f"portfolio VaR mismatch: {risk['value']}")
if native["valueAtRisk"] != wasm["valueAtRisk"]:
    raise SystemExit("portfolio VaR native/WASM mismatch")
for name in ("portfolio/value", "portfolio/drawdown", "portfolio/loss"):
    native_samples = native["samples"][name]
    wasm_samples = wasm["samples"][name]
    if len(native_samples) != len(wasm_samples):
        raise SystemExit("portfolio sample count mismatch")
    for left, right in zip(native_samples, wasm_samples):
        if not math.isclose(left, right, rel_tol=1e-12, abs_tol=1e-12):
            raise SystemExit("portfolio native/WASM mismatch")
left_path = native["timeSeries"]["portfolio/path"]
right_path = wasm["timeSeries"]["portfolio/path"]
if left_path["time"] != right_path["time"] or left_path["unit"] != "years":
    raise SystemExit("portfolio path grid mismatch")
for left, right in zip(left_path["paths"], right_path["paths"]):
    if left["values"] != right["values"]:
        raise SystemExit("portfolio path native/WASM mismatch")
    if left["values"] != [1000.0, 1500.0, 2250.0]:
        raise SystemExit(f"portfolio known path mismatch: {left['values']}")
print("Portfolio native/WASM conformance passed")
PY
TMP_STOCHASTIC_NATIVE=$(mktemp)
TMP_STOCHASTIC_NATIVE_REPEAT=$(mktemp)
TMP_STOCHASTIC_WASM=$(mktemp)
trap 'rm -f "$TMP_RESULT" "$TMP_WASM" "$TMP_DISTRIBUTIONS_NATIVE" "$TMP_DISTRIBUTIONS_WASM" "$TMP_PAIRED_SWEEP_NATIVE" "$TMP_PAIRED_SWEEP_WASM" "$TMP_PROCESSES_NATIVE" "$TMP_PROCESSES_WASM" "$TMP_PORTFOLIO_NATIVE" "$TMP_PORTFOLIO_WASM" "$TMP_STOCHASTIC_NATIVE" "$TMP_STOCHASTIC_NATIVE_REPEAT" "$TMP_STOCHASTIC_WASM"' EXIT HUP INT TERM
go run ./cmd/monty run tests/conformance/stochastic-discrete.json >"$TMP_STOCHASTIC_NATIVE"
go run ./cmd/monty run tests/conformance/stochastic-discrete.json >"$TMP_STOCHASTIC_NATIVE_REPEAT"
node tests/conformance/run-wasm.mjs tests/conformance/stochastic-discrete.json >"$TMP_STOCHASTIC_WASM"
python3 - "$TMP_STOCHASTIC_NATIVE" "$TMP_STOCHASTIC_NATIVE_REPEAT" "$TMP_STOCHASTIC_WASM" <<'PY'
import json
import math
import sys

native = json.load(open(sys.argv[1]))
native_repeat = json.load(open(sys.argv[2]))
wasm = json.load(open(sys.argv[3]))

if native != native_repeat:
    raise SystemExit("stochastic discrete native repeatability mismatch")
if native["count"] != 12:
    raise SystemExit(f"stochastic discrete count mismatch: {native['count']}")
if len(native["replications"]) != 3:
    raise SystemExit("stochastic discrete replication count mismatch")

def compare(left, right, path="$"):
    if isinstance(left, dict) and isinstance(right, dict):
        if left.keys() != right.keys():
            raise SystemExit(f"{path}: object keys differ")
        for key in left:
            compare(left[key], right[key], f"{path}.{key}")
    elif isinstance(left, list) and isinstance(right, list):
        if len(left) != len(right):
            raise SystemExit(f"{path}: array lengths differ")
        for index, (a, b) in enumerate(zip(left, right)):
            compare(a, b, f"{path}[{index}]")
    elif type(left) is int and type(right) is int:
        if left != right:
            raise SystemExit(f"{path}: {left!r} != {right!r}")
    elif type(left) in (int, float) and type(right) in (int, float):
        if not (math.isfinite(left) and math.isfinite(right)
                and math.isclose(left, right, rel_tol=1e-12, abs_tol=1e-12)):
            raise SystemExit(f"{path}: {left!r} != {right!r}")
    elif type(left) is not type(right) or left != right:
        raise SystemExit(f"{path}: {left!r} != {right!r}")

compare(native, wasm)
print("Stochastic discrete native/WASM conformance passed")
PY
TMP_OPTION_NATIVE=$(mktemp)
TMP_OPTION_WASM=$(mktemp)
trap 'rm -f "$TMP_RESULT" "$TMP_WASM" "$TMP_DISTRIBUTIONS_NATIVE" "$TMP_DISTRIBUTIONS_WASM" "$TMP_PAIRED_SWEEP_NATIVE" "$TMP_PAIRED_SWEEP_WASM" "$TMP_PROCESSES_NATIVE" "$TMP_PROCESSES_WASM" "$TMP_PORTFOLIO_NATIVE" "$TMP_PORTFOLIO_WASM" "$TMP_STOCHASTIC_NATIVE" "$TMP_STOCHASTIC_NATIVE_REPEAT" "$TMP_STOCHASTIC_WASM" "$TMP_OPTION_NATIVE" "$TMP_OPTION_WASM"' EXIT HUP INT TERM
go run ./cmd/monty run examples/european-option.json >"$TMP_OPTION_NATIVE"
node tests/conformance/run-wasm.mjs examples/european-option.json >"$TMP_OPTION_WASM"
python3 - "$TMP_OPTION_NATIVE" "$TMP_OPTION_WASM" <<'PY'
import json
import math
import sys

native = json.load(open(sys.argv[1]))
wasm = json.load(open(sys.argv[2]))

if native["count"] != 10000:
    raise SystemExit("European option conformance count mismatch")

def normal_cdf(value):
    return 0.5 * math.erfc(-value / math.sqrt(2))

def black_scholes_call(spot, strike, rate, maturity, volatility):
    d1 = (math.log(spot / strike) + (rate + 0.5 * volatility * volatility) * maturity) / (volatility * math.sqrt(maturity))
    d2 = d1 - volatility * math.sqrt(maturity)
    return spot * normal_cdf(d1) - strike * math.exp(-rate * maturity) * normal_cdf(d2)

call_want = black_scholes_call(100, 100, 0.05, 1, 0.2)
call_got = native["summaries"]["call/value"]["mean"]
put_want = call_want - 100 + 100 * math.exp(-0.05)
put_got = native["summaries"]["put/value"]["mean"]
if abs(call_got - call_want) > 0.35:
    raise SystemExit(f"European call Monte Carlo mismatch: {call_got} != {call_want}")
if abs(put_got - put_want) > 0.35:
    raise SystemExit(f"European put Monte Carlo mismatch: {put_got} != {put_want}")

for name in ("call/value", "put/value"):
    left = native["samples"][name]
    right = wasm["samples"][name]
    if len(left) != len(right):
        raise SystemExit(f"European option sample count mismatch: {name}")
    for actual, expected in zip(left, right):
        if not math.isclose(actual, expected, rel_tol=1e-12, abs_tol=1e-12):
            raise SystemExit(f"European option native/WASM mismatch: {name}")
print("European option native/WASM conformance passed")
PY
go test ./internal/runtime/protocol ./cmd/monty
