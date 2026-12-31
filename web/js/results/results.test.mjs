import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";

import {
  buildSensitivityRows,
  resultToCSV,
  resultToJSON,
  histogramRows,
  renderResults,
  waitHistogram,
} from "./results.mjs";

const result = {
  count: 3,
  summaries: {
    "measurement/value": {
      count: 3,
      mean: 12.5,
      variance: 4,
      min: 10,
      max: 15,
      sampleVariance: 6,
      standardError: 1.4142135623730951,
      meanConfidenceInterval95: {
        method: "normal-approximation-95",
        lower: 10.0,
        upper: 15.0,
        sampleSize: 3,
        assumptions: "independent-observations",
      },
      meanStudentTConfidenceInterval95: {
        method: "student-t-95-independent-observations",
        lower: 9.0,
        upper: 16.0,
        sampleSize: 3,
        degreesOfFreedom: 2,
        assumptions: "independent-observations",
      },
      quantiles: { P25: 11, P50: 12.5, P75: 14, P95: 15 },
    },
  },
  histograms: {
    "measurement/value": {
      count: 3,
      bins: [
        { min: 10, max: 12.5, count: 1 },
        { min: 12.5, max: 15, count: 2 },
      ],
    },
  },
  samples: { "measurement/value": [10, 12.5, 15] },
};

test("workbench loads a versioned results module after upgrades", async () => {
  const index = await readFile(new URL("../../index.html", import.meta.url), "utf8");
  const entry = index.match(/<script type="module" src="([^"]*\/main\.js[^"]*)"/)?.[1];
  assert.ok(entry, "workbench entry point is present");
  const entryURL = new URL(entry, new URL("../../index.html", import.meta.url));
  assert.ok(entryURL.search, "workbench entry point must bypass older cached versions");

  const main = await readFile(entryURL, "utf8");
  const renderer = main.match(/from "([^"]*\/results\/results\.mjs[^"]*)"/)?.[1];
  assert.ok(renderer, "results module import is present");
  const rendererURL = new URL(renderer, entryURL);
  assert.ok(rendererURL.search, "results module must bypass older cached versions");
  assert.equal(typeof (await import(rendererURL.href)).renderResults, "function");
});

test("result exports remain deterministic JSON", { concurrency: true }, () => {
  const text = resultToJSON(result);
  assert.deepEqual(JSON.parse(text), result);
  assert.equal(text.endsWith("\n"), true);
});

test("result CSV includes scalar rows and histograms", { concurrency: true }, () => {
  const csv = resultToCSV(result);
  assert.match(csv, /^output,replication,kind,value,count/);
  assert.match(csv, /measurement\/value,1,summary,count,3/);
  assert.match(csv, /measurement\/value,1,summary,standardError,1\.4142135623730951/);
  assert.match(csv, /measurement\/value,1,summary,studentT95Lower,9/);
  assert.match(csv, /measurement\/value,1,sample,10,/);
  assert.match(csv, /measurement\/value,1,histogram,10,1/);
});

test("result CSV identifies percentiles, uncertainty, thresholds and retention", { concurrency: true }, () => {
  const capped = {
    count: 4,
    summaries: {
      "measurement/value": {
        count: 4,
        retained: 2,
        mean: 2,
        variance: 1,
        min: 1,
        max: 3,
        quantiles: { P10: 1, P90: 3 },
        quantileMethod: "linear-interpolation",
        quantileBasis: "retained-samples-capped",
        meanConfidenceInterval95: {
          method: "normal-approximation-95",
          lower: 0,
          upper: 4,
          sampleSize: 4,
          assumptions: "independent-observations",
        },
        thresholds: [{
          value: 2,
          comparison: "greater-than",
          count: 2,
          probability: 0.5,
          standardError: 0.25,
          method: "binomial-wald-95",
          confidenceInterval95: {
            method: "binomial-wald-95",
            lower: 0,
            upper: 1,
            sampleSize: 4,
            assumptions: "independent-replications",
          },
        }],
      },
    },
    samples: { "measurement/value": [1, 3] },
  };
  const csv = resultToCSV(capped);
  assert.match(csv, /measurement\/value,1,summary,retained,2,/);
  assert.match(csv, /measurement\/value,1,summary,quantileMethod,linear-interpolation,/);
  assert.match(csv, /measurement\/value,1,summary,quantileBasis,retained-samples-capped,/);
  assert.match(csv, /measurement\/value,1,summary,P10,1,/);
  assert.match(csv, /measurement\/value,1,summary,P90,3,/);
  assert.match(csv, /measurement\/value,1,summary,normal95Lower,0,/);
  assert.match(csv, /measurement\/value,1,summary,normal95Upper,4,/);
  assert.match(csv, /measurement\/value,1,threshold,count,2,/);
  assert.match(csv, /measurement\/value,1,threshold,probability,0\.5,/);
  assert.match(csv, /measurement\/value,1,threshold,standardError,0\.25,/);
  assert.match(csv, /measurement\/value,1,threshold,95Lower,0,/);
  assert.match(csv, /measurement\/value,1,threshold,95Upper,1,/);
  assert.match(csv, /measurement\/value,1,threshold,comparison,greater-than,/);
  assert.match(csv, /measurement\/value,1,threshold,value,2,/);
});

test("VaR results identify confidence, horizon, loss sign and sample retention", { concurrency: true }, () => {
  const risk = {
    count: 4,
    summaries: {
      "portfolio/loss": { count: 4, retained: 4, mean: -1250, variance: 0, min: -1250, max: -1250 },
    },
    samples: { "portfolio/loss": [-1250, -1250, -1250, -1250] },
    valueAtRisk: {
      "portfolio/loss@confidence-95": {
        output: "portfolio/loss",
        confidence: 95,
        horizon: 2,
        horizonUnit: "years",
        value: -1250,
        lossSignConvention: "initialValueMinusTerminalValuePositiveForLoss",
        quantileMethod: "linear-interpolation",
        quantileBasis: "retained-samples-all",
        observedSampleCount: 4,
        retainedSampleCount: 4,
      },
    },
  };
  const csv = resultToCSV(risk);
  assert.match(csv, /portfolio\/loss,1,valueAtRisk,confidence,95/);
  assert.match(csv, /portfolio\/loss,1,valueAtRisk,horizon,2,years/);
  assert.match(csv, /portfolio\/loss,1,valueAtRisk,value,-1250/);
  assert.match(csv, /portfolio\/loss,1,valueAtRisk,observedSampleCount,4/);
  assert.match(csv, /portfolio\/loss,1,valueAtRisk,retainedSampleCount,4/);
});

test("expected shortfall results identify tail boundary, sample counts and uncertainty limits", { concurrency: true }, () => {
  const risk = {
    count: 4,
    summaries: {
      "portfolio/loss": { count: 4, retained: 4, mean: 36, variance: 0, min: 36, max: 36 },
    },
    samples: { "portfolio/loss": [36, 36, 36, 36] },
    expectedShortfall: {
      "portfolio/loss@confidence-95": {
        output: "portfolio/loss",
        confidence: 95,
        horizon: 2,
        horizonUnit: "years",
        value: 36,
        lossSignConvention: "initialValueMinusTerminalValuePositiveForLoss",
        quantileMethod: "linear-interpolation",
        quantileBasis: "retained-samples-all",
        tailBoundaryMethod: "losses-greater-than-or-equal-to-interpolated-var",
        tailSampleCount: 4,
        observedSampleCount: 4,
        retainedSampleCount: 4,
        uncertaintyMethod: "none-empirical-retained-sample-tail",
      },
    },
  };
  const csv = resultToCSV(risk);
  assert.match(csv, /portfolio\/loss,1,expectedShortfall,confidence,95/);
  assert.match(csv, /portfolio\/loss,1,expectedShortfall,horizon,2,years/);
  assert.match(csv, /portfolio\/loss,1,expectedShortfall,value,36/);
  assert.match(csv, /portfolio\/loss,1,expectedShortfall,tailBoundaryMethod,losses-greater-than-or-equal-to-interpolated-var/);
  assert.match(csv, /portfolio\/loss,1,expectedShortfall,tailSampleCount,4/);
  assert.match(csv, /portfolio\/loss,1,expectedShortfall,uncertaintyMethod,none-empirical-retained-sample-tail/);
});

test("one-at-a-time sensitivity ranks known effects and rejects Cartesian shapes", () => {
  const sweep = {
    pairing: {
      mode: "common-random-numbers",
      baselineScenarioId: "scenario-0001",
      seed: "42",
    },
    scenarios: [
      {
        id: "scenario-0001",
        parameters: { price: 10, volume: 100 },
        result: { summaries: { revenue: { mean: 1000 } } },
      },
      {
        id: "scenario-0002",
        parameters: { price: 20, volume: 100 },
        result: { summaries: { revenue: { mean: 2000 } } },
        pairedDifferences: { revenue: { mean: 900 } },
      },
      {
        id: "scenario-0003",
        parameters: { price: 10, volume: 150 },
        result: { summaries: { revenue: { mean: 1500 } } },
        pairedDifferences: { revenue: { mean: 500 } },
      },
    ],
  };
  const analysis = buildSensitivityRows(sweep);
  assert.equal(analysis.status, "supported");
  assert.equal(analysis.rows.length, 2);
  assert.deepEqual(
    analysis.rows.map((row) => [row.parameter, row.effect, row.direction]),
    [["price", 900, "positive"], ["volume", 500, "positive"]],
  );

  const cartesian = {
    scenarios: [
      { id: "baseline", parameters: { price: 10, volume: 100 }, result: { summaries: { revenue: { mean: 100 } } } },
      { id: "both", parameters: { price: 20, volume: 150 }, result: { summaries: { revenue: { mean: 200 } } } },
    ],
  };
  const unsupported = buildSensitivityRows(cartesian);
  assert.equal(unsupported.status, "unsupported");
  assert.match(unsupported.reason, /one-at-a-time/i);
});

test("sweep CSV identifies scenarios, pairing and paired differences", { concurrency: true }, () => {
  const sweep = {
    pairing: {
      mode: "common-random-numbers",
      baselineScenarioId: "scenario-0001",
      seed: "42",
    },
    scenarios: [
      {
        id: "scenario-0001",
        seed: "42",
        parameters: { price: 10 },
        result: {
          summaries: {
            "measurement/value": {
              count: 20,
              mean: 10,
              variance: 4,
              min: 8,
              max: 12,
            },
          },
        },
      },
      {
        id: "scenario-0002",
        seed: "42",
        parameters: { price: 20 },
        result: {
          summaries: {
            "measurement/value": {
              count: 20,
              mean: 20,
              variance: 4,
              min: 18,
              max: 22,
            },
          },
        },
      },
    ],
  };
  const csv = resultToCSV(sweep);
  assert.match(csv, /scenario-0001,scenario-0001,parameters,price,10/);
  assert.match(csv, /measurement\/value,scenario-0001,scenarioSummary,mean,10/);
  assert.match(csv, /measurement\/value,scenario-0002,scenarioSummary,mean,20/);
  assert.match(csv, /scenario-0002,scenario-0002,pairedDifference,notAvailable/);
});

test("tornado chart renders ranked effects and unsupported one-at-a-time explanations", () => {
  class Element {
    constructor(tag) {
      this.tag = tag;
      this.children = [];
      this.style = {};
      this.attributes = {};
      this.listeners = {};
      this.textContent = "";
    }
    append(...children) {
      this.children.push(...children);
      this.textContent = [this.textContent, ...children.map((child) => child.textContent || "")].filter(Boolean).join("");
    }
    replaceChildren(...children) {
      this.children = children;
      this.textContent = children.map((child) => child.textContent || "").join("");
    }
    setAttribute(name, value) { this.attributes[name] = value; }
    addEventListener(name, callback) { this.listeners[name] = callback; }
  }
  const previousDocument = globalThis.document;
  globalThis.document = { createElement: (tag) => new Element(tag) };
  try {
    const root = new Element("div");
    renderResults(root, {
      scenarios: [
        { id: "baseline", parameters: { price: 10, volume: 100 }, result: { summaries: { revenue: { mean: 100 } } } },
        { id: "price-up", parameters: { price: 20, volume: 100 }, result: { summaries: { revenue: { mean: 130 } } } },
        { id: "volume-up", parameters: { price: 10, volume: 150 }, result: { summaries: { revenue: { mean: 125 } } } },
      ],
    });
    const all = (node) => [node, ...node.children.flatMap(all)];
    const text = all(root).map((node) => node.textContent || "").join(" ");
    assert.match(text, /Tornado chart: ranked one-at-a-time effects/);
    assert.match(text, /price = 20/);
    assert.match(text, /\+30 \(positive\)/);
    assert.match(text, /\+25 \(positive\)/);
  } finally {
    globalThis.document = previousDocument;
  }
});

test("paired sweep comparison distinguishes common random pairing and side-by-side summaries", () => {
  class Element {
    constructor(tag) {
      this.tag = tag;
      this.children = [];
      this.style = {};
      this.attributes = {};
      this.listeners = {};
      this.textContent = "";
    }
    append(...children) {
      this.children.push(...children);
      this.textContent = [this.textContent, ...children.map((child) => child.textContent || "")].filter(Boolean).join("");
    }
    replaceChildren(...children) {
      this.children = children;
      this.textContent = children.map((child) => child.textContent || "").join("");
    }
    setAttribute(name, value) { this.attributes[name] = value; }
    addEventListener(name, callback) { this.listeners[name] = callback; }
  }
  const previousDocument = globalThis.document;
  globalThis.document = { createElement: (tag) => new Element(tag) };
  try {
    const root = new Element("div");
    renderResults(root, {
      pairing: {
        mode: "common-random-numbers",
        baselineScenarioId: "scenario-0001",
        seed: "42",
      },
      scenarios: [
        {
          id: "scenario-0001",
          seed: "42",
          parameters: { price: 10 },
          result: { summaries: { "measurement/value": { count: 20, mean: 10, variance: 4, min: 8, max: 12 } } },
        },
        {
          id: "scenario-0002",
          seed: "42",
          parameters: { price: 20 },
          result: { summaries: { "measurement/value": { count: 20, mean: 20, variance: 4, min: 18, max: 22 } } },
          pairedDifferences: {
            "measurement/value": {
              count: 20,
              mean: 10,
              variance: 1,
              method: "paired-difference",
              meanConfidenceInterval95: { method: "normal-approximation-95", lower: 9, upper: 11, sampleSize: 20 },
              meanStudentTConfidenceInterval95: { method: "student-t-95-paired-replications", lower: 8.9, upper: 11.1, sampleSize: 20, degreesOfFreedom: 19 },
            },
          },
        },
      ],
    });
    const all = (node) => [node, ...node.children.flatMap(all)];
    const text = all(root).map((node) => node.textContent || "").join(" ");
    assert.match(text, /Common-random-numbers pairing/);
    assert.match(text, /scenario-0001/);
    assert.match(text, /scenario-0002/);
    assert.match(text, /Paired difference/);
    assert.match(text, /student-t-95-paired-replications/);
  } finally {
    globalThis.document = previousDocument;
  }
});

test("histogram rows expose equal-width ranges", { concurrency: true }, () => {
  assert.deepEqual(histogramRows(result, "measurement/value"), [
    { min: 10, max: 12.5, count: 1 },
    { min: 12.5, max: 15, count: 2 },
  ]);
});

test("wait distributions include every observation, including range endpoints", () => {
  assert.deepEqual(waitHistogram([0, 3, 6, 9], 3), [
    { min: 0, max: 3, count: 1 },
    { min: 3, max: 6, count: 1 },
    { min: 6, max: 9, count: 2 },
  ]);
  assert.deepEqual(waitHistogram([2, 2], 3), [{ min: 2, max: 2, count: 2 }]);
  assert.deepEqual(waitHistogram([]), []);
});

test("replication and event tables show bounded pages without losing later rows", () => {
  class Element {
    constructor(tag) { this.tag = tag; this.children = []; this.style = {}; this.attributes = {}; this.listeners = {}; }
    append(...children) {
      this.children.push(...children);
      this.textContent = [this.textContent, ...children.map((child) => child.textContent || "")].filter(Boolean).join("");
    }
    replaceChildren(...children) { this.children = children; }
    setAttribute(name, value) { this.attributes[name] = value; }
    addEventListener(name, callback) { this.listeners[name] = callback; }
  }
  const previousDocument = globalThis.document;
  globalThis.document = { createElement: (tag) => new Element(tag) };
  try {
    const root = new Element("div");
    const replications = Array.from({ length: 25 }, (_, i) => ({
      replication: i, summary: { count: 1, mean: i, min: i, max: i }, waitTimes: [i],
    }));
    const trace = Array.from({ length: 25 }, (_, i) => ({
      replication: i, time: i ? i : 1000001, event: "serviceStart", nodeId: "service", entityId: i + 1,
      ...(i ? { waitTime: i } : {}),
    }));
    renderResults(root, { summary: { count: 25, mean: 12, variance: 52, min: 0, max: 24 }, timeUnit: "minutes", waitTimes: replications.map((r) => r.waitTimes[0]), replications, trace });
    const all = (node) => [node, ...node.children.flatMap(all)];
    const tables = all(root).filter((node) => node.tag === "table");
    const pagers = all(root).filter((node) => node.tag === "wds-pagination");
    assert.equal(tables.length, 2);
    assert.equal(pagers.length, 2);
    const bodies = tables.map((table) => table.children.find((child) => child.tag === "tbody"));
    assert.equal(bodies[0].children.length, 20);
    assert.equal(bodies[1].children.length, 20);
    assert.equal(bodies[1].children[0].children[1].textContent, "1000001");
    assert.equal(bodies[1].children[0].children[2].textContent, "Service started");
    assert.equal(bodies[1].children[0].children[5].textContent, "0");
    pagers[0].listeners["wds-page-change"]({ detail: { page: 2 } });
    pagers[1].listeners["wds-page-change"]({ detail: { page: 2 } });
    assert.equal(bodies[0].children.length, 5);
    assert.equal(bodies[0].children[0].children[0].textContent, "21");
    assert.equal(bodies[1].children[0].children[0].textContent, "21");
  } finally {
    globalThis.document = previousDocument;
  }
});

test("discrete wait-time results are displayed and exported", () => {
  const discrete = {
    count: 4,
    timeUnit: "minutes",
    summary: { count: 4, mean: 4.499999999999997, variance: 11.25, min: 0, max: 9 },
    waitTimes: [0, 3, 6, 9],
    replications: [
      { replication: 0, waitTimes: [0, 3] },
      { replication: 1, waitTimes: [6, 9] },
    ],
  };
  class Element {
    constructor(tag) { this.tag = tag; this.children = []; this.style = {}; }
    append(...children) { this.children.push(...children); }
    replaceChildren(...children) { this.children = children; }
    setAttribute() {}
    addEventListener() {}
  }
  const previousDocument = globalThis.document;
  globalThis.document = { createElement: (tag) => new Element(tag) };
  try {
    const root = new Element();
    renderResults(root, discrete);
    const section = root.children[0].children[0];
    assert.equal(section.children[0].textContent, "Wait time");
    assert.equal(section.children[1].children[1].textContent, "4 waits across 2 replications");
    assert.equal(section.children[1].children[2].textContent, "Mean (minutes)");
    assert.equal(section.children[1].children[3].textContent, "4.5");
    assert.equal(section.children[1].children[4].textContent, "Variance (minutes²)");
    assert.equal(section.children[1].children[6].textContent, "Min (minutes)");
    assert.equal(section.children[1].children[8].textContent, "Max (minutes)");
    const csv = resultToCSV(discrete);
    assert.match(csv, /Wait time,,summary,mean,4\.499999999999997,minutes/);
    assert.match(csv, /Wait time,,summary,variance,11\.25,minutes²/);
    assert.match(csv, /Wait time,2,sample,9,,minutes/);
    assert.deepEqual(JSON.parse(resultToJSON(discrete)), discrete);
    renderResults(root, { ...discrete, timeUnit: undefined });
    assert.equal(root.children[0].children[0].children[1].children[2].textContent, "Mean (time units)");
    renderResults(root, result);
    assert.equal(root.children[0].children[0].children[1].children[2].textContent, "Mean");
    const all = (node) => [node, ...node.children.flatMap(all)];
    const customResult = {
      count: 3,
      summaries: {
        "measurement/value": {
          count: 3,
          retained: 2,
          mean: 2,
          variance: 1,
          min: 1,
          max: 3,
          standardError: 0.5773502691896258,
          meanConfidenceInterval95: {
            method: "normal-approximation-95",
            lower: 0.8683934723883336,
            upper: 3.1316065276116665,
            sampleSize: 3,
            assumptions: "independent-observations",
          },
          meanStudentTConfidenceInterval95: {
            method: "student-t-95-independent-observations",
            lower: -0.4841377117195456,
            upper: 4.4841377117195456,
            sampleSize: 3,
            degreesOfFreedom: 2,
            assumptions: "independent-observations",
          },
          quantiles: { P10: 1, P90: 3 },
          quantileMethod: "linear-interpolation",
          quantileBasis: "retained-samples-capped",
          thresholds: [{
            value: 2,
            comparison: "greater-than",
            count: 2,
            probability: 0.5,
            standardError: 0.25,
            method: "binomial-wald-95",
            confidenceInterval95: {
              method: "binomial-wald-95",
              lower: 0.1,
              upper: 0.9,
              sampleSize: 3,
              assumptions: "independent-replications",
            },
          }],
        },
      },
      samples: { "measurement/value": [1, 3] },
      histograms: { "measurement/value": { count: 3, bins: [] } },
    };
    renderResults(root, customResult);
    const customLabels = all(root).filter((node) => node.tag === "dt").map((node) => node.textContent);
    assert.ok(customLabels.includes("10th percentile (P10)"));
    assert.ok(customLabels.includes("90th percentile (P90)"));
    assert.ok(customLabels.includes("Standard error"));
    assert.ok(customLabels.includes("Threshold: greater than 2"));
    assert.ok(customLabels.includes("Threshold probability"));
    assert.ok(customLabels.includes("Threshold standard error"));
    const intervalNotes = all(root).filter((node) =>
      node.className === "wds-results-note" &&
      (node.textContent.includes("Student-t 95% mean interval") ||
       node.textContent.includes("Normal 95% mean interval")));
    assert.equal(intervalNotes.length, 2);
    assert.match(intervalNotes.find((node) => node.textContent.includes("Student-t")).textContent,
      /2 degrees of freedom.*independent observations.*sample size 3/);
    const customNote = all(root).find((node) =>
      node.className === "wds-results-note" && node.textContent.includes("capped retained samples"));
    assert.ok(customNote);
    renderResults(root, result);
    assert.equal(all(root).filter((node) => node.className === "wds-results-bar").length, 2);
    const numericalRows = all(root).find((node) => node.tag === "tbody").children;
    assert.deepEqual(numericalRows[0].children.map((cell) => cell.textContent), ["10", "12.5", "1"]);
    renderResults(root, {
      ...result,
      histograms: { "measurement/value": { bins: [{ min: 10, max: 15, count: 2 }] } },
    });
    assert.match(all(root).find((node) => node.tag === "figcaption").textContent, /2 observations.*3 total; retained samples shown/);
    renderResults(root, { summaries: { sample: { count: 1234567, mean: 0.0000000123456789 } } });
    const numeric = root.children[0].children[0].children[1].children;
    assert.equal(numeric[1].textContent, "1234567");
    assert.equal(numeric[3].textContent, "1.235e-8");
    renderResults(root, { summaries: {} });
    assert.equal(root.children[0].children[0].textContent, "No summary results available.");
  } finally {
    globalThis.document = previousDocument;
  }
});

test("available numerical records disclose sample retention and raw retained values", () => {
  class Element {
    constructor(tag) {
      this.tag = tag;
      this.children = [];
      this.style = {};
      this.attributes = {};
      this.listeners = {};
      this.textContent = "";
    }
    append(...children) {
      this.children.push(...children);
      this.textContent = [this.textContent, ...children.map((child) => child.textContent || "")].filter(Boolean).join("");
    }
    replaceChildren(...children) {
      this.children = children;
      this.textContent = children.map((child) => child.textContent || "").join("");
    }
    setAttribute(name, value) { this.attributes[name] = value; }
    addEventListener(name, callback) { this.listeners[name] = callback; }
  }
  const previousDocument = globalThis.document;
  globalThis.document = { createElement: (tag) => new Element(tag) };
  try {
    const root = new Element("div");
    renderResults(root, {
      count: 5,
      summaries: {
        "measurement/value": { count: 5, mean: 3, variance: 2, min: 1, max: 5 },
      },
      histograms: {
        "measurement/value": { count: 5, bins: [{ min: 1, max: 5, count: 5 }] },
      },
      samples: { "measurement/value": [1, 3, 5] },
    });
    const all = (node) => [node, ...node.children.flatMap(all)];
    const details = all(root).filter((node) => node.tag === "details");
    assert.equal(details.length, 1);
    assert.match(details[0].textContent, /measurement\/value/);
    assert.match(details[0].textContent, /3 retained of 5 observations/);
    const numericTableBody = all(details[0]).find((node) => node.tag === "tbody");
    assert.deepEqual(numericTableBody.children.map((row) =>
      row.children.map((cell) => cell.textContent)), [
      ["1", "1"],
      ["2", "3"],
      ["3", "5"],
    ]);
    assert.match(all(root).find((node) => node.textContent?.includes("retained") && node.tag === "p").textContent,
      /No unretained samples or runtime state are included/);
  } finally {
    globalThis.document = previousDocument;
  }
});

test("discrete replication details connect waits and trace records to the same run", () => {
  class Element {
    constructor(tag) {
      this.tag = tag;
      this.children = [];
      this.style = {};
      this.attributes = {};
      this.listeners = {};
      this.textContent = "";
    }
    append(...children) {
      this.children.push(...children);
      this.textContent = [this.textContent, ...children.map((child) => child.textContent || "")].filter(Boolean).join("");
    }
    replaceChildren(...children) { this.children = children; }
    setAttribute(name, value) { this.attributes[name] = value; }
    addEventListener(name, callback) { this.listeners[name] = callback; }
  }
  const previousDocument = globalThis.document;
  globalThis.document = { createElement: (tag) => new Element(tag) };
  try {
    const root = new Element("div");
    renderResults(root, {
      count: 2,
      timeUnit: "minutes",
      summary: { count: 2, mean: 2.5, variance: 0.25, min: 2, max: 3 },
      waitTimes: [2, 3],
      replications: [{
        replication: 0,
        waitTimes: [2, 3],
        summary: { count: 2, mean: 2.5, variance: 0.25, min: 2, max: 3 },
        trace: [
          { replication: 0, time: 0, event: "arrival", nodeId: "arrival", entityId: 1 },
          { replication: 0, time: 2, event: "serviceStart", nodeId: "service", entityId: 1, waitTime: 2 },
        ],
      }],
      trace: [
        { replication: 0, time: 0, event: "arrival", nodeId: "arrival", entityId: 1 },
        { replication: 0, time: 2, event: "serviceStart", nodeId: "service", entityId: 1, waitTime: 2 },
      ],
    });
    const all = (node) => [node, ...node.children.flatMap(all)];
    const details = all(root).filter((node) => node.tag === "details");
    assert.equal(details.length, 1);
    assert.match(details[0].textContent, /Replication 1/);
    assert.match(details[0].textContent, /Wait times: 2, 3/);
    assert.match(details[0].textContent, /arrival.*arrival.*1/i);
    assert.match(details[0].textContent, /Service started.*service.*1.*2/i);
    assert.match(all(root).find((node) => node.textContent?.includes("No internal runtime state") && node.tag === "p").textContent,
      /No internal runtime state is included/);
  } finally {
    globalThis.document = previousDocument;
  }
});

test("path results show units, retention, time-indexed summaries and capped CSV data", () => {
  class Element {
    constructor(tag) {
      this.tag = tag;
      this.children = [];
      this.style = {};
      this.attributes = {};
      this.listeners = {};
      this.textContent = "";
    }
    append(...children) {
      this.children.push(...children);
      this.textContent = [this.textContent, ...children.map((child) => child.textContent || "")].filter(Boolean).join("");
    }
    replaceChildren(...children) {
      this.children = children;
      this.textContent = children.map((child) => child.textContent || "").join("");
    }
    setAttribute(name, value) { this.attributes[name] = value; }
    addEventListener(name, callback) { this.listeners[name] = callback; }
  }

  const previousDocument = globalThis.document;
  globalThis.document = {
    createElement: (tag) => new Element(tag),
    createElementNS: (_namespace, tag) => new Element(tag),
  };
  try {
    const root = new Element("div");
    const paths = {
      count: 5,
      timeSeries: {
        walk: {
          time: [0, 0.25, 0.5],
          unit: "years",
          count: 5,
          retained: 3,
          capped: true,
          paths: [
            { replication: 0, values: [10, 11, 12] },
            { replication: 1, values: [10, 12, 14] },
            { replication: 2, values: [10, 13, 15] },
          ],
        },
      },
    };
    renderResults(root, paths);
    const all = (node) => [node, ...node.children.flatMap(all)];
    const text = all(root).map((node) => node.textContent || "").join(" ");
    assert.match(text, /Time-series paths: walk/);
    assert.match(text, /Retained 3 of 5 paths; retention was capped/);
    assert.match(text, /Summary method: mean, minimum and maximum across retained paths at each time/);
    assert.match(text, /Time \(years\)/);

    const svg = all(root).find((node) => node.tag === "svg");
    assert.ok(svg);
    assert.equal(svg.attributes["aria-label"], "walk path samples and time-indexed summary");
    assert.equal(svg.attributes.class, "wds-path-svg");

    const csv = resultToCSV(paths);
    assert.match(csv, /^output,replication,kind,value,count,unit,time/);
    assert.match(csv, /walk,1,path,10,0,years,0/);
    assert.match(csv, /walk,2,path,12,1,years,0\.25/);
    assert.match(csv, /walk,,pathMetadata,count,5,years/);
    assert.match(csv, /walk,,pathMetadata,retained,3,years/);
    assert.match(csv, /walk,,pathMetadata,capped,true,years/);
  } finally {
    globalThis.document = previousDocument;
  }
});

test("trajectory thresholds highlight sampled crossings and report complete retained paths", () => {
  class Element {
    constructor(tag) {
      this.tag = tag;
      this.children = [];
      this.style = {};
      this.attributes = {};
      this.listeners = {};
      this.textContent = "";
      this.value = "";
    }
    append(...children) { this.children.push(...children); }
    replaceChildren(...children) { this.children = children; }
    setAttribute(name, value) { this.attributes[name] = value; }
    addEventListener(name, callback) { this.listeners[name] = callback; }
    dispatchEvent(event) { this.listeners[event.type]?.(event); }
    querySelectorAll(selector) {
      const descendants = this.children.flatMap((child) => [child, ...child.querySelectorAll(selector)]);
      return descendants.filter((node) => selector === ".wds-path-results"
        ? node.className?.split(" ").includes("wds-path-results")
        : Object.hasOwn(node.attributes, selector.slice(1, -1)));
    }
    querySelector(selector) { return this.querySelectorAll(selector)[0]; }
  }
  const previousDocument = globalThis.document;
  globalThis.document = {
    createElement: (tag) => new Element(tag),
    createElementNS: (_namespace, tag) => new Element(tag),
  };
  try {
    const root = new Element("div");
    const result = { timeSeries: { walk: {
      time: [0, 1, 2], unit: "days", count: 10, retained: 4, capped: true,
      paths: [
        { replication: 0, values: [10, 4, 8] },
        { replication: 1, values: [10, 8, 7] },
        { replication: 2, values: [10, 5, 0] },
        { replication: 3, values: [10, 1] },
      ],
    } } };
    renderResults(root, result);
    const all = (node) => [node, ...node.children.flatMap(all)];
    const input = all(root).find((node) => node.attributes["data-path-threshold"] !== undefined);
    const direction = all(root).find((node) => node.attributes["data-path-direction"] !== undefined);
    const note = all(root).find((node) => node.attributes["data-path-crossing-summary"] !== undefined);
    assert.ok(input && direction && note);
    input.value = "5";
    direction.value = "below";
    input.listeners.input();
    assert.match(note.textContent, /2 of 3.*66\.667%/);
    assert.match(note.textContent, /1 incomplete/);
    assert.equal(all(root).filter((node) => node.attributes["data-crossing"] === "true").length, 2);
    assert.equal(all(root).filter((node) => node.attributes["data-crossing-marker"] === "true").length, 2);
    direction.value = "above";
    direction.listeners.change();
    assert.match(note.textContent, /3 of 3.*100%/);
    renderResults(root, result, { decimalPlaces: 0, preserveControls: true });
    const restoredInput = all(root).find((node) => node.attributes["data-path-threshold"] !== undefined);
    const restoredDirection = all(root).find((node) => node.attributes["data-path-direction"] !== undefined);
    const restoredNote = all(root).find((node) => node.attributes["data-path-crossing-summary"] !== undefined);
    assert.equal(restoredInput.value, "5");
    assert.equal(restoredDirection.value, "above");
    assert.match(restoredNote.textContent, /3 of 3.*100%/);
    restoredInput.value = "";
    restoredInput.listeners.input();
    assert.match(restoredNote.textContent, /Enter a threshold/);
    assert.equal(all(root).filter((node) => node.attributes["data-crossing"] === "true").length, 0);

    const many = new Element("div");
    const times = Array.from({ length: 1001 }, (_, index) => index);
    const values = times.map((index) => index === 1 ? 0 : 1);
    renderResults(many, { timeSeries: { walk: {
      time: times, count: 101, retained: 101, paths: Array.from({ length: 101 }, (_, replication) => ({ replication, values })),
    } } });
    const manyInput = all(many).find((node) => node.attributes["data-path-threshold"] !== undefined);
    manyInput.value = "0";
    manyInput.listeners.input();
    const manyNote = all(many).find((node) => node.attributes["data-path-crossing-summary"] !== undefined);
    assert.match(manyNote.textContent, /101 of 101.*100%/);
    const markers = all(many).filter((node) => node.attributes["data-crossing-marker"] === "true");
    assert.equal(markers.length, 100);
    assert.equal(Number(markers[0].attributes.cx), 56 + 560 / 1000);
    assert.ok(all(many).some((node) => node.textContent.includes("first 100 retained paths")));

    const empty = new Element("div");
    renderResults(empty, { timeSeries: { walk: {
      time: [0, 1], count: 1, retained: 1, paths: [{ replication: 0, values: [1] }],
    } } });
    const emptyInput = all(empty).find((node) => node.attributes["data-path-threshold"] !== undefined);
    emptyInput.value = "0";
    emptyInput.listeners.input();
    assert.match(all(empty).find((node) => node.attributes["data-path-crossing-summary"] !== undefined).textContent,
      /0 of 0.*unavailable.*1 incomplete/);
  } finally {
    globalThis.document = previousDocument;
  }
});

test("display precision rounds trajectory axes while exports retain full precision", () => {
  class Element {
    constructor(tag) {
      this.tag = tag; this.children = []; this.style = {}; this.attributes = {};
      this.listeners = {}; this.textContent = ""; this.value = "";
    }
    append(...children) { this.children.push(...children); }
    replaceChildren(...children) { this.children = children; }
    setAttribute(name, value) { this.attributes[name] = value; }
    addEventListener(name, callback) { this.listeners[name] = callback; }
  }
  const previousDocument = globalThis.document;
  globalThis.document = { createElement: (tag) => new Element(tag), createElementNS: (_, tag) => new Element(tag) };
  try {
    const root = new Element("div");
    const result = {
      summaries: { sample: { count: 1, mean: 12.34567, min: 12.34567, max: 12.34567 } },
      samples: { sample: [12.34567] },
      timeSeries: { walk: {
      time: [0, 1], count: 1, retained: 1, unit: "days",
      paths: [{ replication: 0, values: [-4.632474617, 123.5525330625] }],
      } },
    };
    const all = (node) => [node, ...node.children.flatMap(all)];
    renderResults(root, result, { decimalPlaces: 3 });
    const labels = all(root).filter((node) => node.tag === "text").map((node) => node.textContent);
    assert.ok(labels.includes("123.553"));
    assert.ok(labels.includes("-4.632"));
    assert.ok(all(root).some((node) => node.tag === "dd" && node.textContent === "12.346"));
    assert.ok(all(root).some((node) => node.tag === "td" && node.textContent === "12.346"));
    assert.match(resultToCSV(result), /123\.5525330625/);
    assert.equal(JSON.parse(resultToJSON(result)).timeSeries.walk.paths[0].values[0], -4.632474617);
    renderResults(root, result, { decimalPlaces: 0 });
    assert.ok(all(root).some((node) => node.tag === "text" && node.textContent === "124"));
    assert.ok(all(root).some((node) => node.tag === "dd" && node.textContent === "12"));
    renderResults(root, result, { decimalPlaces: 12 });
    const svg = all(root).find((node) => node.tag === "svg");
    assert.ok(Number(svg.attributes.viewBox.split(" ")[0]) < 0);
    assert.ok(all(root).some((node) => node.tag === "text" && node.textContent === "123.5525330625"));
  } finally {
    globalThis.document = previousDocument;
  }
});
