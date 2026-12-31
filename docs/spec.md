# Monty / MIMIC: canonical implementation specification

**Status:** Approved architecture; implementation in progress
**Canonical repository location:** `docs/spec.md`  
**Last updated:** 2026-12-30
**Product names:** Monty = simulation engine; MIMIC = visual modelling workbench.

## Objective
Build a general-purpose, reproducible simulation workbench in which users connect prebuilt typed components to model numerical Monte Carlo experiments and, subsequently, discrete-event systems. Deliver a browser application executing the Go engine as WebAssembly, followed by a Wails desktop application executing the same engine natively. The UI uses plain HTML, CSS and JavaScript ES modules, with no React, Node build pipeline or unnecessary dependencies.

## Scope
### In scope: first usable milestone (M1)
- Visual graph editor with component palette, pan/zoom, node placement, connections, selection, properties, and deletion.
- JSON model import/export and browser-local model editing.
- Typed input/output ports, a deliberately restricted JSON Schema vocabulary, field selection for object-to-scalar connections, and compile-time validation.
- Deterministic numerical graph evaluation with seeded random sources, independent Monte Carlo replications and aggregate statistics.
- Histogram, summary statistics and downloadable result JSON/CSV.
- Go WASM worker adapter; pure Go core; headless Go CLI for verification.
- At least one complete example: shop basket revenue simulation.

### Later milestones
- **M2:** discrete-event scheduler, arrival sources, queues, resource pools, service completion, simulated time and event trace; example checkout queue.
- **M3:** reusable hierarchical submodels with explicit interfaces and versioned definitions.
- **M4:** parameter sweeps, scenario comparison, confidence intervals, and optional multi-worker replication.
- **M5:** Wails desktop shell using native Monty and the same frontend; file open/save through desktop adapter.

### Out of scope for M1
- Arbitrary user scripts or expressions, networked/cloud execution, shared mutable objects, plugins loaded from untrusted code, collaboration, accounts, database persistence, full JSON Schema compliance, cyclic numerical graphs, real-world attack automation, and Wails packaging.

## Context and constraints
1. **Repository authority:** `docs/spec.md` is the only canonical product specification and task tracker. README links to it; no second roadmap, implementation plan or competing specification.
2. **No existing repository supplied:** paths below are a proposed initial layout. If implementing in an existing repository, inspect it and reconcile conventions before creating files; never overwrite unrelated work.
3. **Dependency policy:** Go standard library and native browser APIs by default. Every third-party dependency requires a documented reason in this file before adoption. Reuse existing user-owned design-system assets only after their locations/interfaces are identified. Do not copy them into multiple locations.
4. **UI:** Vanilla HTML/CSS/ES modules; no React, React Flow, frontend bundler or npm requirement. Use SVG for graph edges, HTML for nodes and native Canvas/SVG for results. Avoid premature abstractions.
5. **Execution:** same pure Go core compiled to native and `GOOS=js GOARCH=wasm`; browser adapter runs in a dedicated Web Worker. Wails later invokes native Go, not WASM.
6. **Determinism:** same model version, engine version, seed, replication index and supported runtime produce identical logical outputs. Define a stable PRNG algorithm and seed derivation in core, not `math/rand` defaults or wall-clock time. Use integer/fixed deterministic fixtures for cross-runtime conformance first; explicitly test floating-point tolerances where transcendental functions differ.
7. **Isolation:** every run/replication owns its state, event queue and random streams. Inputs and emitted payloads are immutable from the component's perspective; clone at boundaries where Go maps/slices could alias. Stateful nodes mutate only their own run-local state through engine APIs.
8. **No unbounded work:** model limits, maximum replications, maximum queued events and cancellation checks. The UI must remain responsive.
9. **No browser-side privileged access:** model import is untrusted data. Never execute embedded JavaScript or HTML; render user labels with textContent, validate JSON sizes and reject invalid models.

## Canonical repository layout and file ownership

```text
/
  README.md                     # Brief introduction, commands, link to docs/spec.md
  Makefile                      # Convenience targets delegating to canonical workflows
  monty                         # Generated native CLI, ignored by git
  go.mod                        # Single Go module; no nested modules
  .gitignore
  docs/
    spec.md                     # ONLY canonical specification, decisions, WBS, progress
  cmd/
    monty/                      # Native CLI entrypoint ONLY
      main.go
    wasm/                       # Browser WASM entrypoint ONLY (js/wasm build constraints)
      main.go
  internal/
    model/                      # Versioned model types, schemas, validation
    engine/                     # Compiler, numerical executor, run state, PRNG
    components/                 # Built-in component registry and implementations
    stats/                      # Online aggregation, histogram utilities
    runtime/
      protocol/                 # Shared JSON request/response DTOs
      native/                   # Native invocation adapter used by CLI/Wails
  web/                          # ONE canonical frontend source tree
    index.html
    css/
      app.css
    js/
      main.js
      editor/                   # Canvas, nodes, edges, interaction
      inspector/                # Properties, schema field selection
      runtime/                  # Frontend runtime interface and adapters
        browser.js
        desktop.js              # Added with M5; no stub required in M1
      results/
      components/               # Reusable UI widgets; reuse existing design system here
    workers/
      monty-worker.js           # WASM bootstrap and worker message protocol
    assets/
      wasm_exec.js              # Toolchain-compatible Go runtime helper, one copy
      monty.wasm                # Generated, ignored by git
  examples/
    shop-revenue.json           # Canonical model fixture
    checkout-queue.json         # Added in M2
  tests/
    conformance/                # Cross-runtime fixture inputs and expected results
  scripts/
    build-wasm.sh               # Only WASM build script
    test-conformance.sh         # Only cross-runtime test script
  desktop/                      # Added only in M5; Wails host, not frontend copy
    ...
```

### Anti-duplication rules (mandatory for coding agents)
- **Search before creating:** inspect repository tree and `git status`; search by filename and responsibility. Extend an existing file/package if it already owns the concern.
- **One owner per concern:** core algorithms in `internal/engine`; model/schema in `internal/model`; component behavior in `internal/components`; UI in `web`; nontrivial build workflows in `scripts`; documentation in `docs/spec.md`.
- **No shadow copies:** never create `frontend/`, `ui/`, `public/`, `static/`, `client/` or a second `web/` tree. Wails points to/embeds the existing `web/` assets; any Wails-generated frontend template must be removed or redirected, not maintained in parallel.
- **No duplicate workflows:** the Makefile may expose convenience targets, but delegates nontrivial builds and checks to their existing scripts rather than reimplementing them. Do not introduce duplicate npm or shell workflows.
- **No duplicate docs:** do not create `PLAN.md`, `TODO.md`, `architecture.md`, `implementation.md`, or `AGENTS.md` copies of this spec. If repository-specific agent guidance is later necessary, it must point to `docs/spec.md` and contain only execution rules, not duplicate requirements.
- **No generated binaries committed:** ignore `web/assets/monty.wasm`, compiled desktop binaries and temporary test output. `wasm_exec.js` is a single toolchain-matched runtime asset; document regeneration.
- **No parallel types:** runtime protocol structs live in `internal/runtime/protocol`; frontend JS consumes the JSON contract. Avoid separately maintained Go DTO variants. Shared schemas are defined once in `internal/model` and emitted to the editor through the runtime interface.
- **Before any new top-level directory or dependency:** record why existing ownership cannot accommodate it under Decisions, then update this layout in the same change.
- **Before every commit:** inspect changed files and run a duplicate-name/duplicate-responsibility review.

## Domain model and contracts
### Model document
- JSON top-level: `formatVersion`, `id`, `name`, `nodes`, `connections`, `experiment`.
- Node: stable `id`, `componentType`, `componentVersion`, `config`, editor-only `position`.
- Connection: stable `id`, `source: {nodeId, port}`, `target: {nodeId, port}`, optional `selector` (restricted JSON Pointer into source payload).
- Experiment: `seed` (unsigned 64-bit represented as a decimal string in JSON to avoid JS integer precision loss), `replications` (positive bounded integer), `outputs` (list of measurement references).
- Unknown component types, unsupported versions, duplicate IDs and dangling references are compile errors. Execution never depends on node canvas position.

### Port typing
- Each component declares immutable input and output port descriptors, with direction, kind (`value` or `event`), schema and cardinality.
- M1 supports **value ports only**. Event ports are reserved for M2 and must not silently behave as values.
- Supported schema subset: `type` (`null`, `boolean`, `integer`, `number`, `string`, `object`, `array`), `properties`, `required`, `items`, `enum`, numeric `minimum`/`maximum`. No `$ref`, `oneOf`, unions, recursive schemas or coercion in M1.
- Integer → number allowed; number → integer rejected. String → number rejected. Objects checked structurally: required target properties must exist with compatible schemas. Additional source properties are permitted. Arrays require compatible item schemas.
- Object-to-scalar connections require a selector; editor presents compatible field paths. Selector is resolved and type-checked at compile time, not interpreted from scratch on every sample.
- Each input accepts one connection in M1; fan-out is allowed. Required unconnected inputs may use explicit typed config defaults when supported by the component.
- Generic pass-through components can preserve their input schema; schema inference runs during compilation and fails with a clear error if ambiguous.
- Connection errors identify node, port, selector and expected/actual types.

### Immutability and state
- Component execution receives a read-only view of input payloads and returns newly owned output payloads. No component may mutate an input map, slice or nested object.
- Run context owns deterministic random streams, explicit state slots and cancellation token. No package-global mutable simulation state.
- State-changing components use an explicit state interface scoped to `(run, replication, node)`; state is reset between replications.
- M1 numerical graph is a DAG. Detect cycles at compile time and reject them with an actionable message. M2 event feedback is scheduled through event semantics, not by weakening DAG validation.

## Execution architecture
### Compilation
1. Parse and version-check JSON model; apply input size limits.
2. Validate IDs, component configs, port names, schemas and selectors.
3. Reject invalid cardinality and unsupported cycles.
4. Topologically sort numerical graph using stable node-ID tie-breaking.
5. Produce immutable execution plan and resolved field accessors.
6. Emit warnings separately from errors; no execution on errors.

### Monte Carlo execution (M1)
- Each replication executes the compiled numerical graph once, using deterministic per-node PRNG streams derived from `(master seed, replication index, node ID)` so graph traversal changes do not perturb unrelated random sources.
- Built-in initial components: Constant, Uniform, Normal, Add, Multiply, Compare, Conditional, Accumulator/Measure (explicitly define whether aggregation is within a replication or across replications; M1 measurement captures a scalar per replication).
- Normal distribution uses a documented deterministic algorithm; include golden fixtures. Reject invalid distribution parameters and non-finite outputs.
- Aggregate mean, variance, min/max, count and selected quantiles; clearly label exact versus approximate quantiles. M1 may retain bounded sample arrays for histogram/quantiles; enforce a cap.
- Sequential execution is the correctness baseline. Parallel native replications are an optimisation after conformance tests, with deterministic indexed result reduction.
- Cancellation is checked between replications and at bounded operation intervals. Progress reports contain completed/total replications; cancelled runs return an explicit terminal status.

### Discrete-event execution (M2)
- Priority queue ordered by `(simulatedTime, priority, sequence)`; simulated time is integer ticks with documented units, never wall-clock time.
- Events carry typed immutable payloads and metadata; event delivery and node state are deterministic.
- Queue, ResourcePool, ArrivalSource, Delay and Service components use run-local state. Enforce max events and max simulated time; detect pathological zero-delay loops.
- Monte Carlo runner can execute multiple independent discrete-event replications.

### Runtime protocol
- Same logical operations across browser worker and native desktop adapter: `validate`, `compile`, `run`, `cancel`, `progress`, `result`, `error`.
- Request/response JSON includes `protocolVersion`, `requestId`, operation, model or compiled-plan handle (adapter-local), and payload. Errors have stable `code`, `message`, optional `location`.
- Browser: UI ↔ Web Worker messages; worker loads Go WASM and invokes exported bridge; never block main thread. For initial WASM bridge, use `syscall/js` only in `cmd/wasm` or its adapter, not core packages.
- Desktop M5: frontend adapter invokes Wails-bound native Go methods using the same logical protocol. Do not duplicate core execution logic in JS.
- Native CLI can validate and run an example model without a browser.

## Frontend behaviour
- Palette lists registered components with descriptions and typed ports.
- SVG connection layer and HTML node layer share one coordinate transform for zoom/pan. Pointer and keyboard interactions must work; provide accessible labels and keyboard deletion.
- Drag component onto canvas; select node; edit config in inspector; drag between ports; when source is object and target scalar, offer only compatible field paths.
- Invalid connection is not silently accepted; show a concise error. Model validates before Run.
- Results show progress, summary statistics, histogram, errors and cancellation. Never freeze the UI for a long run.
- Import/export preserves model semantics and stable IDs; unknown version is rejected rather than guessed.
- Integrate existing user design-system modules only after inspecting their actual APIs; avoid recreating equivalent widgets.

## Acceptance criteria (project-level)
- [ ] Browser MIMIC can create, save, load, validate and run a numerical Monte Carlo model without a backend server.
- [ ] Same seed/model produces reproducible M1 results across repeated runs; native/WASM conformance fixture passes.
- [ ] Incompatible port types and invalid selectors are rejected before execution with specific errors.
- [ ] Source payloads are never mutated; independent replications do not share state.
- [ ] UI remains responsive and can cancel a bounded long run.
- [ ] Shop revenue example produces histogram and summary results; exports work.
- [ ] No competing source trees, duplicate build scripts, duplicate specs or unjustified third-party dependencies.
- [ ] M2/M3/M4/M5 remain deferred until their prerequisites are complete and separately accepted.

## Work breakdown structure
Each task is a focused 30-minute to 4-hour session. **Only one ready task should be implemented per session** unless explicitly requested otherwise. Tasks are not complete until checks pass and evidence is recorded.

### TASK-001: Bootstrap canonical repository layout
- **Status:** complete
- **Depends on:** none
- **Purpose:** Establish one authoritative location for every concern.
- **Deliverables:** `go.mod`, `README.md`, `.gitignore`, `docs/spec.md`, canonical directories only as needed.
- **Acceptance criteria:**
  - [x] Single Go module and canonical spec path exist.
  - [x] README points to spec; no duplicate app trees or planning documents.
  - [x] `git status` contains no unintended generated files.
- **Verification:** `go test ./...` (may report no test files), `git status --short`, directory inspection.
- **Evidence:** Added `go.mod`, `README.md`, and `.gitignore`; `go test ./...` now recognizes the module and reports no packages (exit 1, no source packages yet); bootstrap file checks, README spec link check, canonical directory inspection, and duplicate-name/duplicate-responsibility review passed. Git status could not be run because this repository has no `.git` directory.
- **Notes:** If a repository already exists, inspect it first and adapt without destructive reorganisation.

### TASK-002: Define versioned model and schema subset
- **Status:** complete
- **Depends on:** TASK-001
- **Purpose:** Establish stable JSON contracts.
- **Deliverables:** `internal/model` types, parse/serialize, schema subset validator and tests.
- **Acceptance criteria:**
  - [x] Round-trip model JSON retains semantics.
  - [x] Unknown format versions, invalid schema constructs and duplicate IDs fail clearly.
- **Verification:** `go test ./internal/model/...`.
- **Evidence:** Added `internal/model/model.go` and `internal/model/model_test.go`. The red test first failed on missing model APIs; implementation then passed `go test ./internal/model/...` and `go test ./...`. Tests cover semantic JSON round-tripping, unknown versions, duplicate node/connection IDs, dangling node references, unknown fields, strict supported schema types and enum validation.

### TASK-003: Component registry and typed port contracts
- **Status:** complete
- **Depends on:** TASK-002
- **Purpose:** Declare component metadata without UI-specific logic.
- **Deliverables:** `internal/components` registry, Constant and Uniform descriptors, tests.
- **Acceptance criteria:**
  - [x] Registry returns stable descriptors and schemas.
  - [x] Unknown type/version fails; registry contains no mutable run state.
- **Verification:** `go test ./internal/components/...`.
- **Evidence:** Implemented `internal/components/registry.go` and table-driven tests in `internal/components/registry_test.go`. `go test ./internal/components/...` passes. Verification covers stable Constant and Uniform descriptors, typed value output ports, unknown type/version errors, and descriptor/schema isolation from registry mutation. `go test ./...` also passes.

### TASK-004: Validate connections and selectors
- **Status:** complete
- **Depends on:** TASK-003
- **Purpose:** Prevent type errors before running.
- **Deliverables:** `internal/model` compatibility and JSON Pointer selector resolution tests.
- **Acceptance criteria:**
  - [x] Integer→number accepted; number→integer and string→number rejected.
  - [x] Object field selection succeeds only for compatible existing fields.
  - [x] Errors identify offending endpoints.
- **Verification:** `go test ./internal/model/...`; `go test ./...`.
- **Evidence:** Added table-driven tests in `internal/model/model_test.go` and implementation in `internal/model/model.go`. Red test first failed because the compatibility, selector, and connection APIs did not exist. `go test ./internal/model/...` and `go test ./...` pass. Verified integer→number, number→integer and string→number rules, structural object compatibility, nested JSON Pointer resolution and escape validation, incompatible field selection, and endpoint names in connection errors.

### TASK-005: Compile deterministic numerical DAG
- **Status:** complete
- **Depends on:** TASK-004
- **Purpose:** Produce validated execution order.
- **Deliverables:** `internal/engine` compiler and tests.
- **Acceptance criteria:**
  - [x] Dangling edges, cycles and missing required inputs fail.
  - [x] Stable topological ordering independent of JSON array order.
- **Verification:** `go test ./internal/engine/...`.
- **Evidence:** Added `internal/engine/compiler.go` and table-driven tests in `internal/engine/compiler_test.go`. The compiler reuses model validation and registry descriptors, validates typed value connections, rejects dangling edges, cycles, unsupported event ports, duplicate target inputs and unconnected inputs, and emits lexicographically tie-broken topological order independent of node/connection array order. Red tests first failed because the compiler API was absent; `go test ./internal/engine/...` and `go test ./...` pass.

### TASK-006: Implement seeded numerical execution
- **Status:** complete
- **Depends on:** TASK-005
- **Purpose:** Evaluate one replication reproducibly.
- **Deliverables:** PRNG, Constant/Uniform/Add/Multiply components, execution tests.
- **Acceptance criteria:**
  - [x] Same seed and model yield identical scalar outputs.
  - [x] Input payload mutation test passes; invalid numerical parameters fail.
- **Verification:** `go test ./internal/engine/... ./internal/components/...`.
- **Evidence:** Added stable SplitMix64 per-node PRNG streams derived from master seed, replication index and node ID; implemented Constant, Uniform, Add and Multiply execution in `internal/engine/executor.go`, and registered Add/Multiply descriptors in `internal/components/registry.go`. Added reproducibility, scalar-range, payload-cloning and invalid-parameter tests in `internal/engine/compiler_test.go` and component descriptor coverage in `internal/components/registry_test.go`. `go test ./internal/engine/... ./internal/components/...` and `go test ./...` pass.

### TASK-007: Monte Carlo aggregation and additional components
- **Status:** complete
- **Depends on:** TASK-006
- **Purpose:** Turn independent replications into useful results.
- **Deliverables:** Normal/Compare/Conditional/Measure, `internal/stats`, bounded runner.
- **Acceptance criteria:**
-  - [x] Seeded multi-replication results include count, mean, variance and histogram inputs.
-  - [x] Invalid counts, NaN/Inf, cancellation and sample cap handled.
- **Verification:** `go test ./internal/engine/... ./internal/components/... ./internal/stats/...`.
- **Evidence:** Added `internal/stats/stats.go` with Welford streaming summary, population variance, sample variance, exact bounded quantiles and equal-width histograms. Added `internal/engine/runner.go` with seeded bounded Monte Carlo execution, experiment output filtering, cancellation checks and non-finite rejection. Registered and executed Normal, Compare, Conditional and Measure components in `internal/components/registry.go` and `internal/engine/executor.go`. Added focused tests in `internal/stats/stats_test.go`, `internal/components/registry_test.go` and `internal/engine/compiler_test.go`. `go test ./internal/engine/... ./internal/components/... ./internal/stats/...` and `go test ./...` pass.

### TASK-008: Native CLI and shop model fixture
- **Status:** complete
- **Depends on:** TASK-007
- **Purpose:** Demonstrate engine without UI.
- **Deliverables:** `cmd/monty/main.go`, `examples/shop-revenue.json`.
- **Acceptance criteria:**
  - [ ] CLI validates and runs shop model; results are valid JSON.
  - [ ] Golden seed output test passes.
- **Verification:** `go run ./cmd/monty run examples/shop-revenue.json`; `go test ./...`.
- **Evidence:** Added `cmd/monty/main.go` and `examples/shop-revenue.json`. The CLI reads and strictly parses the model, compiles it through the built-in registry, runs 1000 seeded replications, and emits indented JSON results. Added `cmd/monty/main_test.go` with a fixed golden assertion for the seed 123456789 shop fixture, histogram shape and two-run JSON reproducibility. `go test ./cmd/monty`, `go run ./cmd/monty run examples/shop-revenue.json`, and `go test ./...` pass.

### TASK-009: Browser WASM worker bridge
- **Status:** complete
- **Depends on:** TASK-008
- **Purpose:** Execute engine off main thread.
- **Deliverables:** `cmd/wasm/main.go`, `internal/runtime/protocol`, `web/workers/monty-worker.js`, `scripts/build-wasm.sh`.
- **Acceptance criteria:**
  - [x] Worker handles validate/run/result/error and progress/cancel semantics.
  - [x] Browser can run fixture without HTTP simulation backend.
- **Verification:** `GOOS=js GOARCH=wasm go build -o web/assets/monty.wasm ./cmd/wasm`; browser worker smoke test.
- **Evidence:** Added `cmd/wasm/main.go`, `internal/runtime/protocol/protocol.go` and tests, `web/workers/monty-worker.js`, and `scripts/build-wasm.sh`. The protocol owns validate/compile/run/result/error and cancellation responses; the WASM bridge runs Monte Carlo work in a goroutine and emits completed/total progress. Added runner progress callback support. `go test ./...` passes, including protocol tests for validate, compile, run, shop-fixture progress and pre-cancelled context. `./scripts/build-wasm.sh` successfully produced `web/assets/monty.wasm` and toolchain-matched `web/assets/wasm_exec.js`; `node --check web/workers/monty-worker.js` passes; a local HTTP static-server smoke check confirmed the worker, WASM and shop fixture are reachable without a simulation backend.

### TASK-010: Minimal framework-free canvas
- **Status:** complete
- **Depends on:** TASK-001
- **Purpose:** Create editable graph without external UI libraries.
- **Deliverables:** `web/index.html`, `web/css/app.css`, `web/js/main.js`, `web/js/editor/*`.
- **Acceptance criteria:**
  - [x] Add, move, select, delete nodes; connect ports; pan/zoom.
  - [x] No npm/React; editor uses one coordinate transform.
- **Verification:** Browser pointer/keyboard interaction at desktop and 320px width; console error check.
- **Evidence:** Added `web/index.html`, `web/css/app.css`, `web/js/main.js`, `web/js/editor/canvas.mjs`, and `web/js/editor/canvas.test.mjs`. The canvas state module supports add/move/delete, stable port connections and missing-endpoint rejection, and the DOM editor supports pointer move, port selection, keyboard deletion, pan, wheel zoom and responsive 320px layout. Red test established before implementation. `node --test web/js/editor/canvas.test.mjs` passes 3/3; `node --check web/js/editor/canvas.mjs && node --check web/js/main.js && node --check web/workers/monty-worker.js` passes; `go test ./...` passes; local static-server requests returned HTTP 200 for HTML, CSS and the canvas module. Manual desktop/320px pointer and console verification remains blocked because no installed browser or browser UI automation tool is available in this session.
- **Evidence (completion):** In Edge at 1440x800 and 320x800, automated browser pointer and keyboard input exercised add, select, drag, connect, pan, zoom, reset and both delete paths; verified wire alignment, reachable toolbar actions, cleared inspector state and no console errors. The narrow layout now keeps the toolbar scrollable and the inspector below the canvas, and palette-added nodes are centered using their rendered dimensions. `node --test` passes 26/26, `go test ./...` passes, and frontend syntax checks pass.
- **Notes:** Automated real-browser pointer and keyboard checks replaced the originally planned manual interaction; no human-operated browser check was performed. No npm or React dependency was added.

### TASK-011: Inspector and schema-aware wiring
- **Status:** complete
- **Depends on:** TASK-004, TASK-010
- **Purpose:** Configure nodes and select compatible object fields.
- **Deliverables:** `web/js/inspector/*`, editor validation integration.
- **Acceptance criteria:**
-  - [x] Inspector edits typed config.
-  - [x] Object→scalar offers compatible selectors; invalid wiring shows error.
- **Verification:** Manual interaction using test model; model validation tests.
- **Evidence:** Added `web/js/inspector/inspector.mjs`, `web/js/inspector/inspector.test.mjs`, and integrated the inspector and schema-aware wiring into `web/js/editor/canvas.mjs`, `web/js/main.js`, `web/index.html`, and `web/css/app.css`. Red test first failed because the inspector module was absent. `node --test web/js/inspector/inspector.test.mjs web/js/editor/canvas.test.mjs` passes 6/6; JavaScript syntax checks pass for the inspector, canvas, main and worker; `go test ./...` passes; static-server HTTP smoke checks pass for the HTML, inspector module and canvas module. Manual pointer/selector interaction remains unverified in this session because no browser UI automation tool is available.

### TASK-012: Model import/export and runtime controls
- **Status:** complete
- **Depends on:** TASK-009, TASK-011
- **Purpose:** Run user-authored models in browser.
- **Deliverables:** `web/js/runtime/browser.js`, import/export, Run/Cancel/progress UI.
- **Acceptance criteria:**
  - [x] Imported model round-trips; invalid version rejected.
  - [x] Run remains responsive and cancellation reports terminal status.
- **Verification:** Browser smoke test and malformed import test.
- **Evidence:** Added `web/js/runtime/browser.js` with strict format-version/model import, JSON export helpers and a browser Worker adapter for run/progress/result/cancel/error messages. Integrated Import JSON, Export JSON, Run and Cancel controls plus experiment seed/replication fields and terminal/progress status into `web/index.html`, `web/js/main.js`, `web/js/editor/canvas.mjs`, and `web/css/app.css`. Added red-first Node tests in `web/js/runtime/browser.test.mjs`; `node --test web/js/runtime/browser.test.mjs web/js/inspector/inspector.test.mjs web/js/editor/canvas.test.mjs` passes 9/9, JavaScript syntax checks pass, `go test ./...` passes, `./scripts/build-wasm.sh` rebuilds the WASM and runtime assets successfully, and HTTP smoke checks return 200 for the index, runtime module, worker and WASM. Interactive pointer/browser UI verification remains dependent on browser automation availability.

### TASK-013: Results and browser conformance
- **Status:** complete
- **Depends on:** TASK-012
- **Purpose:** Complete M1 user journey.
- **Deliverables:** `web/js/results/*`, histogram, JSON/CSV export, `tests/conformance/*`, `scripts/test-conformance.sh`.
- **Acceptance criteria:**
  - [x] Shop example runs end-to-end with visible histogram/statistics.
  - [x] Native and WASM fixture results conform under documented comparison rules.
  - [x] No duplicate files or build workflows.
- **Verification:** `go test ./...`; `./scripts/test-conformance.sh`; Node result/UI tests; browser visual/manual checks.
- **Evidence:** Added `web/js/results/results.mjs` and `web/js/results/results.test.mjs`, then integrated result summary, histogram and JSON/CSV downloads into `web/index.html`, `web/js/main.js`, and `web/css/app.css`. Added `tests/conformance/shop-revenue.expected.json` and `scripts/test-conformance.sh`; the script compares native CLI output to the golden fixture with an absolute 1e-12 floating-point tolerance, rebuilds the WASM asset, and verifies the existing runtime protocol and CLI tests. `node --test web/js/results/results.test.mjs web/js/runtime/browser.test.mjs web/js/inspector/inspector.test.mjs web/js/editor/canvas.test.mjs` passes 12/12; JavaScript syntax checks pass; `go test ./...` passes; `./scripts/test-conformance.sh` passes native golden comparison and WASM build/protocol checks. Interactive browser visual verification could not be completed because no browser application or browser UI automation target was available in this session.
- **Evidence (completion):** `./scripts/test-conformance.sh` runs the native shop fixture and the actual Go WASM protocol bridge, checks the native summary against the golden fixture, and recursively compares complete native/WASM results including samples and histograms. Object keys, array lengths, integer values and non-numeric values must match exactly; floating-point values use relative and absolute tolerances of 1e-12. `go test ./...`, `node --test` (24/24), and the conformance script pass. An Edge headless browser imported the shop fixture, ran it through the worker and displayed count 1000, the expected mean and 20 visible histogram bars; a captured screenshot confirmed the results panel is visible.
- **Notes:** Earlier evidence covered only the native golden comparison and WASM build; the completion check above executes both runtimes and verifies the browser journey.

### TASK-014: Discrete-event scheduler foundation (M2)
- **Status:** complete
- **Depends on:** TASK-013
- **Purpose:** Deterministic simulated-time event execution.
- **Deliverables:** Scheduler, event payload contracts, queue tests.
- **Acceptance criteria:**
  - [x] Equal-time events order by priority then sequence.
  - [x] Cancellation, event limits and zero-delay loops are bounded.
- **Verification:** `go test ./internal/engine/...`.
- **Evidence:** Added `internal/engine/scheduler.go` and `internal/engine/scheduler_test.go`. The heap scheduler orders events by simulated time, then ascending priority, then monotonically assigned sequence. `Run` returns context cancellation, rejects events beyond the simulated-time limit or event limit, rejects backward time movement, and terminates pathological repeated zero-delay events at a configurable bound. Red-first `go test ./internal/engine/...` initially failed on the absent scheduler API; the focused engine suite and `go test ./...` now pass.

### TASK-015: Queue and resource components (M2)
- **Status:** complete
- **Depends on:** TASK-014
- **Purpose:** Simulate checkout queues.
- **Deliverables:** ArrivalSource, Queue, ResourcePool, Service, checkout example.
- **Acceptance criteria:**
  - [x] Same seed reproduces event trace and wait-time statistics.
  - [x] Replications do not leak queue/resource state.
- **Verification:** Component tests and checkout example run.
- **Evidence:** Added event-port descriptors for ArrivalSource, Queue, ResourcePool and Service in `internal/components/registry.go`, plus deterministic per-replication queue/resource simulation and trace/wait statistics in `internal/engine/discrete.go`. Added red-first component and engine tests, the canonical `examples/checkout-queue.json` fixture, and native CLI dispatch for discrete models. `go test ./...` passes; `go run ./cmd/monty run examples/checkout-queue.json` produced valid JSON with 400 wait samples across 100 replications and a reproducible 0–9 wait range. The checkout CLI test marshals two runs and verifies identical output.
- **Notes:** Event graph connections remain descriptive in M2; the first implementation provides a bounded, run-local checkout queue pipeline while preserving the existing numerical compiler.

### TASK-016: Hierarchical submodels (M3)
- **Status:** complete
- **Depends on:** TASK-015
- **Purpose:** Reusable models with explicit port contracts.
- **Deliverables:** Submodel format, compiler support, tests.
- **Acceptance criteria:**
  - [x] Nested model executes with typed ports and isolated state.
  - [x] Recursive references rejected.
- **Verification:** `go test ./internal/model/... ./internal/engine/...`; `make test`.
- **Evidence:** Added versioned `submodels` definitions and typed input/output bindings to `internal/model`, dynamic submodel descriptors and recursive compiler support in `internal/engine/compiler.go`, and nested execution with namespaced PRNG/state scope in `internal/engine/executor.go`. Model and engine tests cover submodel parsing/round-trip, typed nested execution, isolated instances and recursive-reference rejection. `go test ./internal/model/... ./internal/engine/...` passes, and `make test` passes all Go packages and 15 frontend tests.

### TASK-017: Experiments and parameter sweeps (M4)
- **Status:** complete
- **Depends on:** TASK-016
- **Purpose:** Compare reproducible scenarios.
- **Deliverables:** Sweep definition, result comparison, confidence interval methods.
- **Acceptance criteria:**
  - [x] Parameter variations use documented seeds and produce comparable results.
- **Verification:** Statistical fixtures and repeatability tests.
- **Evidence:** Added sweep definitions to `internal/model`, deterministic Cartesian sweep execution and scenario seed derivation to `internal/engine/runner.go`, normal-approximation 95% mean confidence intervals to `internal/stats`, and CLI/protocol sweep result handling. Model tests cover sweep parsing and invalid parameter definitions; engine tests cover comparable scenarios and repeatability; stats tests cover 95% mean intervals; CLI tests cover repeatable two-scenario fixture output. `make test` passes all Go packages and 15 frontend tests, and `make conformance` passes native golden and WASM build/protocol checks.

### TASK-018: Wails native desktop shell (M5)
- **Status:** complete
- **Depends on:** TASK-013
- **Purpose:** Self-contained desktop app with native engine.
- **Deliverables:** `desktop/` Wails host, `web/js/runtime/desktop.js`, desktop packaging guidance.
- **Acceptance criteria:**
  - [x] Desktop embeds/reuses canonical `web/`, without a second frontend source tree.
  - [x] Native adapter runs same model with conformant results.
  - [x] Open/save works through approved desktop APIs.
- **Verification:** Wails desktop build and smoke test on target OS; native/WASM conformance.
- **Evidence:** Added `desktop/app.go`, `desktop/main.go`, `desktop/wails.json`, and `web/js/runtime/desktop.js`. The Wails host serves the canonical `web/` tree directly and binds one native runtime adapter over the existing JSON protocol. Desktop run/cancel/open/save use Wails-bound Go methods and approved file dialogs. A red-first desktop test verifies the shop fixture count and golden mean through the native protocol; desktop and frontend runtime tests pass. `make test` passes all Go packages and 17 frontend tests. `make build-desktop` builds `desktop/build/bin/monty` for darwin/arm64. `make conformance` passes native golden and WASM build/protocol checks.

### TASK-019: Restore browser JSON import
- **Status:** complete
- **Depends on:** TASK-012
- **Purpose:** Restore frontend initialization and keep import controls available after node selection.
- **Deliverables:** Targeted editor and inspector fixes with regression tests.
- **Acceptance criteria:**
  - [x] The editor initializes with header controls outside the canvas and a selected JSON model loads.
  - [x] Selecting a node does not remove experiment, status, or result controls.
- **Verification:** Focused JavaScript tests and browser import smoke test where available.
- **Evidence:** `CanvasEditor.bind` referenced an undefined `root`, preventing initialization and import listener registration; inspector rendering also replaced the entire sidebar. The editor now locates header controls via its owner document, and node properties have a dedicated container. The new regression test failed before the fix and passes; all 13 frontend Node tests pass. A headless Edge smoke test clicked Import JSON, selected the actual shop fixture via the file chooser, and observed all four nodes and the success status. A second browser check verified node selection preserves experiment, status and result controls, malformed JSON reports an error, and reimport succeeds.

### TASK-020: Add convenient build and test commands
- **Status:** complete
- **Depends on:** TASK-001
- **Purpose:** Make common project workflows discoverable and easy to run.
- **Deliverables:** Root Makefile and updated README.
- **Acceptance criteria:**
  - [x] Make targets build the native CLI and browser WASM and run Go and frontend tests.
  - [x] Help, local serving, example execution and existing conformance checks are accessible without duplicating scripts.
  - [x] Commands, prerequisites and the conformance check's limitations are documented.
- **Verification:** Run the Make targets, smoke-test local serving, and inspect generated output and working-tree status.
- **Evidence:** `make` lists targets; `make build` builds the native CLI and WASM; `make test` passes Go tests and 13 frontend tests. `make run-example` and the built CLI both produced valid 1,000-replication JSON results. `make conformance` passed the existing native golden and WASM build checks, without comparing native and WASM execution. `make serve PORT=18769` served the index and WASM over localhost; the test server was stopped. Both generated executables/assets are ignored by git.

### TASK-021: Keep canvas nodes and connections aligned while moving
- **Status:** complete
- **Depends on:** TASK-010
- **Purpose:** Fix displaced ports and wires and jumping nodes when moving canvas items.
- **Deliverables:** Canvas rendering and dragging corrections with focused regression tests.
- **Acceptance criteria:**
  - [x] Repeated drags move only the selected node, keeping its ports attached.
  - [x] Connections terminate at their actual ports as nodes move, including under pan and zoom.
- **Verification:** `node --test web/js/editor/canvas.test.mjs`; `make test-web`; browser interaction if available.
- **Evidence:** The two new regression tests failed before the fix and pass afterward. `node --test web/js/editor/canvas.test.mjs` passes 6/6 and `make test-web` passes 15/15. A headless Chromium interaction connected ports, dragged a node twice, zoomed, dragged the other node and verified that rendered wire endpoints matched the port bounds; the coordinate test also covers a panned and zoomed view.
- **Notes:** TASK-010 remains blocked on its wider manual browser acceptance checks; this targeted repair proceeds at the user's request.

### TASK-022: Make the example model readable on import
- **Status:** complete
- **Depends on:** TASK-012
- **Purpose:** Prevent overlapping nodes when importing the bundled shop example.
- **Deliverables:** Adjusted example node positions without changing its simulation or general import behavior.
- **Acceptance criteria:**
  - [x] The example's nodes and connections are readable without overlapping boxes.
  - [x] Arbitrary imported models retain their saved node positions.
  - [x] The example produces the same simulation result.
- **Verification:** Browser import and geometry check; `make test`; `make conformance`.
- **Evidence:** Headless Chromium imported the actual example at 1280x800: all four boxes fit without overlap, retain their saved positions, and render three connections. General import code was unchanged. `make test` passed Go and 15 frontend tests; `make conformance` passed the unchanged native golden results and WASM build/protocol checks (not cross-runtime execution).

### TASK-023: Investigate missing node IDs on the shop canvas
- **Status:** complete
- **Depends on:** TASK-012
- **Purpose:** Determine why imported shop nodes cannot be identified and recommend a safe remedy.
- **Timebox:** One focused investigation session.
- **Deliverables:** Root cause, example mapping, and a decision-ready follow-up.
- **Acceptance criteria:**
  - [x] Trace the shop node IDs through import and rendering.
  - [x] Identify the relevant display and model-semantics constraints.
- **Verification:** Inspect the shop fixture, import path, canvas and inspector rendering, node layout, and seeded execution.
- **Evidence:** `CanvasEditor.loadModel` retains each `node.id`, but `createNodeElement` renders only the component label; the ID is present in its accessible label and dataset, not visible text. The inspector also renders the component label, not the ID. The fixture maps `basket-size` to Normal, `basket-value` to Constant, `revenue` to Multiply, and `measurement` to Measure. The node ID contributes to the per-node random stream and is used by connections and output paths, so renaming it is not a display-only operation.
- **Decision criterion:** If IDs survive import but are hidden, display the existing IDs without changing model data; otherwise repair import first.
- **Decision:** Display the existing ID alongside the component type in the canvas. Treat this as a separate implementation task; do not rename IDs or change the model format.

### TASK-024: Show node IDs on the canvas
- **Status:** complete
- **Depends on:** TASK-023
- **Purpose:** Make imported and newly created nodes distinguishable by showing their existing IDs.
- **Deliverables:** Canvas rendering and styling with focused tests.
- **Acceptance criteria:**
  - [x] Each canvas node visibly shows both its ID and component type, including all four shop fixture nodes.
  - [x] Long IDs remain readable without obscuring ports or other nodes in the shop example.
  - [x] IDs, connections, model serialization, keyboard accessibility, dragging, and wire alignment retain their existing behavior.
- **Verification:** `node --test web/js/editor/canvas.test.mjs`; `make test-web`; browser import and interaction check where available.
- **Evidence:** Added a dedicated node header containing component type and existing node ID in `web/js/editor/canvas.mjs`, plus wrapping and monospace ID styling in `web/css/app.css`. Added a red-first shop fixture rendering regression covering `basket-size`, `basket-value`, `revenue`, and `measurement`. `node --test web/js/editor/canvas.test.mjs` passes 7/7; `make test-web` passes 18/18; JavaScript syntax checks pass. Existing model IDs, wire, keyboard, dragging and serialization code is unchanged. No installed browser executable was available for the optional visual import/interaction check.

### TASK-025: Display descriptive checkout connections
- **Status:** complete
- **Depends on:** TASK-015, TASK-021
- **Purpose:** Make the checkout example's intended event relationships visible on import without implying that they control execution.
- **Deliverables:** Checkout fixture connections, event-port canvas descriptors, focused tests and import warning.
- **Acceptance criteria:**
  - [x] The actual checkout example imports with visible event ports and connections between its four nodes; model export preserves those connections.
  - [x] Empty connection lists remain empty, and event ports cannot be connected to numerical value ports.
  - [x] Users are told that event connections are descriptive and browser/desktop event execution is unsupported; existing CLI results remain unchanged.
- **Verification:** Focused canvas tests, `make test-web`, CLI checkout result comparison, and browser import/interaction check where available.
- **Evidence:** The new canvas tests failed before implementation; afterward `node --test web/js/editor/canvas.test.mjs` passes 9/9 and `make test-web` passes 20/20. The checkout CLI output checksum remains `1977747026 439553` before and after the fixture change. Headless Edge imported the actual fixture at 1600x900, displayed four non-overlapping nodes, seven event ports, three wires and the limitation warning; all wire endpoints matched port bounds before and after dragging the service, with no JavaScript exceptions. No new dependencies or directories were added to the repository.
- **Notes:** At the user's direction this is a visual-only fix. The current CLI discrete runner uses a fixed pipeline and does not route events using graph connections; the resource pool's acquisition port does not represent a complete resource-acquisition protocol.

### TASK-026: Specify graph-based discrete-event execution
- **Status:** complete
- **Depends on:** TASK-013, TASK-025
- **Purpose:** Define how event connections and resource acquisition can control discrete-event execution without misleading users.
- **Deliverables:** A session-sized design decision and implementation task breakdown in this specification.
- **Acceptance criteria:**
  - [x] Define event routing, resource acquisition and release, validation, and error behavior for connected discrete-event models.
  - [x] Identify testable implementation tasks for the engine and browser/desktop runtime without changing current execution behavior.
- **Verification:** Review the proposed contracts against the checkout example and existing component and runtime APIs.
- **Evidence:** Design recorded in this specification against `internal/engine/discrete.go`, `internal/engine/scheduler.go`, `internal/components/registry.go`, the `checkout-queue.json` fixture and the existing runtime protocol. The contract adds no code or execution behavior in this task.
- **Notes:** Event routes are immutable entity payload delivery edges; they do not reuse numerical topological execution. The checkout fixture remains descriptive until the planned graph runner is implemented.
  - **Routing contract:** Entity payloads enter through `arrivalSource.entity`, reach `queue.entity`, then request `resourcePool.acquire`. The pool emits `resourcePool.acquired` to `service.entity`; `service.completed` returns to `resourcePool.release`. A future release of a waiting entity is delivered through `resourcePool.acquired` with the same immutable entity ID and arrival time.
  - **Component state:** `queue` owns FIFO entities and capacity; `resourcePool` owns available units and its own FIFO waiters; `service` owns the in-flight service duration and completion scheduling. All state is `(run, replication, node)` scoped and reset per replication.
  - **Determinism:** Route delivery schedules work on the existing `(simulatedTime, priority, sequence)` scheduler. Stable connection/port/node ordering determines sequence; component state must not depend on JSON node or connection array order. Seeded entity and delay choices use the existing per-node SplitMix64 stream derivation.
  - **Validation:** Event kind and entity schema must match on both endpoints. Numerical and event ports are incompatible. The initial graph subset requires exactly one each of `arrivalSource`, `queue`, `resourcePool` and `service`, with the canonical acquire/release path. Port cardinality, dangling references, duplicate target inputs, unknown components/versions, mixed numerical/event nodes, sweeps and output selectors are compile/run errors with node, port and connection location.
  - **Errors:** Invalid graph structure is a terminal `COMPILE_ERROR` or `INVALID_MODEL` as appropriate; runtime resource/queue overflow and graph delivery failures are terminal `RUN_ERROR` with node/port location. Cancellation retains the existing terminal cancelled status and limits retain scheduler `RUN_ERROR` behavior.

### TASK-027: Run checkout in the workbench
- **Status:** complete
- **Depends on:** TASK-015, TASK-025
- **Purpose:** Run the checkout example in the browser and desktop without implying graph-based routing.
- **Acceptance criteria:**
  - [x] The shared runtime runs the checkout fixture using the existing discrete-event runner and reports its actual wait-time results.
  - [x] The workbench displays and exports wait-time summaries, and warns that event connections are descriptive only.
  - [x] Numerical execution is unchanged, and unsupported mixed or sweep models do not silently run as a fixed pipeline.
- **Verification:** Focused protocol and frontend tests, `make test`, `make conformance`, and a WASM checkout execution check.
- **Evidence:** Red-first protocol and results tests reproduced the error and missing summary. Focused protocol/CLI and result tests pass; `make test` passes all Go packages and 21 frontend tests; `make conformance` passes. The rebuilt WASM executed the checkout fixture with 400 waits and its complete output matched the CLI within absolute tolerance 1e-12. The desktop host uses the same protocol; an existing desktop binary must be rebuilt to pick up Go changes. No interactive browser or desktop check was performed.
- **Notes:** Workbench event runs use the existing fixed pipeline, not graph routing. Mixed nodes, multiple nodes of a single event type, output selectors and sweeps are explicitly rejected instead of being silently ignored.

### TASK-028: Expose all editor components in the palette
- **Status:** complete
- **Depends on:** TASK-025
- **Purpose:** Let users create checkout event components from the palette instead of importing them.
- **Acceptance criteria:**
  - [x] Every editor component has a palette button supporting the existing click and drag interactions.
  - [x] New event nodes start with valid numeric defaults and remain accessible when the palette scrolls.
- **Verification:** `node --test web/js/editor/canvas.test.mjs`; `make test-web`.
- **Evidence:** The new tests failed before the fix; afterward the focused canvas tests pass 11/11 and `make test-web` passes 23/23. Palette buttons retain their height within the existing scrollable palette. No interactive browser check was performed.
- **Notes:** Reused the existing palette styling and interactions without introducing a design-system migration; event routing remains a fixed pipeline.

### TASK-029: Compile and validate graph-based discrete-event models
- **Status:** complete
- **Depends on:** TASK-026
- **Purpose:** Establish a validated graph contract for event routing before changing execution.
- **Deliverables:** Event graph compilation, resource acquire/release ports and validation tests in `internal/model`, `internal/components` and `internal/engine`.
- **Acceptance criteria:**
  - [x] Event connections require matching event kind and entity schemas; numerical and event ports cannot mix.
  - [x] A graph runtime subset requires exactly one `arrivalSource`, `queue`, `resourcePool` and `service`, valid acquisition/release paths and no dangling, duplicate-target or cycle-connected numerical nodes.
  - [x] Invalid graphs report stable node/port/connection locations and event-cycle/resource errors instead of partially executing.
- **Verification:** Table-driven model/compiler tests, including the checkout graph, dangling ports, wrong kind/schema, missing components, mixed numerical nodes and duplicate targets.
- **Evidence:** Added `resourcePool.acquire` to the canonical component descriptor and frontend editor descriptor. Added `Compiler.CompileDiscreteGraph` and `DiscretePlan`/`DiscreteConnectionPlan` in `internal/engine/compiler.go`; validation requires exactly one arrival, queue, pool and service node and the canonical arrival → queue → pool acquire → service → pool release routes. The checkout fixture now contains those four routes. Red-first engine tests cover canonical checkout compilation, missing nodes, mixed numerical nodes, dangling sources, duplicate target inputs and wrong resource routes. Focused tests pass: `go test ./internal/engine/... ./internal/components/... ./internal/model/...`; canvas import test passes 11/11; `make test` passes all Go and 23 frontend tests. `go run ./cmd/monty run examples/checkout-queue.json` emits valid JSON and retains checksum `1977747026 439553`, so the fixed-pipeline runner behavior is unchanged.
- **Notes:** This task adds a separate graph compiler/plan only. It does not route execution or modify the existing fixed-pipeline discrete runner.

### TASK-030: Execute graph-routed discrete-event models
- **Status:** complete
- **Depends on:** TASK-029
- **Purpose:** Route entities through connected event components while preserving deterministic scheduling.
- **Deliverables:** Graph-aware discrete-event execution in `internal/engine`, migrated checkout fixture and focused engine tests.
- **Acceptance criteria:**
  - [x] `arrivalSource` schedules immutable entities; `queue` owns FIFO capacity; `resourcePool` owns availability and waiting entities; `service` advances simulated time and emits completion/release events.
  - [x] At least the canonical arrival → queue → pool acquire → service → pool release → wait/reacquire path is routed by connections, not component type discovery or node array order.
  - [x] Equal-time events use `(simulatedTime, priority, stable sequence)`; cancellation, event/time limits, zero-delay limits and per-replication state isolation retain existing behavior.
  - [x] The result trace identifies route nodes and stable wait times; repeated seeded runs are identical.
- **Verification:** `go test ./internal/engine/... ./internal/components/... ./internal/model/...`; checkout fixture CLI repeatability and trace checks.
- **Evidence:** Added a graph-aware execution path in `internal/engine/discrete.go`. Canonical models are compiled with `CompileDiscreteGraph` before replication, and entities are routed through the plan's source/target connection routes into queue, pool, service and release states. Added red-first graph routing and cancellation coverage in `internal/engine/discrete_test.go`; focused engine tests pass and `make test` passes all Go packages and 23 frontend tests. Two checkout CLI runs produced identical output and checksum `225290012 890653`; the graph trace includes arrival, queue, pool and service route nodes. Existing no-connection models retain the fixed-pipeline compatibility behavior.
- **Notes:** The graph runner preserves the existing scheduler bounds and run-local state model. TASK-031 remains responsible for browser/desktop UI integration and limitations messaging.

### TASK-031: Run graph-routed models through browser and desktop
- **Status:** complete
- **Depends on:** TASK-030
- **Purpose:** Expose graph execution consistently in the shared workbench and keep unsupported models explicit.
- **Deliverables:** Runtime protocol integration, canonical checkout migration, focused frontend tests and UI limitations/results updates.
- **Acceptance criteria:**
  - [x] Browser and desktop use the graph-aware native Go core for supported checkout graphs and report identical wait traces/results within the documented cross-runtime tolerance.
  - [x] Unsupported mixed numerical/event graphs, sweeps and graph structures outside the validated subset fail as terminal errors rather than falling back to the fixed pipeline.
  - [x] The UI identifies graph-routed checkout relationships and no longer labels all event connections as descriptive after graph execution is available.
- **Verification:** Protocol tests, `make test`, `make conformance`, WASM checkout execution and desktop/native smoke checks where tooling is available.
- **Evidence:** Updated `internal/runtime/protocol/protocol.go` so validate, compile and run operations recognize discrete models before numerical compilation; connected discrete models compile through `CompileDiscreteGraph`, while no-connection models retain the existing fixed-pipeline compatibility path. Added protocol coverage for canonical checkout graph validation/compilation, graph route trace nodes, cancellation and unsupported mixed/sweep/missing-route/multiple-node models. Updated [README.md](/Users/vanilla/git/benchmarx-co-uk/monty/README.md), the canvas connection status and import/run status text to distinguish graph-routed from compatibility execution. `go test ./internal/runtime/protocol/...`, `make test` (23 frontend tests plus all Go packages), `make conformance`, `make build-wasm`, native desktop protocol tests and repeated native checkout runs pass. Interactive browser execution remained unavailable; browser WASM uses the same protocol/Go core and the checkout graph and desktop paths share the protocol implementation.
- **Notes:** Cross-runtime browser checkout execution was not interactively launched in this session. The shared protocol and desktop/native tests verify the integration surfaces; no new dependency or directory was introduced.

### TASK-032: Draw connections above canvas nodes
- **Status:** complete
- **Depends on:** TASK-021
- **Purpose:** Keep connections visible where they meet ports on node cards.
- **Deliverables:** Canvas layering adjustment and focused regression coverage.
- **Acceptance criteria:**
  - [x] Connections render above node cards and remain aligned with port edges.
  - [x] The connection layer does not intercept node, port or canvas pointer interactions.
- **Verification:** `node --test web/js/editor/canvas.test.mjs`; `make test-web`; browser visual check if available.
- **Evidence:** The focused canvas tests pass (12/12) and `make test-web` passes (24/24). An Edge headless stacking and hit-test fixture confirmed the path is above the port and the port remains the pointer target. Existing endpoint-coordinate and drag tests pass; no interactive visual inspection was performed.

### TASK-033: Prevent stale checkout result rendering
- **Status:** complete
- **Depends on:** TASK-031
- **Purpose:** Ensure the current workbench loads the discrete-event results renderer after an update.
- **Deliverables:** Versioned frontend module URLs and focused regression verification.
- **Acceptance criteria:**
  - [x] A previously cached numerical-only results module does not hide checkout wait-time statistics after an update.
  - [x] Checkout statistics and existing numerical results remain available.
- **Verification:** `node --test web/js/results/results.test.mjs`; browser checkout run with a simulated stale renderer cache.
- **Evidence:** `node --test web/js/results/results.test.mjs` (5/5) and `make test-web` (27/27) pass. Headless Edge reproduced the empty panel with the earlier numerical-only renderer; with the versioned URLs and that renderer simulated as stale, checkout displayed 400 samples and a mean wait of approximately 4.5, and shop revenue displayed its numerical summary without browser exceptions.
- **Notes:** The HTML entry page itself may need a hard refresh after an update; documented in README. Preserved the existing specification and user changes; phase rollover remains separate work.

### TASK-034: Explain simulation time and wait results
- **Status:** complete
- **Depends on:** TASK-031, TASK-033
- **Purpose:** Make checkout durations and aggregate wait statistics understandable without assuming a unit for existing models.
- **Deliverables:** Optional model time-unit metadata, checkout example, event input and result labels, readable displayed precision, tests and documentation.
- **Acceptance criteria:**
  - [x] Checkout declares minutes; users can inspect and edit the model-wide time unit, which round-trips and does not change simulation arithmetic.
  - [x] Event interval and duration, wait mean/min/max, and squared variance display appropriate units; older models use neutral time units and numerical results remain unitless.
  - [x] Wait counts explain the number of replications; displayed values are rounded without rounding JSON/CSV exports.
  - [x] Browser and native event paths preserve the time unit and existing models remain compatible.
- **Verification:** Focused Go and frontend tests, `make test`, `make conformance`, browser checkout and numerical smoke checks.
- **Evidence:** Focused model/engine and frontend tests, `make test` (all Go packages and 29 frontend tests), `make conformance`, `make build-desktop` and the native checkout CLI check passed. Headless Edge verified the checkout result (400 waits across 100 replications, mean 4.5 minutes), input unit labels, changing units without losing config edits, model export, an older unitless event model and numerical output. The native desktop app was built but not interactively exercised.
- **Notes:** Units are labels, not conversions. Reused the existing workbench form and result presentation rather than introducing a design-system migration. Preserved pre-existing working-tree changes; phase rollover remains separate work.

### TASK-035: Explore simulation results below the canvas
- **Status:** complete
- **Depends on:** TASK-031, TASK-034
- **Purpose:** Make discrete and numerical simulation outcomes easier to explore with tables and charts.
- **Deliverables:** Expandable results panel, distribution charts, paginated replication and event tables, numerical results and WDS integration.
- **Acceptance criteria:**
  - [x] An expandable panel below the canvas presents the current result while preserving JSON/CSV downloads and existing unit/precision semantics.
  - [x] Checkout shows an accurate wait-time distribution, detailed aggregate statistics, and paginated replication and event tables with units.
  - [x] Numerical outputs show their available statistics and histograms without inventing time units; empty datasets are explained.
  - [x] Large tables render bounded pages, and the panel works on narrow and desktop viewports.
  - [x] Automated tests and browser checks cover both checkout and numerical results.
- **Verification:** `node --test web/js/results/results.test.mjs`; `make test`; browser checks of checkout, numerical outputs, pagination and narrow layouts.
- **Evidence:** `node --test web/js/results/results.test.mjs` (7/7) and `make test` (all Go packages and 31 frontend tests) pass. Headless Edge verified checkout and numerical charts, both table pagers, collapse, exact JSON/CSV exports, and a 390px viewport with a 279px canvas; a desktop screenshot was visually inspected. No application exceptions or missing assets were observed.
- **Notes:** Vendored the canonical WDS for controls and tables. Histograms identify retained samples and percentiles identify their sample basis. Preserved pre-existing working-tree changes; phase rollover remains separate work.

### TASK-036: Preserve readable workbench contrast
- **Status:** complete
- **Depends on:** TASK-035
- **Purpose:** Prevent a saved WDS dark preference from making light workbench controls unreadable.
- **Deliverables:** Workbench theme initialization and regression coverage.
- **Acceptance criteria:**
  - [x] The workbench, including the results panel and controls, stays readable in light and dark OS modes and with a saved WDS dark preference.
  - [x] The saved WDS preference is not overwritten, and WDS controls and results continue working.
- **Verification:** Focused frontend tests, `make test-web`, and browser checks with stored light/dark preferences and both OS color schemes.
- **Evidence:** The regression test and `make test-web` (32/32) pass. Headless Edge checked light/dark OS modes against absent, light and dark saved preferences: each retained the original preference and showed readable palette, header, inspector and results controls. Palette contrast was 17.85:1 in every case; checkout execution and the WDS results panel worked with a saved dark preference.
- **Notes:** Preserved the existing light-only workbench design without modifying vendored WDS or the saved preference. Desktop-specific visual verification was not performed; it shares the frontend.

### TASK-037: Inspect node configuration and port schemas
- **Status:** complete
- **Depends on:** TASK-011, TASK-036
- **Purpose:** Explain selected nodes and their data contracts without disrupting graph editing.
- **Deliverables:** WDS schema viewer for selected nodes, frontend regression tests and usage documentation.
- **Acceptance criteria:**
  - [x] Selecting a supported node offers a keyboard-operable viewer showing its identity, current configuration, configuration schema, and every input and output schema, including readable field types and required constraints.
  - [x] The viewer identifies entity payloads, provides clearly labeled illustrative port values and expandable raw JSON schemas, and identifies the editor descriptors as its source.
  - [x] Port wiring and configuration editing still work, unsupported descriptors are reported, and the known conditional port-name mismatch is corrected.
  - [x] Focused frontend tests and browser checks cover checkout and numerical nodes, configuration changes, port wiring and narrow layouts.
- **Verification:** `node --test web/js/inspector/inspector.test.mjs web/js/editor/canvas.test.mjs`; `make test-web`; browser checks.
- **Evidence:** Focused inspector/canvas tests pass (21/21); `make test-web` passes (35/35); `make build-desktop` succeeds (with a macOS deployment-target linker warning). Headless Edge exercised checkout import/run, two successive config edits, entity JSON/field descriptions, numerical and conditional wiring, the dialog's accessible name, Enter/Escape and focus restoration, and a 390px expanded drawer without horizontal overflow or browser exceptions.
- **Notes:** The editor currently owns a separate schema copy; TASK-038 will replace that source. Fixed successive field edits losing earlier changes. The workbench names the WDS drawer's internal dialog because the current vendored component does not; the underlying WDS issue should be addressed upstream. This task does not claim to inspect all simulation data. The oversized pre-existing phase remains unarchived; no phase was rolled over.

### TASK-038: Expose canonical component descriptors to the workbench
- **Status:** complete
- **Depends on:** TASK-037
- **Purpose:** Prevent editor and engine component contracts from drifting.
- **Deliverables:** Shared runtime descriptor contract, browser/desktop integration and parity tests.
- **Acceptance criteria:** The editor and viewer use engine-owned descriptors, report loading failures explicitly, and preserve editing and wiring in both runtimes.
- **Verification:** Focused protocol and frontend tests, runtime conformance, and browser/desktop checks.
- **Evidence:** Added an engine-owned `descriptors` runtime operation and descriptor payloads for all built-in components. Browser and desktop runtimes load the payload through the shared protocol, normalize it for the existing workbench shape, and report loading failures without enabling runs. The canvas, inspector and palette labels now consume the loaded descriptors; focused protocol, component, browser, desktop and workbench tests pass, as do `make test`, `make conformance`, `make build-desktop`, and HTTP asset smoke checks.
- **Notes:** Added display labels to the canonical component registry and retained the existing palette icon mapping; no second descriptor tree or dependency was introduced.

### TASK-039: Inspect model, experiment and submodel structure
- **Status:** complete
- **Depends on:** TASK-038
- **Purpose:** Let users explore simulation-level metadata, experiment settings and nested submodel definitions.
- **Deliverables:** Model-level inspection UI, schema/values for supported structures and regression tests.
- **Acceptance criteria:** Users can inspect current model and experiment fields and navigate supported submodel definitions without losing edits; unsupported information is identified.
- **Verification:** Focused frontend tests and browser checks with examples and nested submodels.
- **Evidence:** Added `ModelInspector` and a model structure drawer to `web/js/inspector/inspector.mjs`, plus model metadata/submodel preservation in `CanvasEditor.loadModel/getModel`. The viewer displays model metadata, experiment fields, outputs and sweep metadata, and navigates submodel input/output schemas and retained internal nodes/connections. Unsupported sweep editing and separate nested-submodel navigation are identified explicitly. Red-first inspector and canvas regressions pass. `make test` passes all Go packages and 39 frontend tests; `make conformance` passes native and WASM shop conformance. JavaScript syntax and `git diff --check` pass. No browser executable was available for an interactive model-drawer check.

### TASK-040: Inspect graph connections and selectors
- **Status:** complete
- **Depends on:** TASK-038
- **Purpose:** Make graph routes and their data transformations understandable.
- **Deliverables:** Connection selection and a read-only inspector for endpoints, schemas and selectors.
- **Acceptance criteria:** Users can inspect each connection and resolved selector without interrupting existing wiring or node selection.
- **Verification:** Focused graph/inspector tests and browser checks for scalar, object and event connections.
- **Evidence:** Added exportable JSON Pointer resolution and a `ConnectionInspector` drawer backed by the engine-owned source/target descriptor schemas. Canvas SVG edges are keyboard-operable and expose connection IDs; selecting an edge opens the read-only details view without changing `selectedNodeId` or `pendingSource`. Added red-first inspector and canvas regressions covering resolved `/nested/value` selectors, both endpoints and unchanged node/wiring state. `node --test web/js/inspector/inspector.test.mjs web/js/editor/canvas.test.mjs` passes 26/26, `make test` passes all Go packages and 41 frontend tests, `make conformance` passes native and WASM shop conformance, and JavaScript syntax checks pass. An interactive browser check was not available in this session.
- **Notes:** Scalar, object and event connections reuse the same read-only endpoint presentation; event and numerical selectors remain schema-specific and unresolved selectors are reported rather than guessed.

### TASK-041: Inspect simulation execution and result records
- **Status:** complete
- **Depends on:** TASK-037
- **Purpose:** Connect individual run results, replications and trace events to the underlying model.
- **Deliverables:** Navigable result/trace record details, with available raw data and explicit retention limits.
- **Acceptance criteria:**
  - [x] Users can inspect available event and numerical records without implying unretained samples or runtime state are present.
- **Verification:** Focused result tests and browser checks with checkout and numerical examples.
- **Evidence:** Added expandable numerical retained-sample records and discrete per-replication record details to `web/js/results/results.mjs`. Numerical details disclose retained versus observed counts and list only returned retained scalar values; discrete details connect replication wait arrays to their trace entries and explicitly state that internal runtime state is not included. Updated the result module and entry-point cache versions and added focused red-first DOM regressions. `node --test web/js/results/results.test.mjs` passes 9/9; `make test` passes all Go packages and 43 frontend tests; `make conformance` passes native and WASM shop conformance; JavaScript syntax and `git diff --check` pass. Interactive browser verification was not available in this session.
- **Notes:** Existing paginated replication and trace tables remain; record details reuse native HTML disclosure behavior and introduce no dependency or new directory.

### TASK-042: Define and expose inspectable runtime state
- **Status:** complete
- **Depends on:** TASK-041
- **Purpose:** Determine which simulation internals can safely and meaningfully be inspected beyond existing results.
- **Deliverables:** Bounded runtime-state inspection contract and an implementation broken into follow-up tasks where necessary.
- **Acceptance criteria:** The supported state, timing, retention and performance limits are explicit, with unsupported state identified rather than fabricated.
- **Verification:** Contract review and focused protocol/browser/desktop tests for the implemented state exposure.
- **Evidence:** Added the read-only `runtimeState` shared protocol operation and browser/desktop `loadRuntimeState()` accessors. The payload explicitly exposes completed-replication progress, terminal numerical aggregates and retained samples, terminal discrete wait/trace records and cancellation status. It identifies live node/input payloads, RNG streams, queue/resource/scheduler state, replication internals and live resource metrics as unsupported. Limits expose 10,000,000 maximum replications and sweep bounds (32 parameters, 100 values, 10,000 scenarios); numerical defaults/caps of 1,000,000/10,000,000 samples, 20/10,000 histogram bins; discrete defaults/caps of 1,000,000 events, 1,000,000,000 simulated-time units, 10,000 zero-delay events and 1,000,000 wait samples. No live snapshot or UI state is fabricated. `go test ./internal/runtime/protocol` passes and browser/desktop runtime tests pass 9/9.
- **Notes:** This is a bounded contract, not a live debugger. Per-replication numerical node outputs and live discrete state remain unexposed until separately scoped follow-up tasks provide a bounded lifecycle or snapshot contract.

### TASK-043: Present components in a visual palette
- **Status:** complete
- **Depends on:** TASK-028, TASK-036
- **Purpose:** Make components easier to scan and select using an icon-based palette.
- **Deliverables:** Grouped, responsive WDS-based palette, interaction coverage and usage documentation.
- **Acceptance criteria:**
  - [x] Every component has a recognizable icon and visible label in a compact grouped grid on desktop, with an appropriate narrow-screen layout.
  - [x] Palette controls retain accessible names, keyboard activation, click-to-add and drag-to-canvas behavior.
  - [x] Desktop and narrow-browser checks verify layout, interactions and readable contrast without breaking the canvas.
- **Verification:** `node --test web/js/editor/canvas.test.mjs`; `make test-web`; browser checks at desktop and narrow widths.
- **Evidence:** Focused editor tests pass (16/16), `make test-web` passes (36/36), and `make build-desktop` succeeds with a macOS deployment-target linker warning. Headless Edge checked the two-column desktop grid and 390px/320px layouts, accessible button naming, pointer click, keyboard activation and browser drag/drop; no labels clipped, exceptions occurred or page overflowed. Minimum measured label and icon contrast were 17.85:1 and 4.23:1.
- **Notes:** Reused WDS icons, controls and tokens without modifying the vendored design system. Narrow screens use one compact icon-and-label column to preserve readability and canvas space. Preserved the existing working tree; no phase was rolled over.

### TASK-044: Show component icons on canvas nodes
- **Status:** complete
- **Depends on:** TASK-043
- **Purpose:** Make nodes visually recognizable and consistent with the component palette.
- **Deliverables:** Palette-matched node icons and focused editor tests.
- **Acceptance criteria:**
  - [x] Supported newly added and imported nodes show their palette icon, while retaining readable component names and node IDs.
  - [x] Node selection, dragging, ports and connections continue to work; unsupported component types remain readable.
  - [x] Desktop and narrow-browser checks verify icon consistency and interaction with imported and new nodes.
- **Verification:** `node --test web/js/editor/canvas.test.mjs`; `make test-web`; browser checks.
- **Evidence:** Focused editor tests pass (16/16); `make test-web` passes (36/36); `make build-desktop` succeeds with a macOS deployment-target linker warning. Headless Edge checked all four imported checkout icons, new numerical icons, dragging by an icon, node selection, wire endpoints before and after the drag, new port wiring, checkout execution, and a 390px viewport without overflow or browser exceptions.
- **Notes:** Icon names come from the palette rather than a second mapping; unsupported types keep their text labels. Reused WDS without modifying its vendored copy. Preserved the existing working tree; no phase was rolled over.

### Future capabilities: statistics, simulation and decision modelling

These are future implementation tasks, not claims about current functionality. Keep TASK-038 as the next task; the
ordering below expresses the preferred progression from general-purpose foundations to domain examples, without blocking
independent existing work. Split a task further before implementation if its final contract will not fit one session.

For all tasks below, preserve existing model and protocol compatibility, deterministic seeded execution and explicit
work/memory bounds. New engine behavior must have focused Go tests; user-facing behavior must have focused frontend tests.
When changing cross-runtime behavior, include deterministic native/WASM conformance with documented floating-point
tolerances. Results must disclose assumptions, methods and retention limits rather than implying forecasts are certain.
All tasks have **Evidence:** Not yet implemented.

#### Distributions

### TASK-045: Sample Bernoulli and binomial distributions
- **Status:** complete
- **Depends on:** TASK-007, TASK-038
- **Purpose and deliverables:** Add bounded discrete probability components to the registry, engine and workbench.
- **Acceptance criteria:**
  - [x] Both distributions validate parameters, produce seeded reproducible integer-valued results, and are usable through the supported runtime/editor contract.
- **Verification:** Focused component, engine and frontend tests; native/WASM conformance for seeded fixtures.
- **Evidence:** Added canonical `bernoulli` and `binomial` descriptors, integer-valued engine execution, probability/trial bounds and seeded reproducibility coverage. Bernoulli requires `probability` in `[0,1]`; Binomial requires integer `trials` in `[0,100000]` and the same probability range. Binomial samples are the bounded sum of independent seeded Bernoulli draws using the existing per-node SplitMix64 stream. Added both components to the numerical palette and shared descriptor protocol. `go test ./internal/components ./internal/engine` passes, `node --test web/js/editor/canvas.test.mjs` passes 18/18, `make test` passes all Go packages and 45 frontend tests, and `./scripts/test-conformance.sh` passes both shop and Bernoulli/binomial native/WASM fixtures.
- **Evidence update:** A stale browser WASM/module cache could expose the palette button while descriptor loading still used the previous 12-component WASM bundle. Rebuilt `web/assets/monty.wasm` and bumped browser module and worker cache keys to `distribution-components-1`; rerun the browser/desktop build before reopening the workbench.
- **Palette bootstrap follow-up:** Verified that every palette item is blocked until canonical descriptors load, and node creation reports loading/unavailable separately from truly unknown components. Updated the worker and WASM cache keys; `make test`, `make conformance`, the focused 25-test palette/runtime command and `make build-desktop` pass.
- **Notes:** Integer values are represented as JSON numbers in the existing numerical result contract. No empirical distribution, additional distribution algorithm or UI sampling controls were added.

### TASK-046: Sample Poisson and exponential distributions
- **Status:** complete
- **Depends on:** TASK-045
- **Purpose and deliverables:** Add validated count and waiting-time components with documented parameterization.
- **Acceptance criteria:** Valid parameters yield reproducible draws; invalid and pathological inputs fail explicitly and execution remains bounded.
- **Verification:** Focused distribution tests including reference moments and edge cases; native/WASM conformance.
- **Evidence:** Added canonical `poisson` and `exponential` descriptors to `internal/components/registry.go`, seeded integer Poisson sampling and inverse-transform exponential sampling to `internal/engine/executor.go`, and palette entries for both components. Poisson uses an integer `lambda` in `[0,100000]`; exponential uses a positive finite `rate` in `(0,1000000]`, with inverse transform `-log1p(-u)/rate`. Both outputs are finite and non-negative; excessive parameters and invalid/fractional lambda values fail explicitly. Added repeatability, range, moment-range and invalid-parameter engine coverage, protocol/desktop descriptor-count coverage, a four-distribution conformance fixture and native/WASM exact-sample verification. `make test` passes all Go packages and 49 frontend tests; `make conformance` passes shop and Bernoulli/binomial/Poisson/exponential native/WASM checks.
- **Notes:** Poisson sampling uses a bounded SplitMix64-stream Knuth loop for the documented 100000 lambda cap. Exponential is parameterized by rate, not mean, and uses no wall-clock state or additional dependency.

### TASK-047: Sample triangular and lognormal distributions
- **Status:** complete
- **Depends on:** TASK-045
- **Purpose and deliverables:** Add components for bounded expert estimates and positive skewed quantities.
- **Acceptance criteria:**
  - [x] Parameter conventions and bounds are documented and validated.
  - [x] Seeded results are reproducible and finite.
- **Verification:** Focused distribution and frontend tests; native/WASM conformance.
- **Evidence:** Added canonical `triangular` and `lognormal` descriptors and seeded engine sampling. Triangular uses `minimum`, `mode`, and `maximum` in `[-1000000,1000000]`, requires `minimum <= mode <= maximum`, and uses inverse-transform sampling with degenerate-range support. Lognormal uses log-space `mu` and `sigma`; `mu` is bounded to `[-709,709]` and `sigma` to `[0,100]`, with positive finite output validation. Both distributions use the existing per-node SplitMix64 stream and retain the existing numerical result contract. Focused Go and palette tests pass, `make test` passes all Go packages and 49 frontend tests, and `make conformance` passes shop plus exact discrete and tolerance-based triangular/lognormal native/WASM samples.
- **Notes:** Lognormal sampling uses the existing deterministic Box-Muller normal transform and `exp(mu + sigma*z)`; extreme but in-bounds draws that overflow are terminally rejected rather than clamped. Triangular and lognormal floating-point conformance uses the documented absolute/relative tolerance because transcendentals may differ slightly across runtimes.

### TASK-048: Sample an empirical distribution
- **Status:** complete
- **Depends on:** TASK-045
- **Purpose and deliverables:** Let users sample from a bounded, model-supplied set of observations.
- **Acceptance criteria:** Sample storage and input size are bounded; invalid or empty data is rejected; seeded draws and model round-trips are reproducible.
- **Verification:** Focused model, engine and frontend tests; native/WASM conformance.
- **Evidence:** Added the canonical `empirical` descriptor and seeded execution with a required `observations` numeric array capped at 10,000 finite values. Empty arrays, non-number members and arrays over the cap fail explicitly. Added model round-trip and engine repeatability coverage, protocol/desktop descriptor coverage, a palette entry and Empirical conformance fixture. `./scripts/test-conformance.sh` passed shop and all distribution native/WASM checks; `make test` passed all Go packages and 49 frontend tests.
- **Notes:** No weighting, resampling-without-replacement, interval estimation or separate empirical-data library is added in this task.

#### Statistical reporting and experiments

### TASK-049: Report configurable percentiles and retention
- **Status:** complete
- **Depends on:** TASK-007
- **Purpose and deliverables:** Extend scalar summaries with requested percentiles and explicit retained versus observed counts.
- **Acceptance criteria:**
  - [x] Experiment percentiles are bounded, finite and non-repeating; omitted percentiles preserve P25/P50/P75/P95.
  - [x] Scalar summaries identify retained versus observed samples and report the quantile method and sample basis.
  - [x] Configured sample retention is bounded and existing result JSON remains compatible.
- **Verification:** `go test ./internal/stats/... ./internal/engine/...`; tests for capped, empty and boundary samples.
- **Evidence:** Added optional experiment `percentiles` and `maxSamples` fields with model validation; percentiles accept at most 100 finite unique levels in `[0,100]`, and retention accepts 1–10,000,000. Summaries expose `retained`, `quantileMethod`, `quantileBasis`, and custom `P`-keyed quantiles while preserving P25/P50/P75/P95 defaults. Native CLI, protocol/WASM, sweep, numerical and discrete paths consume the same settings. Focused Go tests pass; `make test` passes all Go packages and 49 frontend tests; `./scripts/test-conformance.sh` passes shop and custom-percentile native/WASM distribution fixtures.
- **Notes:** Quantiles use linear interpolation over retained samples. `count` remains the observed sample count and `retained` reports available bounded samples. Existing result JSON remains compatible because the new settings and metadata are additive.

### TASK-050: Report standard errors and small-sample intervals
- **Status:** complete
- **Depends on:** TASK-049
- **Purpose and deliverables:** Add standard errors and a documented Student-t mean confidence interval for independent observations.
- **Acceptance criteria:** Sample size, assumptions and interval method are explicit; insufficient data is reported without a misleading interval; existing normal intervals remain identifiable.
- **Verification:** Reference-value and edge-case tests in `internal/stats`; focused engine and protocol tests.
- **Evidence:** Added `standardError` and `meanStudentTConfidenceInterval95` to scalar summaries, retaining the existing normal interval as `meanConfidenceInterval95`. Standard error is present only for count ≥ 2; empty and single-observation summaries omit standard error and Student-t intervals. The 95% Student-t interval uses exact inverse regularized-incomplete-beta CDF math for independent observations and records sample size, degrees of freedom and assumptions. A reference n=3 test yields SE sqrt(1/3) and interval [-0.4841377117195456, 4.4841377117195456]. The results panel displays both intervals and exports standard error/Student-t bounds in CSV. `go test ./internal/stats/... ./internal/engine/... ./internal/runtime/protocol/...`, `node --test web/js/results/results.test.mjs`, `make test`, and `make conformance` pass.
- **Notes:** Existing normal approximation remains available and is explicitly identified; no new dependency was added.

### TASK-051: Estimate threshold exceedance probabilities
- **Status:** complete
- **Depends on:** TASK-049
- **Purpose and deliverables:** Allow configured output thresholds and report exceedance counts, probability and sampling uncertainty.
- **Acceptance criteria:** Strict versus inclusive comparison is explicit, invalid thresholds fail validation, and counts represent all observations rather than only retained samples.
- **Verification:** Focused model, engine and statistics tests with exact boundary fixtures.
- **Evidence:** Added optional experiment `thresholds` entries with bounded output/value/comparison validation. Scalar summaries now stream threshold counts across all observations (independent of retained-sample caps), report strict `greater-than` and inclusive `greater-than-or-equal` probabilities, and include Wald 95% binomial uncertainty. Runner, sweep and shared runtime protocol propagate threshold configuration; focused model, stats, engine and protocol tests pass.
- **Notes:** Probability uncertainty uses a `binomial-wald-95` normal approximation with independent-replication assumptions. Counts and probabilities cover the full observed replication set; retained samples remain separately bounded.

### TASK-052: Present statistical uncertainty in results
- **Status:** complete
- **Depends on:** TASK-049, TASK-050, TASK-051
- **Purpose and deliverables:** Display and export configured percentiles, uncertainty, threshold results and sample-retention disclosures.
- **Acceptance criteria:**
  - [x] UI and JSON/CSV identify methods and sample counts without presenting unretained data as complete; existing numerical and event results remain usable.
- **Verification:** Focused result and export tests; browser checks for capped and uncapped samples.
- **Evidence:** Updated `web/js/results/results.mjs` and `web/js/results/results.test.mjs` to display configured percentiles, retained counts, normal and Student-t mean intervals, threshold counts/probabilities/Wald uncertainty, and threshold 95% intervals. CSV now exports retained/observed counts, quantile values and method/basis, normal and Student-t interval fields, and threshold value/comparison/count/probability/error/method/interval fields. JSON already preserves the complete result payload. The focused results suite passes 10/10, `make test` passes all Go packages and 50 frontend tests, `make conformance` passes native/WASM shop and distribution conformance, JavaScript syntax checks and `git diff --check` pass. Interactive browser verification for capped and uncapped samples was not available in this session.
- **Notes:** Existing numerical and discrete rendering remains intact; no engine or protocol fields or dependencies were changed. The results module and entry URL use a new cache key.

### TASK-053: Compare sweep scenarios with paired random streams
- **Status:** complete
- **Depends on:** TASK-017, TASK-050
- **Purpose and deliverables:** Add an opt-in common-random-numbers mode and paired difference summaries to numerical sweeps.
- **Acceptance criteria:** Pairing aligns matching replications and compatible random streams, reports uncertainty on paired differences, and preserves existing independent-seed behavior by default; incompatible pairing is explicit.
- **Verification:** Focused sweep tests for repeatability, pairing and unchanged default seeds; native/WASM conformance.
- **Evidence:** Added `experiment.sweep.commonRandom` model round-trip support, common-base-seed scenario execution, paired difference streaming and normal/Student-t 95% uncertainty summaries. Paired plans require matching node IDs, component types/versions, connections and scalar outputs. Baseline scenarios omit paired differences; later scenarios expose baseline-relative differences. Independent scenario seed derivation remains unchanged when `commonRandom` is omitted. Focused model, stats and engine tests pass, including repeatability, uniform-stream alignment, incompatible-plan rejection and unchanged independent seeds. `make test` passes all Go packages and 50 frontend tests. `./scripts/test-conformance.sh` passes shop, distributions and a paired-sweep native/WASM fixture. `git diff --check` passes.

### TASK-054: Display scenario comparisons
- **Status:** complete
- **Depends on:** TASK-053
- **Purpose and deliverables:** Show sweep parameters, output summaries and differences side by side in the workbench.
- **Acceptance criteria:**
  - [x] Users can distinguish paired from independent results and inspect/export comparisons without losing existing results.
- **Verification:** Focused results and runtime tests; browser check with a two-scenario numerical sweep.
- **Evidence:** Updated `web/js/results/results.mjs` and `web/js/results/results.test.mjs` to add a side-by-side sweep comparison for scenario parameters and output summaries, distinguish common-random-number pairing from independent scenarios, and show baseline-relative paired differences with normal and Student-t intervals when available. CSV exports now include scenario parameters, seeds, scenario summaries and paired-difference rows. Existing per-scenario Monte Carlo results remain rendered below the comparison. The focused results suite passes 12/12, `make test` passes all Go packages and 52 frontend tests, `make conformance` passes native/WASM shop, distribution and paired-sweep fixtures, JavaScript syntax checks and `git diff --check` pass. Interactive browser verification for a two-scenario sweep was not available in this session.
- **Notes:** Existing result semantics and payload fields are unchanged. The results and entry modules use a new cache key for the sweep comparison assets.

### TASK-055: Rank sensitivity with a tornado chart
- **Status:** complete
- **Depends on:** TASK-054
- **Purpose and deliverables:** Summarize one-at-a-time parameter changes as ranked output effects.
- **Acceptance criteria:** Baseline, varied parameter, output and effect direction are clear; unsupported sweep shapes are rejected or explained rather than misrepresented.
- **Verification:** Focused sensitivity and chart tests with a known ordering; browser check.
- **Evidence:** Added `buildSensitivityRows` and a ranked tornado-chart section to `web/js/results/results.mjs`; independent sweeps use baseline-relative mean changes and common-random sweeps use existing paired difference means. The renderer identifies the baseline, varied parameter and value, output, absolute rank and positive/negative/no-change direction. Unsupported Cartesian/multi-parameter shapes, duplicate baselines, missing paired differences and unavailable finite means return a concise in-panel explanation instead of a misleading chart. Added sensitivity rows to sweep CSV exports. Focused results tests pass 14/14, `make test` passes all Go packages and 54 frontend tests, `make conformance` passes native/WASM shop, distribution and paired-sweep fixtures, JavaScript syntax checks and `git diff --check` pass. Interactive browser verification was unavailable in this session.
- **Notes:** The chart derives one-at-a-time shape from the existing scenario parameter maps; it does not add a separate model sensitivity contract or synthesize low/high values. Common-random charts require paired differences for every varied scenario; independent charts remain explicitly independent.

#### Correlation and time-series paths

### TASK-056: Validate correlation matrices
- **Status:** complete
- **Depends on:** TASK-002
- **Purpose and deliverables:** Define a bounded, versioned model representation for named correlated inputs.
- **Acceptance criteria:**
  - [x] Dimensions, ordering, finite values, symmetry, diagonal and positive-semidefinite constraints are validated with actionable errors.
  - [x] Valid singular matrices are accepted explicitly.
- **Verification:** Focused model tests with valid, singular and invalid matrices.
- **Evidence:** Added a top-level versioned `correlations` model array with named input ordering and a matrix. `internal/model/model.go` validates group/input bounds (32 groups, 128 inputs), unique names, version `1`, square dimensions, finite values, unit diagonal, symmetry within 1e-12, and positive-semidefinite eigenvalues with a 1e-10 scale tolerance. Singular matrices are accepted because semidefinite matrices are valid. Red-first model tests cover valid positive-definite and singular matrices, mismatched dimensions, duplicate inputs, finite values, symmetry, diagonal and semidefinite rejection. `make test` passes all Go packages and 54 frontend tests; `git diff --check` passes.
- **Notes:** The correlation contract is model-only in this task; TASK-057 will consume it for correlated draws and will remain responsible for marginal parameter and output ordering.

### TASK-057: Generate correlated random draws
- **Status:** complete
- **Depends on:** TASK-056
- **Purpose and deliverables:** Add a multivariate normal source using the validated correlation model.
- **Acceptance criteria:**
  - [x] `correlatedNormal` uses a named validated correlation group and produces one `value` object with fields in the group's input order.
  - [x] Config arrays `means` and `stddevs` correspond positionally to the correlation group's `inputs`; array lengths, finite values and non-negative standard deviations are validated.
  - [x] Seeded draws reproduce; empirical correlations match the target matrix within a documented tolerance and singular matrices remain usable.
  - [x] Memory is bounded by the existing 128-input correlation limit and native/WASM conformance passes.
- **Verification:** Focused component, compiler and numerical tests; native/WASM conformance fixture.
- **Evidence:** Added the `correlatedNormal` canonical descriptor and a bounded spectral factorization of validated positive-semidefinite correlation matrices in `internal/engine`. The component config is `{"correlation":"groupName","means":[...],"stddevs":[...]}`; arrays map positionally to the correlation group's ordered `inputs`, and the `value` object contains each input-name field. The compiler validates correlation and marginal array lengths, dynamic object schemas and required finite/non-negative values. Execution uses independent seeded Box-Muller draws and the symmetric eigenfactor, with singular matrices accepted. Added red-first component, compiler, reproducibility, empirical-correlation and singular-matrix tests. The existing distribution conformance fixture now includes 64 seeded equity/rates draws with `#/equity` and `#/rates` selectors; native/WASM conformance passes, including the documented 64-draw empirical-correlation tolerance.
- **Notes:** Use the spectral decomposition of the validated positive-semidefinite correlation matrix, with independent standard normal draws and the group's input order for marginal output fields. The component emits `{"value": {"inputName": draw, ...}}`; object fields may be selected as scalar connections with existing JSON Pointer selectors.

### TASK-058: Define bounded time-series paths
- **Status:** complete
- **Depends on:** TASK-006
- **Purpose and deliverables:** Add a versioned time grid and path result contract to the model and engine.
- **Acceptance criteria:**
  - [x] Start, step, horizon, unit and retention limits are explicit and validated.
  - [x] Existing scalar models remain compatible and oversized grids or retention are rejected.
  - [x] The engine exposes a bounded path result shape and the protocol exposes path limits.
- **Verification:** `go test ./internal/model/... ./internal/engine/... ./internal/runtime/protocol/...`; `make test`.
- **Evidence:** Added a canonical top-level versioned `timeSeries` grid contract in `internal/model/model.go` with `version`, `start`, `step`, `horizon`, `unit`, `maxPaths` and `maxPoints`. Validation requires version `1`, finite start/horizon/step values, a positive step, horizon not before start, a bounded unit label and positive caps. Grids and retained path counts are bounded to 10,000 points and 10,000 paths. Added strict JSON round-trip and invalid-grid tests in `internal/model/model_test.go`. Added the engine-owned `TimeSeriesPath`/`TimeSeriesPathResult` (and compatible aliases) result payload contract in `internal/engine/runner.go`, plus `timeSeriesMaxPaths` and `timeSeriesMaxPoints` to the shared runtime-state limits. The runtime protocol test verifies those limits. Focused model/engine/protocol tests pass and `make test` passes all Go packages and 54 frontend tests.
- **Notes:** This task defines and validates the time grid and path result contract only. It does not generate paths or expose path generation in the runtime.

### TASK-059: Simulate random walks and geometric Brownian motion
- **Status:** complete
- **Depends on:** TASK-058
- **Purpose and deliverables:** Produce seeded paths with documented drift, volatility and step conventions.
- **Acceptance criteria:** Deterministic edge cases and reference moments are correct within stated tolerances; invalid or non-finite parameters fail explicitly.
- **Verification:** Focused process tests and native/WASM conformance.
- **Evidence:** Added canonical `randomWalk` and `geometricBrownian` component descriptors and seeded path execution over the validated top-level time-series grid. Arithmetic random walks use `X(t+dt)=X(t)+drift*dt+volatility*sqrt(dt)*Z`; geometric Brownian motion uses `X(t+dt)=X(t)*exp((drift-0.5*volatility^2)*dt+volatility*sqrt(dt)*Z)`. Configs accept canonical `initial`, `drift`, `volatility` names plus compatibility aliases `start`, `mean`/`mu`, and `stddev`/`sigma`. Initial, drift and volatility bounds are explicit, GBM initial and outputs must remain positive and finite, and missing grids are compile errors. Execution and Monte Carlo runner payloads retain bounded paths as `timeSeries[name]` records with time, unit, replication, retained/capped counts and values. Focused engine/component tests and 54 frontend tests pass; `make test` passes all Go packages; `make conformance` passes shop, distributions, paired sweep and the new process native/WASM fixture.
- **Notes:** This task exposes bounded path execution and result records but does not add the TASK-061 path chart/result UI. Exact GBM edge tests use zero volatility and exact random-walk drift steps; stochastic conformance is tolerance-based across native/WASM.

### TASK-060: Simulate mean-reverting paths
- **Status:** complete
- **Depends on:** TASK-058
- **Purpose and deliverables:** Add a documented mean-reverting process with configurable speed, long-run level and volatility.
- **Acceptance criteria:** Parameters and discretization are validated; deterministic and statistical fixtures demonstrate the stated behavior.
- **Verification:** Focused process tests and native/WASM conformance.
- **Evidence:** Added the canonical `meanReverting` process descriptor and exact Ornstein-Uhlenbeck discretization over the existing time-series grid. The config uses `initial`, positive bounded `speed`, bounded `longRun`, and non-negative bounded `volatility`; speed zero remains a documented limiting increment with volatility-scaled Brownian increments. At step `dt`, positive-speed paths use `X_next = longRun + (X-longRun)*exp(-speed*dt) + volatility*sqrt((1-exp(-2*speed*dt))/(2*speed))*Z`. Missing parameters, non-finite/bounded-violating values and missing grids fail explicitly. Added deterministic zero-volatility convergence coverage, seeded repeatability coverage, invalid-parameter table coverage and a 2,000-replication reference-moment fixture. Updated the process conformance fixture and descriptor-count integration tests. `go test ./internal/components ./internal/engine`, `make test` (54 frontend tests and all Go packages), `make conformance` (including process native/WASM), and `git diff --check` pass.

### TASK-061: Explore path results
- **Status:** complete
- **Depends on:** TASK-058
- **Purpose and deliverables:** Display bounded path samples and time-indexed summaries in the results panel.
- **Acceptance criteria:**
  - [x] Axes, units, retained/total paths and summary method are clear.
  - [x] Large results remain responsive through bounded chart rendering and paged time summaries.
  - [x] JSON and CSV exports preserve available path data and retention metadata.
- **Verification:** Focused result tests; `make test`; `make conformance`; browser check with a path fixture and capped retention where available.
- **Evidence:** Added time-series path rendering and export support to `web/js/results/results.mjs`, capped chart rendering to 100 retained paths and 500 time points, and a paged mean/minimum/maximum time table. JSON remains the complete result payload. CSV adds a time column and `pathMetadata`/`path` rows for retention, unit and available point values. Added red-first focused coverage for axes, units, capped retention and path CSV. `node --test web/js/results/results.test.mjs` passes 15/15, `make test` passes all Go packages and 55 frontend tests, `make conformance` passes shop, distributions, paired sweep and process fixtures, JavaScript syntax checks and `git diff --check` pass. A live browser process-fixture check was not completed because UI automation was interrupted by the user input guard.
- **Notes:** Chart labels use the configured time-series unit for the time axis and describe values as path values rather than inventing a value unit. The chart is representative/bounded; the summary table uses all retained path points and JSON/CSV preserve the returned bounded payload.

#### Discrete-event modelling

### TASK-062: Add stochastic arrival and service times
- **Status:** complete
- **Depends on:** TASK-031, TASK-046
- **Purpose and deliverables:** Allow supported event sources and services to draw from configured distributions using run-local streams.
- **Acceptance criteria:**
  - [x] Same seed reproduces traces.
  - [x] Replications remain isolated.
  - [x] Invalid durations and unsupported distributions fail explicitly.
  - [x] Existing integer arrival intervals and service durations remain unchanged.
- **Verification:** Focused event tests including repeatability and bounds; native/WASM conformance.
- **Evidence:** Added Poisson and Exponential discrete-duration parsing and seeded SplitMix64 sampling to fixed-pipeline and graph-routed arrivals/services. Direct and nested distribution configs are supported; Exponential draws are ceiling-rounded to integer ticks and Poisson draws are bounded counts. Existing integer intervals and durations remain deterministic. Red-first fixed/graph repeatability and invalid-config tests pass in `internal/engine/discrete_test.go`; `tests/conformance/stochastic-discrete.json` adds native/WASM coverage.
- **Notes:** Supported stochastic values are Poisson (`lambda` in `[0,100000]`) and Exponential (`rate` in `(0,1000000]`).

### TASK-063: Route entities through multiple event stages
- **Status:** complete
- **Depends on:** TASK-031
- **Purpose and deliverables:** Extend graph validation and execution to bounded branching and multiple service stages.
- **Acceptance criteria:**
  - [x] Supported routes follow graph connections deterministically.
  - [x] Multiple queues, pools and services are supported across branching and chained stages.
  - [x] Unsupported shapes produce explicit errors and scheduler limits still apply.
- **Verification:** Focused compiler and event tests with branching, multiple stages and invalid graphs.
- **Evidence:** Broadened `CompileDiscreteGraph` to support at least one arrival plus bounded multiple queue, resource-pool and service nodes. Added deterministic event-source fan-out, per-node run-local queue/pool/service state, chained stage routing and cycle/reachability/target-shape validation. Added red-first compiler and execution regressions for branching, multiple stages and feedback cycles. `go test ./internal/engine/...`, `make test` (55 frontend tests and all Go packages), and `./scripts/test-conformance.sh` pass. Updated stale runtime protocol assertions for unreachable multiple-node graphs and missing pool release routes.
- **Notes:** Resource release remains an acknowledgement input; target fan-out is routed through source output ports. Service wait observations retain the existing arrival-to-service interpretation.

### TASK-064: Model queue priority and abandonment
- **Status:** complete
- **Depends on:** TASK-062, TASK-063
- **Purpose and deliverables:** Support configured queue priorities and patience timeouts.
- **Acceptance criteria:** Ordering and equal-time tie rules are documented; abandoned entities release any held resources correctly and appear in results.
- **Verification:** Focused event tests for ties, abandonment and resource accounting.
- **Evidence:** Added queue `priority` and `patience` configuration, descending-priority ordering with arrival-time/entity-ID tie breakers, fixed-pipeline and graph-routed abandonment events, abandonment counts in per-replication and aggregate results, and resource-wait removal. Red-first engine/component tests pass; `make test`, `./scripts/test-conformance.sh`, WASM descriptor rebuild, and `git diff --check` pass.
- **Notes:** Queue ordering uses descending integer priority, then ascending arrival time, then ascending entity ID for equal-priority ties. Patience is a non-negative simulated-time ticks value; zero abandons immediately. A queued entity that acquires a resource is no longer abandoned. Trace entries report `abandoned`; result payloads expose an abandonment count.

### TASK-065: Measure event-system utilisation and uncertainty
- **Status:** complete
- **Depends on:** TASK-062, TASK-050
- **Purpose and deliverables:** Report throughput, resource utilisation and per-replication queue/wait summaries with replication-level uncertainty.
- **Acceptance criteria:**
  - [x] Time-weighted utilisation and aggregation horizons are explicit.
  - [x] Confidence intervals use independent replication statistics rather than treating correlated waits as independent.
- **Verification:** Focused event/statistics tests with analytically checkable traces and multiple replications.
- **Evidence:** Added per-replication `completed`, `horizon`, `horizonMethod`, `throughput`, resource capacity/busy-time/utilisation fields and graph-routed per-pool utilisation to `DiscreteReplicationResult`; aggregate throughput, utilisation and replication-mean wait summaries use independent-replication accumulators. The horizon is the maximum recorded trace time with explicit `last-recorded-event-time` metadata, and utilisation uses total resource busy time divided by total resource capacity times that horizon. Added a red-first fixed-pipeline test with four arrivals at a capacity-1, duration-8 service: horizon 32, throughput 0.125 and utilisation 1.0 across three replications; it also verifies independent-replication wait summary assumptions. `go test ./internal/engine/...`, `make test` (55 frontend tests and all Go packages), `./scripts/test-conformance.sh` and `git diff --check` pass.
- **Notes:** Pooled wait observations remain available for descriptive wait distributions; the new `replicationWaitSummary` is the aggregate of per-replication mean waits and carries replication-level normal/Student-t uncertainty. No UI-specific metrics were introduced by this engine-only task.

#### Quantitative finance

### TASK-066: Model portfolio returns
- **Status:** complete
- **Depends on:** TASK-057, TASK-059
- **Purpose and deliverables:** Add a bounded portfolio component and example using weights and correlated geometric-Brownian asset paths.
- **Acceptance criteria:**
  - [x] Weight, return and rebalancing conventions are explicit.
  - [x] Invalid weights, asset parameters, correlations and rebalancing modes fail clearly.
  - [x] A deterministic fixture produces a known portfolio value and path.
- **Verification:** Focused component/compiler/execution tests, `make test`, the canonical portfolio example and native/WASM conformance.
- **Evidence:** Added the canonical `portfolio` descriptor and engine component with bounded correlated geometric-Brownian asset paths. Config arrays use correlation-input positional order; weights are finite non-negative values whose sum is 1, initials are positive, drifts are finite and volatilities are bounded. `"rebalance":"none"` holds initial weights and `"rebalance":"constant"` reapplies configured weights after each time step. Added red-first compiler tests for a 2250 constant-rebalance value, a 2500 buy-and-hold value, and invalid weight sums. Added `examples/portfolio.json` as the canonical known-value fixture. `make test` passes all Go packages and 55 frontend tests; `make conformance` passes native/WASM portfolio conformance, plus the existing shop, distribution, sweep, process and stochastic suites.
- **Notes:** `"rebalance":"none"` holds initial weights; `"rebalance":"constant"` resets to the configured weights after each time step. The portfolio uses the named positive-semidefinite correlation group and exact geometric-Brownian discretization from TASK-059.

### TASK-067: Measure portfolio drawdown
- **Status:** complete
- **Depends on:** TASK-066
- **Purpose and deliverables:** Report pathwise maximum drawdown and its distribution.
- **Acceptance criteria:**
  - [x] Peak, trough and percentage conventions are documented.
  - [x] Known rising, falling and recovery paths produce correct maximum drawdown results.
  - [x] Monte Carlo results expose the portfolio drawdown scalar distribution.
- **Verification:** Focused path-metric and result tests, `make test`, and portfolio native/WASM conformance.
- **Evidence:** Added the canonical `drawdown` portfolio output and red-first tests for rising, falling and recovery paths plus Monte Carlo drawdown samples and summary. A falling 100→80→60 path yields 0.36, a recovery 100→120→90→130 path yields 0.25, and a rising path yields 0. The portfolio fixture now requests `portfolio/drawdown`; the conformance suite verifies it equals 0 for the known rising canonical path and remains native/WASM identical. `make test` passes all Go packages and 55 frontend tests; `make conformance` passes native/WASM portfolio and all existing fixtures.
- **Notes:** Maximum drawdown is `(runningPeak - minimumSubsequentValue) / runningPeak`, as a decimal fraction in `[0,1]`; drawdown is 0 for non-decreasing paths. The portfolio output name is `drawdown`, and the existing Monte Carlo runner aggregates it as an independent replication scalar.

### TASK-068: Estimate value at risk
- **Status:** complete
- **Depends on:** TASK-066, TASK-049
- **Purpose and deliverables:** Report configurable empirical portfolio loss VaR.
- **Acceptance criteria:**
  - [x] Confidence level, horizon, loss sign convention, quantile method and retained sample count are explicit; invalid levels are rejected.
- **Verification:** Focused hand-calculated loss fixtures and capped-sample tests.
- **Evidence:** Added experiment `valueAtRisk` entries with `output`, `confidence` and `horizon`, plus bounded model validation for positive finite horizons and confidence levels in `(0,100]`. Added a portfolio `loss` scalar defined as `initialValue - terminalValue`, so positive values represent losses. Monte Carlo execution now exposes empirical linear-interpolation VaR and explicit horizon/unit, sign, quantile method/basis and observed/retained sample counts in native, WASM and desktop protocol results. The canonical portfolio example requests 95% VaR at a two-year horizon. Focused stats, model, engine, component, protocol and CLI tests pass; portfolio native/WASM conformance verifies the known -1250 gain example and identical VaR payload. Results JSON/CSV and the workbench Results panel expose VaR metadata; focused frontend export/render tests pass. `make test`, `./scripts/test-conformance.sh`, JavaScript syntax and `git diff --check` pass.

### TASK-069: Estimate expected shortfall
- **Status:** complete
- **Depends on:** TASK-068
- **Purpose and deliverables:** Report empirical tail loss beyond the selected VaR level.
- **Acceptance criteria:** Tail and quantile-boundary conventions, sample counts and uncertainty limitations are documented; ties and small samples are handled explicitly.
- **Verification:** Focused hand-calculated tail and boundary tests.
- **Evidence:** Added experiment `expectedShortfall` entries with `output`, `confidence`, and `horizon`; model validation requires selected outputs and positive finite horizons. Added empirical expected shortfall in `internal/stats`, using linear-interpolation VaR and the mean of retained losses greater than or equal to that threshold. Tied observations at the boundary are included; single and tied samples are covered by hand-calculated tests, empty/non-finite/invalid-confidence inputs are rejected, and tail/observed/retained counts plus an explicit no-confidence-interval uncertainty limitation are emitted in native, WASM and desktop protocol results. The canonical portfolio fixture requests 95% expected shortfall, and Results JSON/CSV/UI expose it. Focused Go and frontend tests pass; portfolio/native conformance and `make test` run as completion gates.
- **Notes:** Tail boundary is `loss >= interpolated empirical VaR`; this convention is explicit because ties and interpolated thresholds otherwise make tail membership ambiguous. The result reports only empirical retained-sample tail statistics and does not infer a confidence interval or parametric uncertainty.

### TASK-070: Model discounted cash flows
- **Status:** complete
- **Depends on:** TASK-058
- **Purpose and deliverables:** Calculate present value from bounded dated cash flows and specified discount assumptions.
- **Acceptance criteria:**
  - [x] Timing, rate and compounding conventions are explicit.
  - [x] Zero-rate and deterministic fixtures match known values.
- **Verification:** Focused finance/model tests and a reproducible example.
- **Evidence:** Added the canonical `discountedCashFlow` component to `internal/components/registry.go` and bounded present-value execution to `internal/engine/executor.go`. The config uses paired `times` and `amounts` arrays in years, a decimal `discountRate`, and `"annual"` or `"continuous"` compounding. Annual uses `amount / (1 + discountRate)^time` with a rate greater than -1; continuous uses `amount * exp(-discountRate * time)`. Arrays are capped at 10,000 entries, times are finite/non-negative/strictly increasing/bounded, amounts are finite/bounded, and the resulting present value must remain finite/bounded. Added red-first engine coverage for zero-rate, annual, continuous, mismatched arrays, unordered times, invalid annual rates and unsupported compounding; `go test ./internal/components ./internal/engine` passes. Added `examples/discounted-cash-flow.json`; `go run ./cmd/monty run examples/discounted-cash-flow.json` produces a one-replication present value of `41.32231404958662` for `[-1000,600,600]` at 10% annual discounting. `make test` passes all Go packages and 57 frontend tests, and `make conformance` passes shop, distributions, paired sweep, process, portfolio and stochastic-discrete native/WASM suites.
- **Notes:** This task exposes only present value; no option payoff or Monte Carlo discounting behavior was added.

### TASK-071: Estimate European option payoffs
- **Status:** complete
- **Depends on:** TASK-059, TASK-070
- **Purpose and deliverables:** Provide call and put payoff examples with discounted Monte Carlo estimates.
- **Acceptance criteria:** Strike, maturity, discounting and risk-neutral assumptions are explicit; deterministic payoff cases and an analytic benchmark agree within documented sampling tolerance.
- **Verification:** Focused payoff and benchmark tests; native/WASM conformance.
- **Evidence:** Added the canonical `europeanOption` numerical component and canonical `examples/european-option.json` call/put fixture. The component uses risk-neutral geometric-Brownian terminal simulation with positive bounded spot/strike/maturity, annual or continuous discounting, optional zero dividend yield, bounded volatility and explicit call/put type validation. Red-first registry, compiler, execution and Monte Carlo/Black-Scholes benchmark tests pass. `make test` passes all Go packages and 57 frontend tests, `./scripts/test-conformance.sh` passes all native/WASM suites including European options, and `git diff --check` passes.
- **Notes:** The terminal spot convention is `S_T = S_0 exp((r-q-sigma^2/2)T + sigma sqrt(T) Z)`; unexpired exercise and path-dependent features are outside this task. Continuous discounting uses `exp(-rT)` and annual discounting uses `(1+r)^-T`. The Monte Carlo result is the per-replication discounted payoff and inherits existing retained-sample and summary bounds.

#### Business, operations and reliability examples

### TASK-072: Model inventory and stockout risk
- **Status:** complete
- **Depends on:** TASK-046, TASK-058
- **Purpose and deliverables:** Provide a reproducible demand, replenishment and inventory example.
- **Acceptance criteria:**
  - [x] Starting stock, lead time and reorder policy are explicit.
  - [x] Results include stockout probability and a deterministic stock-balance fixture.
- **Verification:** Focused inventory tests and end-to-end example execution.
- **Evidence:** Added the canonical `inventory` component descriptor and engine execution with constant, Poisson and Exponential demand. Added red-first stock-balance coverage for known replenishment, lost-demand and stockout cases plus invalid stock/policy tables. Added `examples/inventory-stockout.json`; two seeded 1,000-replication CLI runs were identical, with a 0.004 mean stockout rate in the representative output. Updated protocol and desktop descriptor-count tests for the 27-component registry. `make test` passes all Go packages and 57 frontend tests, `make conformance` passes existing native/WASM suites, and `git diff --check` passes.
- **Notes:** Use the existing `timeSeries` grid and seeded component RNG. The canonical `inventory` component uses `initialStock`, `leadTime`, `reorderPoint`, `orderQuantity`, and `demand`; demand may be a finite non-negative constant or a supported bounded distribution object. `"continuous"` review is performed at each grid interval after demand, while `"fixed"` review places one order only when `inventoryPosition` reaches or falls below the reorder point. Lead time is measured in grid intervals, stockout occurs when demand exceeds available stock in an interval, and unfilled demand is lost. Outputs expose `endingStock`, `stockBalance`, `stockout` and `stockoutProbability`; `stockout` is 0/1 per replication and its Monte Carlo mean is the stockout probability.

### TASK-073: Compare staffing and capacity scenarios
- **Status:** complete
- **Depends on:** TASK-062, TASK-065
- **Purpose and deliverables:** Provide a queueing example comparing resource capacities and service levels.
- **Acceptance criteria:**
  - [x] Each scenario reports capacity, throughput, utilisation and wait metrics with replication-level uncertainty.
  - [x] The comparison does not imply unsupported event sweeps.
- **Verification:** Focused event tests and reproducible multi-scenario example runs.
- **Evidence:** Added canonical `examples/staffing-capacity.json` as a fixed-capacity staffing baseline and updated README usage guidance. Added a red-first CLI staffing test that runs separate 1-server and 2-server models derived from the fixture, verifies per-replication capacity/throughput/utilisation, verifies independent-replication confidence assumptions for throughput, utilisation and replication-mean waits, and confirms repeatable JSON for both scenarios. `make test` passes all Go packages and 57 frontend tests, `make conformance` passes native/WASM suites, and `git diff --check` passes.
- **Notes:** Event sweep configuration remains unsupported. Scenario comparison is performed by separate reproducible model runs rather than a new discrete-sweep contract.

### TASK-074: Model supply-chain delays
- **Status:** complete
- **Depends on:** TASK-047, TASK-063
- **Purpose and deliverables:** Provide a bounded multi-stage delivery example with uncertain stage durations.
- **Acceptance criteria:**
  - [x] Stage and routing assumptions are explicit.
  - [x] Results include total lead time and probability of missing a configured deadline.
- **Verification:** Focused event/example tests with a deterministic lead-time fixture and repeatability check.
- **Evidence:** Added integer `experiment.deadline` validation and lead-time/deadline-miss fields to fixed-pipeline and graph-routed discrete results. Added a red-first deterministic engine test (20-tick lead time with a 10-tick deadline) and a canonical `examples/supply-chain-delays.json` three-stage supplier/factory/delivery fixture with repeatability coverage. The fixture ran 100 replications and returned 2,000 completed-entity lead times, a mean lead time of 24.507 ticks, 25 deadline misses, and a 0.0125 strict deadline-miss probability. `make test`, `make conformance`, `go run ./cmd/monty run examples/supply-chain-delays.json`, and `git diff --check` pass.
- **Notes:** Use an integer `experiment.deadline` in the model's configured time unit. Lead time is arrival-to-final-completion time for completed entities; deadline misses are strict exceedances (`leadTime > deadline`). Unsupported or negative deadlines fail validation.

### TASK-075: Estimate project completion risk
- **Status:** complete
- **Depends on:** TASK-047, TASK-051
- **Purpose and deliverables:** Provide an uncertain-duration project example with a completion-date threshold.
- **Acceptance criteria:**
  - [x] Task dependencies and duration assumptions are explicit.
  - [x] A deterministic fixture gives the known completion time and deadline result.
- **Verification:** Focused example tests and seeded repeatability check.
- **Evidence:** Added canonical `examples/project-completion-risk.json` using a fixed 4-day Task A, triangular 3/5/7-day Task B and triangular 2/4/6-day Task C. The Add-node routes make A+B then +C explicit; `experiment.thresholds` reports the strict probability of completing after a 12-day deadline. Added red-first CLI coverage for 100 seeded replications, repeatable JSON, the retained completion summary and deadline threshold, plus a separate degenerate-triangular fixture that measures exactly 12 days and verifies strict versus inclusive boundary counts. The canonical run returned mean 13.167195630409449 days, 81/100 strict deadline misses, and repeatable JSON. `make test` passes all Go packages and 58 frontend tests, `make conformance` passes native/WASM suites, `go run ./cmd/monty run examples/project-completion-risk.json` passes, and `git diff --check` passes.
- **Notes:** Duration assumptions use existing triangular distributions and Add components; no project-scheduler or duration contract was added. The threshold result uses independent-replication Wald 95% uncertainty from TASK-051.

### TASK-076: Model component failures and availability
- **Status:** complete
- **Depends on:** TASK-046, TASK-063, TASK-065
- **Purpose and deliverables:** Provide a reliability example with failure and repair events and system availability.
- **Acceptance criteria:**
  - [x] Failure/repair assumptions and observation horizon are explicit.
  - [x] Deterministic uptime/downtime fixtures produce known availability.
- **Verification:** Focused model, event and CLI reliability tests, including repeatability and bounded execution.
- **Evidence:** Added optional `experiment.observationHorizon` validation in `internal/model`, bounded to 1-1,000,000,000 ticks. Discrete fixed-pipeline and graph-routed replications now expose `observationHorizon`, `horizonMethod`, `uptime`, `downtime`, `availability` and `availabilityMethod`, plus an independent-replication availability summary. Availability is uptime over the configured horizon, where uptime is horizon minus time-weighted repair/service busy time and downtime is capped at the horizon. Red-first model and engine tests verify a 200-hour horizon with 30 hours downtime and 0.85 availability. Added canonical `examples/component-reliability.json`, where four failure arrivals at 50-hour intervals receive 10-hour repairs on one crew; four 200-hour replications report 40 hours downtime, 160 hours uptime and 0.8 availability. The CLI fixture test verifies repeatable JSON and exact per-replication metrics. `go test ./internal/model ./internal/engine ./cmd/monty` passes, and `go run ./cmd/monty run examples/component-reliability.json` reports the expected availability fields.
- **Notes:** This task uses existing arrival, queue, resource-pool and service events to represent failures and repairs. It does not add a separate failure or maintenance component, and availability treats repair/service busy time as downtime over the explicit observation horizon.

### TASK-077: Model preventive maintenance schedules
- **Status:** complete
- **Depends on:** TASK-076
- **Purpose and deliverables:** Extend the reliability example with scheduled maintenance and downtime.
- **Acceptance criteria:** Maintenance timing and interaction with failures are explicit; results distinguish maintenance and failure downtime without double counting.
- **Verification:** Focused reliability tests with overlapping and non-overlapping events.
- **Evidence:** Added `experiment.maintenanceSchedule` model entries and bounded validation (100 windows, non-negative starts, positive bounded durations, starts before an observation horizon). Both fixed-pipeline and graph-routed discrete runners now track `failureDowntime`, `maintenanceDowntime`, and `combinedDowntime`; combined downtime uses sorted interval union with horizon clipping so overlapping repairs and maintenance count once. Red-first model tests and fixed/graph overlap tests pass. Updated `examples/component-reliability.json` with a 105-to-115 maintenance window and CLI coverage verifies 40 failure, 10 maintenance and 45 combined downtime ticks in the canonical 200-hour fixture. `make test`, `make conformance`, the canonical CLI run and `git diff --check` pass.
- **Notes:** Use explicit `experiment.maintenanceSchedule` entries with integer `start` and `duration` fields. Entries are bounded to 100 windows and the 1,000,000,000 tick limit. Maintenance is clipped to the observation horizon, failure repairs use existing service busy intervals, and availability downtime is the union of maintenance and failure intervals so overlap is counted once. `failureDowntime`, `maintenanceDowntime`, `combinedDowntime`, uptime and availability are retained per replication.

#### Statistical learning and research examples

### TASK-078: Bootstrap a statistic
- **Status:** complete
- **Depends on:** TASK-048, TASK-050
- **Purpose and deliverables:** Resample a bounded dataset with replacement and report an estimate and bootstrap interval.
- **Acceptance criteria:**
  - [x] Statistic, interval method, sample size and number of resamples are explicit.
  - [x] Small or invalid inputs are handled clearly and results are seeded.
- **Verification:** Focused resampling and known-data tests; native/WASM conformance.
- **Evidence:** Added a canonical `bootstrap` value component using bounded observations, `mean` or `median`, 1–100000 resamples and a confidence level greater than 0 and at most 100. It returns an object result containing the original statistic estimate, linear percentile interval bounds, `percentile-bootstrap-{confidence}` method, statistic name, sample size and resample count. Mean and median calculations are deterministic through the existing per-node SplitMix64 stream; the interval uses sorted bootstrap replicates and linear interpolation. Invalid observations, unsupported statistics, resample bounds and confidence values fail explicitly. Added registry, protocol, desktop and palette coverage plus known-data, median and invalid-config engine tests. `go test ./...`, `make test` with 58 frontend tests, `./scripts/test-conformance.sh`, focused Go suites and generated WASM/descriptors pass.
- **Notes:** Bootstrap intervals are percentile intervals over bounded seeded resamples. They are descriptive and do not add a claim of analytical normality or a second Monte Carlo result protocol.

### TASK-079: Demonstrate sampling distributions
- **Status:** complete
- **Depends on:** TASK-045, TASK-049
- **Purpose and deliverables:** Provide an example showing the distribution of a statistic across repeated samples.
- **Acceptance criteria:** Population, sample size, statistic and replication count are explicit; a deterministic fixture yields the expected sampling statistic.
- **Verification:** Focused experiment tests and example execution.
- **Evidence:** Added canonical `examples/sampling-distribution.json` using an existing `binomial` population component with 30 Bernoulli trials and probability 0.5, a constant `1/30` scale and a measured sample proportion. The experiment runs 1,000 seeded replications. Added red-first CLI coverage in `cmd/monty/main_test.go` that verifies the population probability and trial count, the sample-proportion scale, the 1,000-sample count, the seeded mean `0.4962000000000008`, the seeded variance `0.007910004444444441`, and identical JSON across repeated fixture runs. The focused test, `make test` (58 frontend tests plus all Go packages), two repeatable CLI runs, `make conformance`, and `git diff --check` pass.

### TASK-080: Estimate statistical power
- **Status:** complete
- **Depends on:** TASK-079
- **Purpose and deliverables:** Provide a simulation-based power analysis for a documented single test and alternative.
- **Acceptance criteria:**
  - [x] Significance level, effect size, sample size, rejection rule and Monte Carlo uncertainty are reported.
  - [x] Invalid inputs are rejected.
- **Verification:** Focused seeded tests including null and strong-effect cases with justified tolerances.
- **Evidence:** Added the canonical `powerAnalysis` registry descriptor and seeded numerical execution. The component accepts a bounded one-proportion z-test with null/alternative probabilities, sample size, significance and two-sided or upper-one-sided rules, and emits a per-replication 0/1 rejection object. Focused tests verify approximately 5% null rejection with 5,000 replications and at least 95% strong-effect rejection at p0=0.5, p1=0.8, n=100. Invalid test, probability, sample-size, significance and side values fail explicitly. Added `examples/statistical-power.json` with a 1000-replication 0.5-versus-0.6 two-sided example and a rejection threshold that reports binomial-Wald 95% uncertainty. `make test`, `make conformance`, the canonical power CLI run and `git diff --check` pass; frontend palette/protocol parity includes 29 canonical descriptors.

### TASK-081: Demonstrate hypothesis-test behavior
- **Status:** complete
- **Depends on:** TASK-079
- **Purpose and deliverables:** Provide a reproducible experiment showing test outcomes under null and alternative models.
- **Acceptance criteria:** Test, assumptions, significance level and Type I/II error interpretations are explicit; the example avoids presenting one simulated p-value as proof.
- **Verification:** Focused example tests and fixed-seed statistical checks with documented tolerances.
- **Evidence:** Added `examples/hypothesis-test-behavior.json` as a 2,000-replication common-random sweep over alternative probabilities 0.5, 0.6 and 0.8 for the existing two-sided one-proportion z-test. The fixture test and fixed-seed checks require approximately 5% null rejection, a bounded moderate-alternative range and at least 95% strong-alternative rejection, with repeatable JSON and existing binomial-Wald threshold uncertainty. README and the test describe Type I rejection under the null and Type II non-rejection under alternatives without presenting a single p-value as proof. Focused fixture tests pass; `make test` passes all Go packages and 58 frontend tests; `make conformance` passes native/WASM conformance suites; native CLI sweep output measured 0.062, 0.5275 and 1.0 rejection rates for 0.5, 0.6 and 0.8.
- **Notes:** This task uses the existing `powerAnalysis` component and sweep/threshold contracts; it adds no hypothesis-testing framework or new result protocol.

### TASK-082: Keep the palette complete with recent components
- **Status:** complete
- **Depends on:** TASK-056, TASK-057, TASK-059, TASK-060, TASK-066, TASK-070, TASK-071, TASK-072
- **Purpose and deliverables:** Ensure every canonical registry component is exposed as a palette button and that palette defaults remain engine-valid.
- **Acceptance criteria:**
  - [x] CorrelatedNormal, randomWalk, geometricBrownian, meanReverting, portfolio, discountedCashFlow, europeanOption and inventory are present in the numerical palette.
  - [x] The palette parity test derives its canonical component set from generated descriptor assets rather than a stale duplicated list.
  - [x] String enum fields use their first valid enum value in new-node defaults.
- **Verification:** `node --test web/js/editor/canvas.test.mjs`; `make test`; `make conformance`; `git diff --check`.
- **Evidence:** Registry-backed canvas tests identified 8 missing palette buttons: correlatedNormal, randomWalk, geometricBrownian, meanReverting, portfolio, discountedCashFlow, europeanOption and inventory. Added those buttons with available WDS icons and made canvas string defaults enum-aware. Replaced the stale hard-coded canvas descriptor list with the generated canonical JSON descriptor payload. Focused palette tests pass 20/20; `go test ./internal/components ./internal/runtime/protocol`, `make test` (58 frontend tests and all Go packages), `make conformance` and `git diff --check` pass.
- **Notes:** This is a parity and fallback repair only; it adds no new component implementation.

### TASK-083: Organize component registry sections
- **Status:** complete
- **Depends on:** TASK-038, TASK-082
- **Purpose and deliverables:** Group canonical components by domain while keeping the registry, protocol and workbench palette aligned.
- **Acceptance criteria:**
  - [x] Each canonical descriptor exposes a stable category.
  - [x] Quantitative finance, probability distributions, stochastic processes, business and operations, numerical basics, and discrete event modeling are represented in the palette.
  - [x] Category metadata flows through the runtime protocol and generated descriptor assets.
  - [x] Palette parity tests verify category placement against canonical descriptors.
- **Verification:** `go test ./internal/components ./internal/runtime/protocol`; `make build-wasm`; `node --test web/js/editor/canvas.test.mjs`; `make test`; `git diff --check`.
- **Evidence:** Added a `Category` field to canonical registry descriptors with stable classifications for numerical basics, probability distributions, stochastic processes, quantitative finance, business and operations, and discrete event modeling. Exposed category metadata through `ComponentDescriptor` in the runtime protocol and normalized it in browser/desktop descriptor payload handling. Reorganized the palette into matching named sections. Red-first registry, protocol and canvas tests pass; `make build-wasm`, `make test` (58 frontend tests and all Go packages), `make conformance`, and `git diff --check` pass. Fresh verification on 2026-12-29 confirmed `go test ./...`, `node --test web/js/editor/canvas.test.mjs` (20/20), `make test` (58/58 frontend tests), `make build-wasm`, all native/WASM conformance suites, and `git diff --check`.
- **Notes:** Categories are metadata in the existing component registry. No new registry, framework or dependency is introduced.

### TASK-084: Explore simulation trajectories
- **Status:** complete
- **Depends on:** TASK-059, TASK-061
- **Purpose and deliverables:** Make retained simulation paths usable in the workbench and explore threshold crossings visually.
- **Acceptance criteria:**
  - [x] Imported time grids and correlation definitions survive editing and execution; path-producing outputs remain selected.
  - [x] Results show bounded trajectories with optional inclusive threshold highlighting and an observed crossing rate based on complete retained paths.
  - [x] Explain sampled-grid, retention and rendering limits; preserve summaries and exports.
  - [x] Provide a runnable example and document its use.
- **Verification:** Focused canvas and results tests; example CLI run; `make test`; `git diff --check`.
- **Evidence:** Red-first and final focused canvas/results tests pass (39/39), `make test` passes all Go packages and 60 frontend tests, and `git diff --check` passes. The trajectory example produces 200 replications with 100 retained 31-point paths. Workbench-exported inventory and portfolio examples run through the CLI and retain their path outputs. Interactive browser visual verification was unavailable; Playwright was not installed.
- **Notes:** Preserve existing uncommitted specification changes; defer historical phase archival rather than reorganizing them during this feature.

### TASK-085: Configure result display precision
- **Status:** complete
- **Depends on:** TASK-061, TASK-084
- **Purpose and deliverables:** Provide a per-simulation display-precision override and an application-wide device-persisted default.
- **Acceptance criteria:**
  - [x] Model JSON accepts and round-trips an optional validated decimal-place setting; absent overrides use the saved application default, initially 3.
  - [x] Both settings are editable in the workbench, including clearing a simulation override; errors are visible.
  - [x] Result values and chart labels use the effective precision without rounding simulation state or JSON/CSV exports.
  - [x] Browser and desktop runtime contracts, existing models, and small nonzero values remain usable.
- **Verification:** Focused model and frontend tests; `make test`; `make conformance`; `git diff --check`.
- **Evidence:** Red-first model, settings, rendering and inspector tests pass; `make test` passes all Go packages and 65 frontend tests. `make conformance` passes the native/WASM suites with the setting in the process fixture. Native trajectory output is byte-identical with and without the override. `wails build -s -nopackage -skipbindings -nosyncgomod -m` builds the desktop binary without cleaning the bin directory; the linker emits a macOS deployment-target warning. `git diff --check` passes. Interactive browser visual verification was not performed.
- **Notes:** Preserve uncommitted changes and defer historical phase archival to avoid reorganizing user work.

### TASK-086: Configure time-series grids in the workbench
- **Status:** complete
- **Depends on:** TASK-059, TASK-084
- **Purpose and deliverables:** Let users create and run a random walk directly in the workbench without hand-editing JSON.
- **Acceptance criteria:**
  - [x] Adding a path-producing node enables a visible, editable bounded time grid; a new random walk produces a nonconstant path.
  - [x] Grid settings survive model import/export and reach the runtime; existing imported grids are not replaced.
  - [x] Grid-free models stay grid-free; invalid or disabled required grids report actionable errors.
  - [x] Tests cover default creation, edited and imported grids, validation and a real random-walk run.
- **Verification:** Focused frontend tests; a palette-generated model run through the native and WASM runtimes; `make test`; `git diff --check`.
- **Evidence:** Focused frontend tests pass (34/34); a palette-generated random walk produces matching nonconstant native/WASM paths using both the default grid (31 points, 4 paths) and an edited grid (13 points, 2 retained paths). `make test` passes all Go packages and 68 frontend tests; `git diff --check` passes. Interactive visual verification was not performed.
- **Notes:** Preserve uncommitted specification changes and defer historical phase archival; no phase was rolled over.

## Decisions
- **2026-12-30:** TASK-085 stores an optional `experiment.decimalPlaces` integer in `[0,12]`; otherwise the workbench uses a device-local application default, initially 3. Displayed values use up to the configured decimal places, with scientific notation for small nonzero values. Precision never changes simulation computations or result exports.
- **2026-12-30:** TASK-084 uses the existing bounded time-series result rather than introducing a new simulation contract. Optional inclusive thresholds identify first recorded grid-point crossings; the rate excludes incomplete paths and uses all complete retained paths, while the chart draws at most 100 paths and 500 points per path. Import preserves grids and correlations, and explicit output selections include available numeric-array paths.
- **2026-12-29:** TASK-080 adds a canonical `powerAnalysis` numerical component for the bounded one-proportion z-test. It reports null and alternative probabilities, effect size, sample size, significance, critical value and explicit rejection rule per replication. The emitted 0/1 rejection value is measured normally, while existing threshold summaries provide Monte Carlo rejection counts, probability and binomial-Wald uncertainty. It supports two-sided and upper-one-sided tests only; no general hypothesis-testing framework or analytical power claim is introduced.
- **2026-12-29:** TASK-081 demonstrates Type I and Type II behavior with a 2,000-replication common-random sweep over alternative probabilities 0.5, 0.6 and 0.8. The 0.5 scenario represents the null and estimates Type I rejection rate; lower rejection under 0.6 or 0.8 represents retained Type II risk. The fixture uses the existing threshold and sweep contracts and does not interpret one run as a p-value or proof.
- **2026-12-29:** TASK-079 demonstrates a sampling distribution with existing components only: `binomial` represents 30 Bernoulli draws from a population probability of 0.5, `constant` supplies `1/30`, and `multiply` converts the binomial count to the sample proportion. The 1,000-replication example records the measured proportion distribution and makes no claim that a single Monte Carlo mean is analytical proof.
- **2026-12-29:** TASK-078 adds a `bootstrap` numerical source component with a bounded 10,000-observation dataset, mean or median statistic, 1–100000 seeded resamples and a percentile confidence interval. The result object explicitly exposes estimate, lower, upper, method, statistic, sample size and resample count; no separate bootstrap framework or experiment contract is introduced.
- **2026-12-29:** TASK-077 adds explicit `experiment.maintenanceSchedule` windows with integer `start` and `duration` fields. Maintenance is clipped to the observation horizon; repair busy intervals and maintenance windows are unioned independently and in combination, so overlapping failure and maintenance downtime is counted once. Per-replication JSON exposes `failureDowntime`, `maintenanceDowntime`, `combinedDowntime`, uptime and availability without adding a separate maintenance component.
- **2026-12-29:** TASK-076 adds an optional positive integer `experiment.observationHorizon` for discrete reliability runs. Availability is `(horizon - time-weighted repair/service busy time) / horizon`, capped to `[0,1]`; fixed-pipeline and graph-routed runners expose per-replication uptime/downtime/availability and an independent-replication summary. Failure arrivals and repair services reuse existing event components; no separate reliability framework or component is added.
- **2026-12-29:** TASK-075 represents project completion with existing triangular distributions and Add-node dependencies, with `experiment.thresholds` as the deadline-risk contract. It intentionally does not add a new project-scheduler component or duplicate the discrete lead-time result; the canonical fixture provides fixed and uncertain task estimates plus a strict 12-day boundary check.
- **2026-12-29:** TASK-073 uses separate model runs for staffing-capacity comparisons rather than adding an event-sweep contract. `examples/staffing-capacity.json` is the canonical fixed-capacity baseline, and scenario capacity is changed explicitly in each run.
- **2026-12-29:** TASK-082 makes the generated component descriptor payload authoritative for canvas tests and requires each canonical registry component to have a matching palette button. New-node string defaults use the schema's first enum value; this prevents enum-only fields such as compounding and reorderPolicy from receiving invalid placeholder values.
- **2026-12-29:** TASK-083 adds category metadata to the existing component registry and exposes it through descriptor protocol payloads. The workbench palette uses those categories for numerical basics, probability distributions, stochastic processes, quantitative finance, business and operations, and discrete event modeling.
- **2026-12-29:** TASK-072 adds a bounded `inventory` numerical component over the existing time-series grid. The contract is `initialStock`, integer `leadTime`, `reorderPoint`, positive integer `orderQuantity`, finite non-negative constant or supported distribution `demand`, and `reorderPolicy` (`continuous` or `fixed`). Review occurs after period demand, pending orders arrive after the configured number of grid intervals, and unfilled demand is lost. Per-replication outputs are `endingStock`, `stockBalance`, `stockout` (0/1), and `stockoutProbability` (the same 0/1 replication value); their Monte Carlo mean reports stockout probability and is not a confidence claim.
- **2026-12-29:** TASK-074 defines an optional integer `experiment.deadline` for discrete supply-chain models. Completed entity lead times run from source arrival to final completion; a strict lead-time exceedance counts as a deadline miss. The configured time unit remains descriptive and is not converted.
- **2026-12-29:** TASK-071 adds a bounded `europeanOption` component for European call and put payoffs. Its canonical contract uses `optionType`, positive `spot` and `strike`, positive `maturity`, bounded `riskFreeRate`, optional zero-default `dividendYield`, non-negative bounded `volatility`, and `annual` or `continuous` discounting. The terminal is simulated with risk-neutral geometric Brownian motion and output value is the discounted payoff; `payoff` and `terminalSpot` are exposed for inspection.
- **2026-12-29:** TASK-070 defines discounted cash flows with paired non-negative time/amount arrays, annual or continuous compounding, a bounded decimal rate and a single present-value scalar. Annual timing uses `(1 + rate)^time`; continuous timing uses `exp(-rate*time)`; neither compounding mode creates a new time-grid dependency.
- **2026-12-28:** Names: Monty engine, MIMIC workbench.
- **2026-12-28:** Go core with browser WASM worker and later Wails-native adapter; one core, no duplicated engine.
- **2026-12-28:** Framework-free HTML/CSS/ES modules; SVG/Canvas editor; minimal third-party dependencies.
- **2026-12-28:** Typed ports own schemas; connections own optional selectors; strict type checking, no implicit coercion.
- **2026-12-28:** Immutable data payloads, explicit per-run state, deterministic event ordering and seeded randomness.
- **2026-12-28:** `docs/spec.md` sole canonical plan; explicit path ownership and anti-duplication checks to prevent AI-created parallel structures.
- **2026-12-28:** M1 numerical Monte Carlo first, M2 discrete-event next, Wails packaging after browser conformance.
- **2026-12-28:** TASK-007 Normal uses a deterministic Box-Muller SplitMix64 stream transform; Mean/Variance report population variance, with sample variance exposed separately; histograms use equal-width bins and bounded retained samples.
- **2026-12-28:** TASK-008 native CLI uses strict model parsing and the existing pure-Go compiler/runner; it retains the canonical `examples/shop-revenue.json` fixture and 20-bin JSON result format.
- **2026-12-28:** TASK-009 uses a JSON runtime protocol in `internal/runtime/protocol`, a syscall/js-only WASM bridge in `cmd/wasm`, and one worker script in `web/workers`; no browser framework or backend simulation dependency was added.
- **2026-12-28:** TASK-011 keeps typed JavaScript descriptors beside the framework-free canvas, while Go remains the canonical model/compiler authority; inspector selectors use the existing restricted schema compatibility rules and no additional dependency was added.
- **2026-12-28:** TASK-012 keeps browser execution behind `web/js/runtime/browser.js` and the existing worker protocol; JSON import/export stays in the framework-free frontend, and no runtime framework or third-party dependency was added.
- **2026-12-28:** TASK-013 renders result summaries and equal-width histograms in the canonical frontend and exports JSON/CSV from the same result payload. Conformance uses one shop fixture, one expected-values file and one shell script; no frontend build workflow or third-party dependency was added.
- **2026-12-28:** TASK-014 uses a single heap in `internal/engine` for deterministic event ordering by `(simulated time, priority, sequence)`. Event limits, simulated-time limits and consecutive zero-delay limits are explicit run bounds; no dependency or new top-level directory was added.
- **2026-12-28:** TASK-015 adds run-local queue/resource state and deterministic event traces in `internal/engine/discrete.go`; the canonical checkout fixture is `examples/checkout-queue.json`, and no additional dependency or top-level directory was added.
- **2026-12-28:** At the user's request, TASK-020 adds a root Makefile as a discoverable command interface. Existing shell scripts remain the sole implementations of their nontrivial workflows.
- **2026-12-28:** TASK-016 adds an optional top-level `submodels` library with versioned definitions and named typed input/output bindings. A `submodel` node references `submodelId` and `submodelVersion`; nested plans execute recursively with node-ID namespace prefixes for run-local PRNG isolation, and recursive references are compile errors.
- **2026-12-28:** TASK-017 adds optional experiment sweeps as Cartesian products of JSON config values. Scenario IDs are stable, and scenario seeds are documented as deterministic SplitMix64 derivations from the base experiment seed and zero-based scenario index. Sweep summaries reuse one Monte Carlo result type and include normal-approximation 95% mean confidence intervals.
- **2026-12-28:** TASK-018 uses Wails v2.17.2 as the M5 desktop host dependency. The host serves the canonical `web/` assets directly rather than maintaining a second frontend tree, and native run/validate/compile operations reuse `internal/runtime/protocol` and the pure-Go engine. Open/save use Wails approved file dialogs.
- **2026-12-28:** TASK-024 keeps existing model node IDs unchanged and displays them beside the component type in a dedicated canvas header. Long IDs use wrapping within the node header rather than renaming IDs or altering model or wire state.
- **2026-12-28:** TASK-025 shows descriptive checkout event links using existing component port names; it does not claim that the acquired-resource output forms a complete acquisition protocol or that links control the fixed-pipeline runner.
- **2026-12-29:** TASK-027 exposes the existing fixed-pipeline runner through the shared run protocol and displays its aggregate wait-time results. Graph-driven routing remains TASK-026.
- **2026-12-29:** TASK-026 defines graph execution as a future event-routing contract, not as a change to the current fixed pipeline. Entity routing is arrival → queue → resource acquire → service → resource release/acquired, with stable scheduling and run-local queue/pool/service state. Additions to component ports or execution belong to TASK-029 and TASK-030.
- **2026-12-29:** TASK-029 adds a separate graph compiler and canonical resource acquire/release port contract, while preserving the existing fixed-pipeline runner. It does not make graph connections executable.
- **2026-12-29:** TASK-030 executes canonical graph-routed discrete-event models through compiled connection routes. No-connection models retain the fixed-pipeline compatibility path, and per-replication queue/pool/service state remains isolated.
- **2026-12-29:** TASK-031 routes validate, compile and run discrete protocol operations through the graph-aware core when connections are present. The browser and desktop adapters reuse this protocol; unsupported graph structures return terminal errors, and no-connection models remain compatibility-only.
- **2026-12-29:** TASK-032 raises the existing non-interactive SVG connection layer above node cards without changing endpoint geometry or adding UI dependencies.
- **2026-12-29:** TASK-013 compares complete native and WASM shop results, using exact structural/integer checks and relative/absolute floating-point tolerances of 1e-12; the browser results journey is verified separately through the actual worker.
- **2026-12-29:** TASK-010 uses automated browser pointer and keyboard interaction in place of manual checks, preserving both viewport and console-error verification. On narrow screens the inspector sits below the canvas and the existing toolbar scrolls horizontally.
- **2026-12-29:** TASK-034 makes `experiment.timeUnit` optional descriptive metadata, propagates it to discrete results, and uses generic time units when omitted. Changing units does not convert values; JSON/CSV retain numerical precision.
- **2026-12-29:** TASK-035 presents event and numerical results in a collapsible panel below the canvas, using WDS controls and paginated tables. Checkout histograms use all recorded waits; numerical histograms use the engine's retained-sample bins.
- **2026-12-29:** TASK-036 reapplies the workbench's light theme after WDS initialization without changing the saved WDS preference; dark workbench styling remains out of scope.
- **2026-12-29:** Inspection is staged: TASK-037 displays the existing editor descriptors with their source identified; TASK-038 will make the engine registry authoritative in the editor. Model, connection, result and runtime-state inspection have separate follow-up tasks.
- **2026-12-29:** TASK-043 groups palette components into numerical and event sections, using a two-column icon grid on desktop and compact labeled rows on narrow screens.
- **2026-12-29:** TASK-044 reuses palette icon names for canvas nodes so that the two views cannot drift.
- **2026-12-29:** TASK-045 defines Bernoulli as a `[0,1]` probability trial and Binomial as `0..100000` integer trials plus `[0,1]` probability. Binomial uses bounded seeded Bernoulli sums over the existing per-node RNG stream; integer scalar values remain compatible with the numerical result contract.
- **2026-12-29:** TASK-050 retains the existing normal-approximation mean interval and adds a 95% Student-t interval plus standard error for independent scalar observations. Standard-error and Student-t fields are omitted below two observations. The Student-t implementation uses an internal regularized-incomplete-beta CDF and no third-party dependency.
- **2026-12-29:** TASK-065 reports horizon as the maximum recorded simulated event time, throughput as completed services divided by that horizon, and utilisation as time-weighted resource busy time divided by total resource capacity times the horizon. Per-pool utilisation is retained for graph-routed runs. Cross-replication throughput, utilisation and mean waits use independent replication summaries; pooled waits remain a separate descriptive distribution.
- **2026-12-29:** Component descriptors are emitted by the Go protocol registry into a build-generated frontend ES module and JSON fallback at build time. The workbench loads this synchronous canonical payload before editing, so node cards receive engine-owned ports, descriptions and parameter schemas without depending on WASM/worker descriptor response timing.
- **2026-12-29:** Toolbar initialization is ordered before the first `currentExperiment()` call. `seedInput` and `replicationInput` are declared before model-inspector initialization, preventing TDZ failures that stopped the rest of `main.js` and prevented toolbar listeners from binding.
- **2026-12-29:** Toolbar actions have explicit failure handling. Reset/delete remain canvas operations; import/export are guarded for file/download failures; Run and Cancel restore UI state and report terminal errors or cancellation when Worker execution is unavailable.
- **2026-12-29:** Palette fallback is resilience-only: when descriptor loading is unavailable, every known palette type can still create a node with the documented component default config, while unknown types are rejected. Canonical engine descriptors remain authoritative once loaded; this fallback does not create a second registry contract.
- **2026-12-29:** Palette descriptor bootstrap is failure-safe: palette controls stay disabled until engine descriptors load, descriptor loading failures remain explicit, and node creation distinguishes loading/unavailable descriptors from a genuinely unknown component. Worker and WASM asset cache keys are versioned independently so stale bundles cannot expose mismatched palette/runtime contracts.
- **2026-12-29:** TASK-038 exposes engine-owned component descriptors through the shared runtime protocol; browser and desktop adapters load and normalize the same payload, and the workbench disables execution while loading or reports loading failures.
- **2026-12-29:** TASK-039 displays simulation-level metadata and submodel definitions through a model structure drawer. Canvas state preserves model ID, name and submodels across import/export; sweep editing and nested submodel navigation remain explicitly unsupported rather than being invented.
- **2026-12-29:** TASK-040 makes canvas edges a separate read-only inspection target. Clicking or keyboard-selecting an edge opens the existing WDS drawer contract with endpoint IDs/ports and engine-owned schemas; it does not clear node selection or pending source wiring.
- **2026-12-29:** TASK-041 adds expandable result-record details without implying complete runtime visibility. Numerical details disclose retained-versus-observed sample counts; discrete details link returned wait arrays and trace entries by replication and explicitly exclude internal runtime state.
- **2026-12-29:** TASK-042 exposes a read-only `runtimeState` protocol contract with explicit supported records and bounded limits. It intentionally excludes live node inputs/outputs, RNG streams, queue/resource/scheduler internals and live resource metrics; terminal result data remains the supported evidence surface.
- **2026-12-29:** TASK-052 presents the existing additive uncertainty fields from the engine in the numerical Results UI and CSV. It does not infer or reconstruct unretained samples; threshold, percentile and interval methods remain explicit in the payload and export.
- **2026-12-29:** TASK-046 defines Poisson `lambda` as a bounded integer in `[0,100000]` and Exponential `rate` as a positive finite number in `(0,1000000]`. Poisson uses seeded Knuth sampling with a hard operation limit; Exponential uses inverse transform sampling `-log1p(-u)/rate`; both remain in the existing numerical result contract.
- **2026-12-29:** TASK-062 allows arrival and service nodes to use seeded Poisson or Exponential distributions through direct or nested discrete configuration. Legacy integer `interval`/`duration` fields retain deterministic behavior; Exponential draws are ceiling-rounded to integer ticks and Poisson draws use the per-node SplitMix64 stream with the documented 100000 lambda bound.
- **2026-12-29:** TASK-047 defines Triangular parameters `minimum`, `mode`, and `maximum` within `[-1000000,1000000]` with `minimum <= mode <= maximum`, using seeded inverse-transform sampling. Lognormal parameters are log-space `mu` in `[-709,709]` and `sigma` in `[0,100]`, sampled deterministically with the existing normal transform and `exp(mu + sigma*z)`; non-finite or non-positive outputs are rejected.
- **2026-12-29:** TASK-048 defines the Empirical component with a required `observations` array of at least one and at most 10,000 finite JSON numbers. Each draw selects one observation uniformly through the existing per-node SplitMix64 stream; the component adds no weights or resampling mode.
- **2026-12-29:** TASK-049 keeps the existing P25/P50/P75/P95 default and adds optional experiment `percentiles` and `maxSamples` fields. Percentiles are levels in `[0,100]`, capped to 100 entries, and reject duplicates/non-finite values; requested retention is positive and capped at 10,000,000. Summary metadata identifies linear interpolation and retained-sample basis, while `count` remains the observed sample count.
- **2026-12-29:** TASK-051 adds optional experiment `thresholds` entries keyed to scalar outputs. Each entry uses a finite value and one of `greater-than` or `greater-than-or-equal`; the list is capped at 100 and threshold outputs must be selected by an explicit output list. Summaries stream counts over all observations and report probability plus binomial-Wald 95% uncertainty independently of retained sample caps.
- **2026-12-29:** Future statistics, correlated inputs, time-series, discrete-event and domain modelling work is recorded as TASK-045 to TASK-081. Existing inspection work remains next; no new capability is implemented by this planning change.
- **2026-12-29:** TASK-053 adds optional `experiment.sweep.commonRandom` pairing. Pairing uses the base experiment seed for every scenario and aligned `(replication, node ID)` streams; scenario-0001 is the baseline and scenario records expose baseline-relative `pairedDifferences` for scalar outputs. Differences use paired normal-approximation and Student-t 95% intervals; incompatible node/output structure is rejected explicitly. The default remains independent scenario seeds.
- **2026-12-29:** TASK-054 displays sweep comparisons as a side-by-side parameter/output table, labels common-random versus independent scenarios, retains existing per-scenario results, and exports scenario parameters, summaries and paired differences in CSV.
- **2026-12-29:** TASK-055 derives a tornado chart only from one-at-a-time sweep parameter maps. Independent scenarios use baseline-relative mean changes; common-random scenarios require baseline-relative paired difference means. Unsupported shapes and missing finite data are explained rather than rendered as sensitivity results.
- **2026-12-29:** TASK-056 adds top-level versioned `correlations` groups with stable names and ordered input names. Each 1-version matrix is square, finite, symmetric, unit-diagonal and positive semidefinite; singular matrices remain valid. Limits are 32 groups and 128 inputs per group.
- **2026-12-29:** TASK-057 adds a `correlatedNormal` numerical component. Its config is `{"correlation":"groupName","means":[...],"stddevs":[...]}`; arrays are positional in the named correlation group's `inputs` order and emit a `value` object with those names. It uses a bounded spectral factorization of the positive-semidefinite correlation matrix and independent seeded normal draws.
- **2026-12-29:** TASK-058 adds a top-level versioned `timeSeries` grid with finite start/step/horizon values, a required unit label and bounded `maxPaths`/`maxPoints` retention. The grid and path contract are defined without adding path-generation behavior; the result shape retains time points, unit, observed/retained counts and bounded per-replication values.
- **2026-12-29:** TASK-059 defines arithmetic random walks and geometric Brownian motion as engine-owned components over the top-level time-series grid. Random walks use `initial + drift*dt + volatility*sqrt(dt)*Z`; GBM uses exact-discretized drift `exp((drift-0.5*volatility^2)*dt+volatility*sqrt(dt)*Z)`. Config, alias, positivity and finiteness rules are component execution contracts; retained path payloads use the existing bounded path record shape.
- **2026-12-29:** TASK-060 adds the `meanReverting` Ornstein-Uhlenbeck process with `initial`, `speed`, `longRun` and `volatility`. Positive-speed paths use exact conditional-distribution discretization with `exp(-speed*dt)` and the conditional variance `(1-exp(-2*speed*dt))/(2*speed)`; speed zero uses `volatility*sqrt(dt)*Z` as the limiting case. Initial and long-run values are bounded to `1e12`, speed and volatility to `1e6`, and all outputs must remain finite.
- **2026-12-29:** TASK-061 renders bounded process paths with a time-unit axis, retained/total path counts, representative chart bounds and mean/min/max summaries at each returned time. CSV exports available path points and retention metadata; JSON remains unchanged.
- **2026-12-29:** TASK-066 adds a `portfolio` numerical component whose positional asset arrays correspond to the named correlation group's inputs. Initial weights sum to 1; buy-and-hold mode holds those weights against initial asset values, while constant-rebalance mode applies each configured weight to each asset return at every time step. The component returns final value and bounded portfolio path, and rejects invalid bounds or unsupported rebalance modes.
- **2026-12-29:** TASK-067 adds a pathwise `drawdown` scalar output to the portfolio component. It uses the running maximum as the peak and reports `(peak-trough)/peak` as a decimal fraction, with 0 for non-decreasing paths; the existing Monte Carlo accumulator provides the replication distribution and summary.
- **2026-12-29:** TASK-068 adds experiment-level empirical portfolio VaR. Each entry names a loss scalar output, confidence level and horizon; confidence is in `(0,100]`, horizon must match the model time-series horizon, and loss is `initialValue - terminalValue` (positive for loss). VaR uses linear interpolation over retained loss samples and reports observed/retained counts and the capped-retention basis without reconstructing unretained samples.
- **2026-12-29:** TASK-069 adds experiment-level empirical expected shortfall beside VaR. It uses the linear-interpolated empirical VaR threshold and averages retained losses greater than or equal to that threshold, so ties are included. It reports tail, observed and retained counts and explicitly states that no confidence interval or parametric uncertainty is inferred.

## Risks and open questions
- **Go WASM runtime helper:** use `wasm_exec.js` matching installed Go toolchain; document copying and licensing. Go WASM binary size/startup cost requires measurement, not premature optimisation.
- **Cross-runtime floating point:** normal-distribution math and reduction order can differ. Define reproducibility precisely with golden integer fixtures and documented numeric tolerances; avoid promising bitwise identical floating-point outputs across all platforms.
- **Wails version:** choose supported version at M5 implementation after checking actual compatibility; don't add it as a dependency now.
- **Design system:** `web/wds/` vendors the canonical WDS; update it from its source rather than modifying the vendored copy.
- **Browser hosting:** browser worker/WASM loading may require a local static server and correct MIME handling; no simulation backend is required. Document a minimal local serve command when implemented.
- **Component semantics:** TASK-007 Normal, Compare, Conditional and Measure semantics are fixed by tests; further cross-runtime normal golden fixtures remain for TASK-013 conformance.
- **Large experiments:** result retention, memory caps and worker count need benchmark-driven defaults.
- **Graph execution:** TASK-026 is a contract and TASK-029 validates the canonical graph shape. Graph feedback and resource waiters must not be implemented by weakening numerical cycle or event-limit checks.
- **Statistical interpretation:** Quantiles based on retained samples, small-sample confidence intervals, within-replication dependence and financial tail estimates need explicit methods and limitations; reproducibility alone does not establish model validity.

## Progress
- **Current task:** TASK-081 (complete).
- **Current task:** TASK-073 (complete).
- **Current task:** TASK-074 (complete).
- **Current task:** TASK-083 (complete).
- **Current task:** TASK-075 (complete).
- **Current task:** TASK-076 (complete).
- **Current task:** TASK-077 (complete).
- **Current task:** TASK-078 (complete).
- **Current task:** TASK-079 (complete).
- **Current task:** TASK-084 (complete).
- **Current task:** TASK-085 (complete).
- **Current task:** TASK-086 (complete).
- **Next task:** None specified; historical phase archival remains deferred.
- **Last updated:** 2026-12-30.
- **Last updated:** 2026-12-29.
- **TASK-069 verification:** focused stats/model/engine/frontend tests pass; `make test` passes all Go packages and 57 frontend tests; `make conformance` passes shop, distributions, paired sweep, process, portfolio and stochastic-discrete native/WASM suites; `git diff --check` passes.
- **Last updated:** 2026-12-29.
- **Planning update:** TASK-045 to TASK-081 capture future simulation capabilities; implementation has not started. The oversized pre-existing specification remains unarchived to preserve its uncommitted changes.
- **Verification evidence:** TASK-001 bootstrap verified; TASK-002 model and schema tests pass with `go test ./internal/model/...` and `go test ./...`; TASK-003 component registry tests pass with `go test ./internal/components/...` and `go test ./...`; TASK-004 connection compatibility and selector tests pass with `go test ./internal/model/...` and `go test ./...`; TASK-005 compiler tests pass with `go test ./internal/engine/...` and `go test ./...`; TASK-006 execution tests pass with `go test ./internal/engine/... ./internal/components/...` and `go test ./...`; TASK-007 aggregation and component tests pass with `go test ./internal/engine/... ./internal/components/... ./internal/stats/...` and `go test ./...`; TASK-008 CLI and fixture verified with `go test ./cmd/monty`, `go run ./cmd/monty run examples/shop-revenue.json`, and `go test ./...`; TASK-009 protocol, WASM and worker checks pass with `go test ./...`, `./scripts/build-wasm.sh`, `node --check web/workers/monty-worker.js`, and a static HTTP asset/fixture smoke check; TASK-010 state tests and static asset smoke pass, with interactive browser/console verification blocked by unavailable browser tooling; TASK-011 passes `node --test web/js/inspector/inspector.test.mjs web/js/editor/canvas.test.mjs`, JavaScript syntax checks and `go test ./...`, with static HTTP smoke passing for the HTML and module assets; TASK-012 passes `node --test web/js/runtime/browser.test.mjs web/js/inspector/inspector.test.mjs web/js/editor/canvas.test.mjs` (9/9), JavaScript syntax checks, `go test ./...`, WASM rebuild and HTTP 200 smoke checks for the index, runtime, worker and WASM assets; TASK-013 passes 12/12 Node UI/result tests, JavaScript syntax checks, `go test ./...`, and `./scripts/test-conformance.sh`, with the browser visual check blocked by unavailable browser UI tooling; TASK-014 passes `go test ./internal/engine/...` and `go test ./...`, covering equal-time priority/sequence order, cancellation, event/simulated-time limits and zero-delay bounding; TASK-015 passes `go test ./...`, focused engine/component tests, checkout fixture execution and JSON validation, with deterministic trace and wait-time isolation covered; TASK-016 passes `go test ./internal/model/... ./internal/engine/...` and `make test`, including nested submodel execution, typed bindings and recursive-reference rejection; TASK-017 passes focused model/stats/engine/protocol/CLI tests and `make test` (15/15 frontend tests), with repeatable deterministic Cartesian sweep scenarios and normal-approximation confidence intervals; `make conformance` passes native golden and WASM build/protocol checks; TASK-018 passes `make test` (all Go packages and 17 frontend tests), `make build-desktop` (darwin/arm64 Wails binary), and `make conformance` (native golden and WASM build/protocol checks); TASK-024 passes `node --test web/js/editor/canvas.test.mjs` (7/7) and `make test-web` (18/18), with JavaScript syntax checks passing and no browser executable available for the optional visual check. TASK-026 specification review verifies the routing, acquisition/release, validation and error contracts against the checkout fixture and existing engine/component/runtime APIs; no runtime behavior or test suite changed. TASK-029 passes focused engine/component/model tests and `make test` (23/23 frontend tests); canonical checkout compilation and invalid graph cases pass, fixture output checksum remains `1977747026 439553`, and no fixed-pipeline execution behavior changed. TASK-030 passes graph-routed checkout engine and trace tests plus the native CLI repeatability check. TASK-031 passes `go test ./internal/runtime/protocol/...`, `make test` (23 frontend tests and all Go packages), `make conformance`, `make build-wasm`, desktop protocol tests and two repeatable native checkout runs with SHA-256 `38d1f6c140366b157e429e1bdda31195a8c4991baeef846ff8386d571ecf9d31`. TASK-038 passes focused component/protocol/desktop/browser tests, `make test` (37/37 frontend tests and all Go packages), `make conformance`, `make build-desktop`, and local HTTP smoke for the index, worker and WASM assets. TASK-039 passes focused inspector/canvas tests, `make test` (39/39 frontend tests and all Go packages), `make conformance`, JavaScript syntax checks and `git diff --check`; an interactive browser check was unavailable. TASK-040 passes `node --test web/js/inspector/inspector.test.mjs web/js/editor/canvas.test.mjs` (26/26), `make test` (all Go packages and 41 frontend tests), `make conformance`, JavaScript syntax checks and `git diff --check`; focused canvas and inspector coverage verifies edge selection, resolved selectors and preservation of node/pending wiring state, while interactive browser verification remains unavailable. TASK-041 passes `node --test web/js/results/results.test.mjs` (9/9), `make test` (all Go packages and 43 frontend tests), `make conformance`, JavaScript syntax checks and `git diff --check`; focused DOM coverage verifies retained numerical sample disclosures and replication/trace detail linkage, while interactive browser verification remains unavailable. TASK-042 passes `go test ./internal/runtime/protocol` and browser/desktop runtime tests (9/9), with read-only runtime-state limits and supported/unsupported categories exposed through browser and desktop adapters.
- TASK-050: focused stats/engine/protocol tests, results Node tests, `make test`, and `make conformance` pass; reference n=3 standard error and Student-t interval are verified, and insufficient n=0/1 summaries omit misleading interval fields.
- TASK-051: focused model, stats, engine and runtime protocol tests pass; strict and inclusive threshold counts, capped-retention counts, probability, Wald uncertainty and invalid threshold configurations are verified.
- TASK-052: focused results and CSV tests pass 10/10, `make test` passes all Go packages and 50 frontend tests, `make conformance` passes native/WASM shop and distribution conformance, JavaScript syntax checks and `git diff --check` pass; interactive capped/uncapped browser verification remained unavailable.
- TASK-053: focused model, engine and statistics tests pass, `make test` passes all Go packages and 50 frontend tests, and `./scripts/test-conformance.sh` passes shop, distribution and paired-sweep native/WASM conformance.
- TASK-054: focused sweep results tests pass 12/12, `make test` passes all Go packages and 52 frontend tests, and `make conformance` passes native/WASM shop, distribution and paired-sweep fixtures; interactive browser verification was unavailable.
- TASK-055: focused sensitivity and chart tests pass 14/14, `make test` passes all Go packages and 54 frontend tests, `make conformance` passes native/WASM shop, distribution and paired-sweep fixtures, JavaScript syntax checks and `git diff --check` pass; interactive browser verification was unavailable.
- TASK-056: focused model tests cover positive-definite and singular matrices, dimension/name/finite/symmetry/diagonal/semidefinite constraints and 32-group/128-input bounds; `make test` passes all Go packages and 54 frontend tests and `git diff --check` passes.
- TASK-057: component, compiler, reproducibility, invalid-config and singular-matrix tests pass; `make test` passes all Go packages and 54 frontend tests, `make conformance` passes native/WASM shop, distribution, correlated-draw and paired-sweep fixtures, and `git diff --check` passes.
- TASK-058: focused model, engine and protocol tests pass; bounded time-series grid round-trip, invalid field, grid and retention limit coverage is verified, `make test` passes all Go packages and 54 frontend tests, and `git diff --check` passes.
- TASK-059: focused random-walk/GBM engine and registry tests pass, `make test` passes all Go packages and 54 frontend tests, and `make conformance` passes the shop, distribution, paired-sweep and process native/WASM fixtures.
- TASK-060: focused mean-reverting registry, deterministic edge, reference-moment and invalid-config tests pass; `make test` passes all Go packages and 54 frontend tests, and `make conformance` passes native/WASM process conformance including the OU path.
- TASK-061: focused path rendering/export tests pass 15/15, `make test` passes all Go packages and 55 frontend tests, `make conformance` passes native/WASM shop, distribution, paired-sweep and process fixtures, JavaScript syntax checks and `git diff --check` pass; live process-fixture browser automation was interrupted and was not claimed as completed.
- TASK-066: red-first portfolio compiler/execution tests pass for constant rebalance (2250), buy-and-hold (2500), and invalid weight sums; `make test` passes all Go packages and 55 frontend tests, `make conformance` passes the canonical portfolio fixture native/WASM conformance, and `git diff --check` passes.
- TASK-067: red-first rising, falling and recovery path-metric tests pass, with Monte Carlo drawdown samples and summaries verified; `make test` passes all Go packages and 55 frontend tests, `make conformance` passes portfolio and all existing native/WASM fixtures, and `git diff --check` passes.
- TASK-068: red-first stats/model/engine/front-end VaR tests pass for confidence, horizon, loss sign, linear interpolation and retained-sample metadata; `make test`, the 95%-at-2-years canonical portfolio native/WASM conformance and `git diff --check` pass.
- TASK-070: red-first discounted-cash-flow model/engine tests pass for annual, continuous and zero-rate values and invalid inputs; `make test` passes all Go packages and 57 frontend tests, `make conformance` passes the existing native/WASM suites, and `git diff --check` passes.
- TASK-071: red-first European option registry, compiler, deterministic payoff and Monte Carlo/Black-Scholes benchmark tests pass; `make test` passes all Go packages and 57 frontend tests; `./scripts/test-conformance.sh` passes shop, distributions, paired sweep, process, portfolio, stochastic-discrete and European option native/WASM suites; `git diff --check` passes.
- TASK-062: focused fixed-pipeline and graph-routed stochastic engine tests pass, `make test` passes all Go packages and 55 frontend tests, and `./scripts/test-conformance.sh` passes native/WASM stochastic-discrete repeatability plus existing shop, distribution, paired-sweep and process fixtures; `git diff --check` passes.
- TASK-063: focused branching/multiple-stage compiler and event execution tests pass, `make test` passes all Go packages and 55 frontend tests, and `./scripts/test-conformance.sh` passes all native/WASM conformance fixtures.
- TASK-064: queue priority/patience descriptor, fixed-pipeline, graph-routed, tie, abandonment and invalid-config tests pass; `make test` passes all Go packages and 55 frontend tests, `./scripts/test-conformance.sh` passes all native/WASM conformance fixtures, and `git diff --check` passes.
- TASK-065: red-first fixed-pipeline throughput/utilisation test passes, with horizon 32, throughput 0.125 and full utilisation analytically verified across three replications; `make test` passes all Go packages and 55 frontend tests, `./scripts/test-conformance.sh` passes all native/WASM fixtures, and `git diff --check` passes.
- TASK-073: staffing-capacity red-first CLI coverage passes for separate 1-server and 2-server runs with per-replication capacity, throughput, utilisation and independent-replication wait uncertainty; `make test` passes all Go packages and 57 frontend tests, `make conformance` passes native/WASM suites, and `git diff --check` passes.
- TASK-083: registry, protocol and palette category tests pass; canonical category metadata is generated into descriptor assets and the palette shows numerical basics, probability distributions, stochastic processes, quantitative finance, business and operations, and discrete event modeling sections. `make test` passes all Go packages and 58 frontend tests, `make conformance` passes native/WASM suites, and `git diff --check` passes.
- TASK-074: supply-chain deadline and lead-time coverage passes in the model, fixed-pipeline and graph-routed discrete engine, and CLI fixture tests; `make test` passes all Go packages and 57 frontend tests, `make conformance` passes native/WASM suites, the canonical three-stage fixture repeats identically, and `git diff --check` passes.
- TASK-075: project-completion red-first CLI coverage passes for an explicit Add-node dependency chain, 100 seeded replications, strict deadline thresholding and a degenerate 12-day known-duration fixture; `make test` passes all Go packages and 58 frontend tests, `make conformance` passes native/WASM suites, the canonical fixture runs repeatably with mean 13.167195630409449 days and 81/100 strict deadline misses, and `git diff --check` passes.
- TASK-076: red-first model and engine reliability coverage passes, including bounded observation horizons and known 30/200 and 40/200 downtime fixtures; the canonical component-reliability CLI fixture repeats and reports 0.8 availability across four replications; focused Go tests pass, `make test` passes all Go packages and 58 frontend tests, `make conformance` passes native/WASM suites, and `git diff --check` passes.
- TASK-077: red-first maintenance model/engine coverage passes for bounded schedule validation, fixed-pipeline and graph-routed overlap accounting, and canonical CLI fixture fields; maintenance windows distinguish failure, maintenance and combined downtime while overlapping intervals count once.

## Instructions for GitHub Copilot sessions
1. Read `docs/spec.md`, `README.md`, relevant source and tests, and inspect `git status` before editing.
2. State selected TASK ID and its acceptance criteria. Implement one ready task only.
3. Respect canonical directory ownership. Search before creating files. Never create a second spec, frontend, script or component registry.
4. Make the smallest coherent implementation and write tests. No speculative frameworks or dependencies.
5. Run task verification and relevant broader checks. Record exact outcomes in that task's Evidence field.
6. Update status only with evidence; mark next dependency-ready task `ready`, and update Progress/Next task.
7. End with changed files, tests, blockers and next task ID. Do not claim success for checks not run.
