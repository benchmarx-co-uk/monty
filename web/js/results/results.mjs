"use strict";

import { DEFAULT_DECIMAL_PLACES, formatDisplayedNumber } from "../precision.mjs?v=display-precision-1";

export function histogramRows(result, outputName) {
  return result?.histograms?.[outputName]?.bins?.map((bin) => ({
    min: bin.min,
    max: bin.max,
    count: bin.count,
  })) || [];
}

export function waitHistogram(samples, binCount = 10) {
  if (!samples.length) return [];
  let min = samples[0];
  let max = samples[0];
  for (const sample of samples) {
    min = Math.min(min, sample);
    max = Math.max(max, sample);
  }
  if (min === max) return [{ min, max, count: samples.length }];
  const width = (max - min) / binCount;
  const bins = Array.from({ length: binCount }, (_, index) => ({
    min: min + index * width,
    max: index === binCount - 1 ? max : min + (index + 1) * width,
    count: 0,
  }));
  for (const sample of samples) {
    bins[Math.min(binCount - 1, Math.floor((sample - min) / width))].count++;
  }
  return bins;
}

export function resultToJSON(result) {
  return `${JSON.stringify(result, null, 2)}\n`;
}

function csvValue(value) {
  const text = String(value ?? "");
  return /[",\n]/.test(text) ? `"${text.replaceAll('"', '""')}"` : text;
}

function resultSummaries(result) {
  return result?.summary && Array.isArray(result.waitTimes)
    ? { "Wait time": result.summary }
    : result?.summaries || {};
}

export function resultToCSV(result) {
  const rows = [["output", "replication", "kind", "value", "count", "unit", "time"]];
  if (Array.isArray(result?.scenarios)) {
    for (const scenario of result.scenarios) {
      for (const [name, value] of Object.entries(scenario.parameters || {})) {
        rows.push([scenario.id, scenario.id, "parameters", name, typeof value === "string" ? value : JSON.stringify(value), ""]);
      }
      rows.push([scenario.id, scenario.id, "scenario", "seed", scenario.seed, ""]);
      for (const [name, summary] of Object.entries(scenario.result?.summaries || {})) {
        for (const [field, value] of [
          ["count", summary.count],
          ["mean", summary.mean],
          ["variance", summary.variance],
          ["min", summary.min],
          ["max", summary.max],
        ]) {
          if (value !== undefined) rows.push([name, scenario.id, "scenarioSummary", field, value, ""]);
        }
        for (const [key, value] of Object.entries(summary.quantiles || {})) {
          rows.push([name, scenario.id, "scenarioSummary", key, value, ""]);
        }
      }
      for (const [key, risk] of Object.entries(scenario.result?.valueAtRisk || {})) {
        const name = risk.output || key;
        appendValueAtRiskCSVRows(rows, name, scenario.id, risk);
      }
      for (const [key, risk] of Object.entries(scenario.result?.expectedShortfall || {})) {
        const name = risk.output || key;
        appendExpectedShortfallCSVRows(rows, name, scenario.id, risk);
      }
      for (const [name, difference] of Object.entries(scenario.pairedDifferences || {})) {
        for (const [field, value] of [
          ["count", difference.count],
          ["mean", difference.mean],
          ["variance", difference.variance],
          ["method", difference.method],
        ]) {
          if (value !== undefined) rows.push([name, scenario.id, "pairedDifference", field, value, ""]);
        }
        if (difference.meanConfidenceInterval95) {
          rows.push([name, scenario.id, "pairedDifference", "normal95", `[${difference.meanConfidenceInterval95.lower}, ${difference.meanConfidenceInterval95.upper}]`, ""]);
        }
        if (difference.meanStudentTConfidenceInterval95) {
          rows.push([name, scenario.id, "pairedDifference", "studentT95", `[${difference.meanStudentTConfidenceInterval95.lower}, ${difference.meanStudentTConfidenceInterval95.upper}]`, ""]);
        }
      }
      if (result.pairing && !scenario.pairedDifferences) {
        rows.push([scenario.id, scenario.id, "pairedDifference", "notAvailable", "", ""]);
      }
      for (const [name, pathResult] of Object.entries(scenario.result?.timeSeries || {})) {
        appendPathCSVRows(rows, name, pathResult);
      }
    }
    const sensitivity = buildSensitivityRows(result);
    if (sensitivity.status === "supported") {
      for (const row of sensitivity.rows) {
        rows.push([
          row.output,
          sensitivity.baselineId,
          "sensitivity",
          row.parameter,
          row.effect,
          "",
          JSON.stringify(row.variedValue),
          row.direction,
        ]);
      }
    }
    return `${rows.map((row) => row.map(csvValue).join(",")).join("\n")}\n`;
  }
  const discrete = result?.summary && Array.isArray(result.waitTimes);
  const unit = discrete ? (result.timeUnit || "time units") : "";
  const summaryReplication = discrete ? "" : 1;
  for (const [name, summary] of Object.entries(resultSummaries(result))) {
    rows.push([name, summaryReplication, "summary", "count", summary.count, ""]);
    if (summary.retained !== undefined) {
      rows.push([name, summaryReplication, "summary", "retained", summary.retained, ""]);
    }
    rows.push([name, summaryReplication, "summary", "mean", summary.mean, unit]);
    rows.push([name, summaryReplication, "summary", "variance", summary.variance, unit ? `${unit}²` : ""]);
    if (summary.sampleVariance !== undefined) {
      rows.push([name, summaryReplication, "summary", "sampleVariance", summary.sampleVariance, unit ? `${unit}²` : ""]);
    }
    if (summary.standardError !== undefined) {
      rows.push([name, summaryReplication, "summary", "standardError", summary.standardError, unit]);
    }
    if (summary.meanConfidenceInterval95) {
      rows.push([name, summaryReplication, "summary", "normal95Lower", summary.meanConfidenceInterval95.lower, unit]);
      rows.push([name, summaryReplication, "summary", "normal95Upper", summary.meanConfidenceInterval95.upper, unit]);
      rows.push([name, summaryReplication, "summary", "normal95Method", summary.meanConfidenceInterval95.method, ""]);
      rows.push([name, summaryReplication, "summary", "normal95SampleSize", summary.meanConfidenceInterval95.sampleSize ?? summary.count, ""]);
    }
    if (summary.meanStudentTConfidenceInterval95) {
      rows.push([name, summaryReplication, "summary", "studentT95Lower", summary.meanStudentTConfidenceInterval95.lower, unit]);
      rows.push([name, summaryReplication, "summary", "studentT95Upper", summary.meanStudentTConfidenceInterval95.upper, unit]);
      rows.push([name, summaryReplication, "summary", "studentT95Method", summary.meanStudentTConfidenceInterval95.method, ""]);
      rows.push([name, summaryReplication, "summary", "studentT95SampleSize", summary.meanStudentTConfidenceInterval95.sampleSize ?? summary.count, ""]);
      if (summary.meanStudentTConfidenceInterval95.degreesOfFreedom !== undefined) {
        rows.push([name, summaryReplication, "summary", "studentT95DegreesOfFreedom", summary.meanStudentTConfidenceInterval95.degreesOfFreedom, ""]);
      }
    }
    rows.push([name, summaryReplication, "summary", "min", summary.min, unit]);
    rows.push([name, summaryReplication, "summary", "max", summary.max, unit]);
    for (const [key, value] of Object.entries(summary.quantiles || {})) {
      rows.push([name, summaryReplication, "summary", key, value, unit]);
    }
    if (summary.quantileMethod) {
      rows.push([name, summaryReplication, "summary", "quantileMethod", summary.quantileMethod, ""]);
    }
    if (summary.quantileBasis) {
      rows.push([name, summaryReplication, "summary", "quantileBasis", summary.quantileBasis, ""]);
    }
    for (const threshold of summary.thresholds || []) {
      rows.push([name, summaryReplication, "threshold", "value", threshold.value, unit]);
      rows.push([name, summaryReplication, "threshold", "comparison", threshold.comparison, ""]);
      rows.push([name, summaryReplication, "threshold", "count", threshold.count, ""]);
      rows.push([name, summaryReplication, "threshold", "probability", threshold.probability, ""]);
      if (threshold.standardError !== undefined) {
        rows.push([name, summaryReplication, "threshold", "standardError", threshold.standardError, ""]);
      }
      rows.push([name, summaryReplication, "threshold", "method", threshold.method, ""]);
      if (threshold.confidenceInterval95) {
        rows.push([name, summaryReplication, "threshold", "95Lower", threshold.confidenceInterval95.lower, ""]);
        rows.push([name, summaryReplication, "threshold", "95Upper", threshold.confidenceInterval95.upper, ""]);
        rows.push([name, summaryReplication, "threshold", "95Method", threshold.confidenceInterval95.method, ""]);
        rows.push([name, summaryReplication, "threshold", "95SampleSize", threshold.confidenceInterval95.sampleSize ?? summary.count, ""]);
      }
    }
  }
  for (const [key, risk] of Object.entries(result?.valueAtRisk || {})) {
    const name = risk.output || key;
    appendValueAtRiskCSVRows(rows, name, 1, risk);
  }
  for (const [key, risk] of Object.entries(result?.expectedShortfall || {})) {
    const name = risk.output || key;
    appendExpectedShortfallCSVRows(rows, name, 1, risk);
  }
  for (const [name, samples] of Object.entries(result?.samples || {})) {
    samples.forEach((value, index) => rows.push([name, index + 1, "sample", value, "", ""]));
  }
  if (result?.summary && Array.isArray(result.replications)) {
    result.replications.forEach((replication) => {
      replication.waitTimes.forEach((value) => rows.push(["Wait time", replication.replication + 1, "sample", value, "", unit]));
    });
  }
  for (const [name, histogram] of Object.entries(result?.histograms || {})) {
    histogram.bins.forEach((bin) => rows.push([name, 1, "histogram", bin.min, bin.count, ""]));
  }
  for (const [name, pathResult] of Object.entries(result?.timeSeries || {})) {
    appendPathCSVRows(rows, name, pathResult);
  }
  return `${rows.map((row) => row.map(csvValue).join(",")).join("\n")}\n`;
}

function appendValueAtRiskCSVRows(rows, name, replication, risk) {
  const unit = risk.horizonUnit || "";
  for (const [field, value] of [
    ["confidence", risk.confidence],
    ["horizon", risk.horizon],
    ["value", risk.value],
    ["lossSignConvention", risk.lossSignConvention],
    ["quantileMethod", risk.quantileMethod],
    ["quantileBasis", risk.quantileBasis],
    ["observedSampleCount", risk.observedSampleCount],
    ["retainedSampleCount", risk.retainedSampleCount],
  ]) {
    if (value !== undefined) rows.push([name, replication, "valueAtRisk", field, value, unit]);
  }
}

function appendExpectedShortfallCSVRows(rows, name, replication, risk) {
  const unit = risk.horizonUnit || "";
  for (const [field, value] of [
    ["confidence", risk.confidence],
    ["horizon", risk.horizon],
    ["value", risk.value],
    ["lossSignConvention", risk.lossSignConvention],
    ["quantileMethod", risk.quantileMethod],
    ["quantileBasis", risk.quantileBasis],
    ["tailBoundaryMethod", risk.tailBoundaryMethod],
    ["tailSampleCount", risk.tailSampleCount],
    ["observedSampleCount", risk.observedSampleCount],
    ["retainedSampleCount", risk.retainedSampleCount],
    ["uncertaintyMethod", risk.uncertaintyMethod],
  ]) {
    if (value !== undefined) rows.push([name, replication, "expectedShortfall", field, value, unit]);
  }
}

function appendPathCSVRows(rows, name, pathResult) {
  const unit = pathResult?.unit || "";
  rows.push([name, "", "pathMetadata", "count", pathResult?.count ?? "", unit, ""]);
  rows.push([name, "", "pathMetadata", "retained", pathResult?.retained ?? "", unit, ""]);
  rows.push([name, "", "pathMetadata", "capped", pathResult?.capped ?? false, unit, ""]);
  for (const path of pathResult?.paths || []) {
    (pathResult?.time || []).forEach((time, index) => {
      if (index >= (path.values || []).length) return;
      rows.push([
        name,
        path.replication + 1,
        "path",
        path.values[index],
        index,
        unit,
        time,
      ]);
    });
  }
}

export function downloadResult(result, format) {
  const isJSON = format === "json";
  const blob = new Blob(
    [isJSON ? resultToJSON(result) : resultToCSV(result)],
    { type: isJSON ? "application/json" : "text/csv" },
  );
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = isJSON ? "monty-results.json" : "monty-results.csv";
  link.click();
  URL.revokeObjectURL(url);
}

const eventLabels = {
  arrival: "Arrival",
  queue: "Entered queue",
  resourceAcquire: "Resource requested",
  resourceAcquired: "Resource granted",
  resourceRelease: "Resource released",
  serviceStart: "Service started",
  completion: "Service completed",
};

function appendPagedTable(root, title, headers, rows, cellsForRow) {
  const section = document.createElement("section");
  section.className = "wds-results-table-section";
  const heading = document.createElement("h3");
  heading.textContent = title;
  section.append(heading);
  if (!rows.length) {
    const empty = document.createElement("p");
    empty.textContent = "No data available.";
    section.append(empty);
    root.append(section);
    return;
  }
  const wrapper = document.createElement("div");
  wrapper.className = "wds-table-wrap";
  const table = document.createElement("table");
  table.className = "wds-table";
  const head = document.createElement("thead");
  const headerRow = document.createElement("tr");
  for (const label of headers) {
    const cell = document.createElement("th");
    cell.setAttribute("scope", "col");
    cell.textContent = label;
    headerRow.append(cell);
  }
  head.append(headerRow);
  const body = document.createElement("tbody");
  table.append(head, body);
  wrapper.append(table);
  const pagination = document.createElement("wds-pagination");
  pagination.setAttribute("total-items", String(rows.length));
  pagination.setAttribute("page-size", "20");
  pagination.setAttribute("page", "1");
  const showPage = (page) => {
    const elements = rows.slice((page - 1) * 20, page * 20).map((row) => {
      const tr = document.createElement("tr");
      for (const value of cellsForRow(row)) {
        const td = document.createElement("td");
        td.textContent = String(value);
        tr.append(td);
      }
      return tr;
    });
    body.replaceChildren(...elements);
  };
  pagination.addEventListener("wds-page-change", (event) => showPage(event.detail.page));
  showPage(1);
  section.append(wrapper, pagination);
  root.append(section);
}

function appendHistogram(root, name, rows, unit, total, formatNumber) {
  const section = document.createElement("section");
  section.className = "wds-results-chart";
  const heading = document.createElement("h4");
  heading.textContent = "Distribution";
  section.append(heading);
  const displayed = rows.reduce((sum, row) => sum + row.count, 0);
  if (!displayed) {
    const empty = document.createElement("p");
    empty.textContent = "No observations to chart.";
    section.append(empty);
    root.append(section);
    return;
  }
  const figure = document.createElement("figure");
  const bars = document.createElement("div");
  bars.className = "wds-results-bars";
  bars.setAttribute("role", "img");
  bars.setAttribute("aria-label", `${name} distribution: ${rows.map((row) =>
    `${formatNumber(row.min)} to ${formatNumber(row.max)}${unit ? ` ${unit}` : ""}: ${row.count}`).join("; ")}`);
  const maxCount = Math.max(...rows.map((row) => row.count));
  for (const row of rows) {
    const bar = document.createElement("span");
    bar.className = "wds-results-bar";
    bar.style.height = `${(row.count / maxCount) * 100}%`;
    bar.title = `${formatNumber(row.min)} to ${formatNumber(row.max)}${unit ? ` ${unit}` : ""}: ${row.count}`;
    bars.append(bar);
  }
  const axis = document.createElement("div");
  axis.className = "wds-results-axis";
  const start = document.createElement("span");
  start.textContent = formatNumber(rows[0].min);
  const end = document.createElement("span");
  end.textContent = `${formatNumber(rows[rows.length - 1].max)}${unit ? ` ${unit}` : ""}`;
  axis.append(start, end);
  const caption = document.createElement("figcaption");
  caption.textContent = `${displayed} ${displayed === 1 ? "observation" : "observations"} in bins${displayed < total ? ` (${total} total; retained samples shown)` : ""}. Bar height shows count (maximum ${maxCount}). Ranges include their lower bound; the last includes its upper bound.`;
  figure.append(bars, axis, caption);
  section.append(figure);
  root.append(section);
}

function appendTimeSeriesResults(root, result, formatNumber) {
  const timeSeries = result?.timeSeries && typeof result.timeSeries === "object"
    ? result.timeSeries
    : {};
  for (const [name, pathResult] of Object.entries(timeSeries)) {
    const section = document.createElement("section");
    section.className = "wds-results-table-section wds-path-results";
    const heading = document.createElement("h3");
    heading.textContent = `Time-series paths: ${name}`;
    section.append(heading);

    const count = Number.isFinite(pathResult?.count) ? pathResult.count : 0;
    const retained = Number.isFinite(pathResult?.retained) ? pathResult.retained : 0;
    const unit = pathResult?.unit || "";
    const retention = document.createElement("p");
    retention.className = "wds-results-note";
    retention.textContent = `Retained ${retained} of ${count} paths; retention ${pathResult?.capped ? "was capped" : "covers all available paths"}.`;
    section.append(retention);

    const times = Array.isArray(pathResult?.time) ? pathResult.time : [];
    const paths = Array.isArray(pathResult?.paths) ? pathResult.paths : [];
    const summaryMethod = document.createElement("p");
    summaryMethod.className = "wds-results-note";
    summaryMethod.textContent = "Summary method: mean, minimum and maximum across retained paths at each time.";
    section.append(summaryMethod);

    let yMin = Infinity;
    let yMax = -Infinity;
    const summaryRows = times.map((time, timeIndex) => {
      let sum = 0;
      let count = 0;
      let min = Infinity;
      let max = -Infinity;
      for (const path of paths) {
        const value = path.values?.[timeIndex];
        if (!Number.isFinite(value)) continue;
        count++;
        sum += value;
        min = Math.min(min, value);
        max = Math.max(max, value);
      }
      if (!count) return [time, "-", "-", "-"];
      yMin = Math.min(yMin, min);
      yMax = Math.max(yMax, max);
      return [time, sum / count, min, max];
    });

    const controls = document.createElement("div");
    controls.className = "wds-path-controls";
    const thresholdLabel = document.createElement("label");
    thresholdLabel.className = "wds-field";
    const thresholdTitle = document.createElement("span");
    thresholdTitle.className = "wds-label";
    thresholdTitle.textContent = "Highlight paths reaching a threshold";
    const threshold = document.createElement("input");
    threshold.className = "wds-input";
    threshold.type = "number";
    threshold.step = "any";
    threshold.value = "";
    threshold.placeholder = "Optional threshold";
    threshold.setAttribute("data-path-threshold", "");
    thresholdLabel.append(thresholdTitle, threshold);
    const directionLabel = document.createElement("label");
    directionLabel.className = "wds-field";
    const directionTitle = document.createElement("span");
    directionTitle.className = "wds-label";
    directionTitle.textContent = "Crossing direction";
    const direction = document.createElement("select");
    direction.className = "wds-select";
    direction.setAttribute("data-path-direction", "");
    for (const [value, text] of [["below", "At or below"], ["above", "At or above"]]) {
      const option = document.createElement("option");
      option.value = value;
      option.textContent = text;
      direction.append(option);
    }
    direction.value = "below";
    directionLabel.append(directionTitle, direction);
    controls.append(thresholdLabel, directionLabel);
    const crossingSummary = document.createElement("p");
    crossingSummary.className = "wds-results-note";
    crossingSummary.setAttribute("data-path-crossing-summary", "");
    crossingSummary.setAttribute("aria-live", "polite");
    section.append(controls, crossingSummary);

    const chart = document.createElement("figure");
    chart.className = "wds-path-chart";
    chart.setAttribute("aria-label", `${name} path samples and time-indexed summary`);
    const svg = typeof document.createElementNS === "function"
      ? document.createElementNS("http://www.w3.org/2000/svg", "svg")
      : document.createElement("svg");
    svg.setAttribute("role", "img");
    svg.setAttribute("aria-label", `${name} path samples and time-indexed summary`);
    svg.setAttribute("class", "wds-path-svg");

    let xMin = Infinity;
    let xMax = -Infinity;
    for (const time of times) {
      if (!Number.isFinite(time)) continue;
      xMin = Math.min(xMin, time);
      xMax = Math.max(xMax, time);
    }
    if (!Number.isFinite(xMin)) { xMin = 0; xMax = 1; }
    if (!Number.isFinite(yMin)) { yMin = 0; yMax = 1; }
    const xScale = (value) => xMax === xMin ? 336 : 56 + ((value - xMin) / (xMax - xMin)) * 560;
    const yScale = (value) => yMax === yMin ? 105 : 180 - ((value - yMin) / (yMax - yMin)) * 150;

    const addSvgText = (text, x, y, anchor = "start") => {
      const node = typeof document.createElementNS === "function"
        ? document.createElementNS("http://www.w3.org/2000/svg", "text")
        : document.createElement("text");
      node.setAttribute("x", String(x));
      node.setAttribute("y", String(y));
      node.setAttribute("text-anchor", anchor);
      node.textContent = text;
      svg.append(node);
    };

    const maxRenderedPaths = 100;
    const maxRenderedPoints = 500;
    const pointIndexes = times.map((_, index) => index);
    const renderedIndexes = pointIndexes.length <= maxRenderedPoints
      ? pointIndexes
      : Array.from({ length: maxRenderedPoints }, (_, index) =>
        Math.round(index * (pointIndexes.length - 1) / (maxRenderedPoints - 1)));
    const svgElement = (tag) => typeof document.createElementNS === "function"
      ? document.createElementNS("http://www.w3.org/2000/svg", tag)
      : document.createElement(tag);
    const redraw = () => {
      svg.replaceChildren();
      const topLabel = formatNumber(yMax);
      const bottomLabel = formatNumber(yMin);
      const startLabel = formatNumber(xMin);
      const endLabel = `${formatNumber(xMax)}${unit ? ` ${unit}` : ""}`;
      const left = Math.min(0, 42 - Math.max(topLabel.length, bottomLabel.length) * 8, 48 - startLabel.length * 4);
      const right = Math.max(640, 624 + endLabel.length * 4);
      svg.setAttribute("viewBox", `${left} 0 ${right - left} 220`);
      const rawThreshold = threshold.value.trim();
      const value = rawThreshold === "" ? null : Number(rawThreshold);
      const validThreshold = value !== null && Number.isFinite(value);
      const crossings = new Map();
      let complete = 0;
      if (validThreshold) {
        for (const path of paths) {
          if (!times.length || !times.every((time, index) =>
            Number.isFinite(time) && Number.isFinite(path.values?.[index]))) continue;
          complete++;
          const index = times.findIndex((_, i) => direction.value === "above"
            ? path.values[i] >= value : path.values[i] <= value);
          if (index >= 0) crossings.set(path, index);
        }
        const incomplete = paths.length - complete;
        const percentage = complete ? `${formatNumber(100 * crossings.size / complete)}%` : "unavailable";
        crossingSummary.textContent = `${crossings.size} of ${complete} complete retained paths reached the threshold (${percentage}); ${incomplete} incomplete excluded. Crossings are checked at recorded time points only, not between them.`;
      } else {
        crossingSummary.textContent = rawThreshold
          ? "Enter a finite threshold."
          : "Enter a threshold to highlight paths and estimate a crossing rate from retained paths.";
      }
      const axis = svgElement("path");
      axis.setAttribute("d", "M 56 30 V 180 H 616");
      axis.setAttribute("fill", "none");
      axis.setAttribute("stroke", "var(--wds-border-strong)");
      svg.append(axis);
      if (validThreshold && value >= yMin && value <= yMax) {
        const line = svgElement("line");
        for (const [key, val] of Object.entries({ x1: 56, x2: 616, y1: yScale(value), y2: yScale(value) })) {
          line.setAttribute(key, String(val));
        }
        line.setAttribute("stroke", "var(--wds-warning)");
        line.setAttribute("stroke-dasharray", "4 4");
        svg.append(line);
      }
      const visiblePaths = paths.slice(0, maxRenderedPaths).map((path, index) => ({ path, index }));
      visiblePaths.sort((left, right) => {
        const emphasized = ({ path, index }) => crossings.has(path) || (!validThreshold && index === 0);
        return Number(emphasized(left)) - Number(emphasized(right));
      });
      for (const { path, index: pathIndex } of visiblePaths) {
        const crossed = crossings.has(path);
        let points = [];
        const appendSegment = () => {
          if (!points.length) return;
          const polyline = svgElement("polyline");
          polyline.setAttribute("points", points.join(" "));
          polyline.setAttribute("fill", "none");
          polyline.setAttribute("stroke", crossed ? "var(--wds-warning)" : !validThreshold && pathIndex === 0 ? "var(--wds-primary)" : "var(--wds-text-subtle)");
          polyline.setAttribute("stroke-width", crossed || (!validThreshold && pathIndex === 0) ? "2" : "1");
          polyline.setAttribute("opacity", crossed || (!validThreshold && pathIndex === 0) ? "1" : "0.45");
          if (crossed) polyline.setAttribute("data-crossing", "true");
          svg.append(polyline);
          points = [];
        };
        for (const index of renderedIndexes) {
          if (!Number.isFinite(times[index]) || !Number.isFinite(path.values?.[index])) {
            appendSegment();
          } else {
            points.push(`${xScale(times[index])},${yScale(path.values[index])}`);
          }
        }
        appendSegment();
        if (crossed) {
          const index = crossings.get(path);
          const marker = svgElement("circle");
          marker.setAttribute("cx", String(xScale(times[index])));
          marker.setAttribute("cy", String(yScale(path.values[index])));
          marker.setAttribute("r", "3");
          marker.setAttribute("fill", "var(--wds-warning)");
          marker.setAttribute("data-crossing-marker", "true");
          svg.append(marker);
        }
      }
      addSvgText(`Time (${unit || "time units"})`, 336, 208, "middle");
      addSvgText(topLabel, 50, 32, "end");
      addSvgText(bottomLabel, 50, 184, "end");
      addSvgText(startLabel, 56, 198, "middle");
      addSvgText(endLabel, 616, 198, "middle");
    };
    threshold.addEventListener("input", redraw);
    direction.addEventListener("change", redraw);
    redraw();
    chart.append(svg);

    const chartNote = document.createElement("figcaption");
    chartNote.textContent = paths.length > maxRenderedPaths
      ? `Chart shows the first ${maxRenderedPaths} retained paths and up to ${maxRenderedPoints} points; summary tables use all retained paths.`
      : `Chart shows retained paths (${paths.length}); up to ${maxRenderedPoints} time points are drawn.`;
    chartNote.textContent += " The first path is emphasized until a threshold is set; highlighted paths reached it, and markers show their first recorded crossing.";
    chart.append(chartNote);
    section.append(chart);

    appendPagedTable(
      section,
      "Time-indexed summary",
      ["Time", "Mean", "Minimum", "Maximum"],
      summaryRows,
      (row) => [
        `${formatNumber(row[0])}${unit ? ` ${unit}` : ""}`,
        formatNumber(row[1]),
        formatNumber(row[2]),
        formatNumber(row[3]),
      ],
    );
    root.append(section);
  }
}

function appendNumericalRecordDetails(root, result, formatNumber) {
  const samplesByOutput = result?.samples || {};
  const summaries = result?.summaries || {};
  if (!Object.keys(samplesByOutput).length && !Object.keys(summaries).length) return;

  const section = document.createElement("section");
  section.className = "wds-results-table-section";
  const heading = document.createElement("h3");
  heading.textContent = "Available numerical records";
  section.append(heading);
  const note = document.createElement("p");
  note.className = "wds-results-note";
  note.textContent = "No unretained samples or runtime state are included.";
  section.append(note);

  for (const [name, summary] of Object.entries(summaries)) {
    const samples = Array.isArray(samplesByOutput[name]) ? samplesByOutput[name] : [];
    const details = document.createElement("details");
    details.className = "wds-results-record";
    const summaryElement = document.createElement("summary");
    summaryElement.textContent = `${name}: ${samples.length} retained of ${summary.count} observations`;
    details.append(summaryElement);
    if (samples.length === 0) {
      details.append(textRecord("No retained scalar samples are available."));
    } else {
      const rows = samples.map((value, index) => [index + 1, value]);
      appendPagedTable(details, "Retained scalar samples", ["Sample", "Value"], rows,
        (row) => [row[0], formatNumber(row[1])]);
    }
    section.append(details);
  }
  root.append(section);
}

function appendDiscreteRecordDetails(root, result, unit, formatNumber) {
  if (!Array.isArray(result?.replications) || result.replications.length === 0) return;

  const section = document.createElement("section");
  section.className = "wds-results-table-section";
  const heading = document.createElement("h3");
  heading.textContent = "Replication record details";
  section.append(heading);
  const note = document.createElement("p");
  note.className = "wds-results-note";
  note.textContent = "No internal runtime state is included; only returned replication, wait and trace records are shown.";
  section.append(note);

  for (const replication of result.replications) {
    const details = document.createElement("details");
    details.className = "wds-results-record";
    const summaryElement = document.createElement("summary");
    summaryElement.textContent = `Replication ${replication.replication + 1}`;
    details.append(summaryElement);
    const waits = Array.isArray(replication.waitTimes) ? replication.waitTimes : [];
    details.append(textRecord(`Wait times: ${waits.length ? waits.map((value) => formatNumber(value)).join(", ") : "none"}`));

    const trace = Array.isArray(replication.trace)
      ? replication.trace
      : (result.trace || []).filter((event) => event.replication === replication.replication);
    for (const event of trace) {
      const wait = event.waitTime !== undefined
        ? `; wait ${formatNumber(event.waitTime)}${unit ? ` ${unit}` : ""}`
        : "";
      details.append(textRecord(
        `${eventLabels[event.event] || event.event} — time ${formatNumber(event.time)}${unit ? ` ${unit}` : ""}, node ${event.nodeId}, entity ${event.entityId}${wait}`,
      ));
    }
    section.append(details);
  }
  root.append(section);
}

function textRecord(text) {
  const paragraph = document.createElement("p");
  paragraph.className = "wds-results-record-entry";
  paragraph.textContent = text;
  return paragraph;
}

function parameterText(parameters) {
  return Object.entries(parameters || {})
    .map(([name, value]) => `${name}=${typeof value === "string" ? value : JSON.stringify(value)}`)
    .join(", ") || "No parameters";
}

function parameterKey(value) {
  return typeof value === "string" ? JSON.stringify(value) : JSON.stringify(value);
}

export function buildSensitivityRows(result) {
  const scenarios = Array.isArray(result?.scenarios) ? result.scenarios : [];
  if (scenarios.length < 2) {
    return { status: "unsupported", reason: "Tornado chart requires at least one baseline and one varied scenario." };
  }

  const baselineId = result.pairing?.baselineScenarioId || scenarios[0].id;
  const baseline = scenarios.find((scenario) => scenario.id === baselineId) || scenarios[0];
  const baselineParameters = baseline.parameters || {};
  const baselineKeys = Object.keys(baselineParameters).sort();
  const rows = [];

  for (const scenario of scenarios) {
    if (scenario.id === baseline.id) continue;
    const parameters = scenario.parameters || {};
    const scenarioKeys = Object.keys(parameters).sort();
    if (baselineKeys.length !== scenarioKeys.length ||
      baselineKeys.some((key, index) => key !== scenarioKeys[index])) {
      return { status: "unsupported", reason: "Tornado chart requires one-at-a-time sweep parameters with identical parameter sets." };
    }
    const changed = baselineKeys.filter((key) =>
      parameterKey(baselineParameters[key]) !== parameterKey(parameters[key]));
    if (changed.length !== 1) {
      return {
        status: "unsupported",
        reason: changed.length === 0
          ? "A varied scenario duplicates the baseline parameter values; tornado chart requires one-at-a-time changes."
          : "A scenario changes more than one parameter; tornado chart requires one-at-a-time changes.",
      };
    }

    const parameter = changed[0];
    for (const [outputName, baselineSummary] of Object.entries(baseline.result?.summaries || {})) {
      const scenarioSummary = scenario.result?.summaries?.[outputName];
      if (!baselineSummary || !scenarioSummary ||
        !Number.isFinite(baselineSummary.mean) || !Number.isFinite(scenarioSummary.mean)) {
        continue;
      }
      let effect;
      if (result.pairing) {
        if (result.pairing.mode !== "common-random-numbers") {
          return { status: "unsupported", reason: `Unsupported sweep pairing mode: ${result.pairing.mode}.` };
        }
        const paired = scenario.pairedDifferences?.[outputName];
        if (!paired || !Number.isFinite(paired.mean)) {
          return { status: "unsupported", reason: "A paired tornado chart is unavailable because a baseline-relative paired difference is missing." };
        }
        effect = paired.mean;
      } else {
        effect = scenarioSummary.mean - baselineSummary.mean;
      }
      const direction = effect > 0 ? "positive" : effect < 0 ? "negative" : "no change";
      rows.push({
        output: outputName,
        parameter,
        baselineValue: baselineParameters[parameter],
        variedValue: parameters[parameter],
        baselineMean: baselineSummary.mean,
        effect,
        direction,
      });
    }
  }

  if (!rows.length) {
    return { status: "unsupported", reason: "No finite baseline or varied output means are available for a tornado chart." };
  }
  rows.sort((left, right) => Math.abs(right.effect) - Math.abs(left.effect));
  return { status: "supported", baselineId: baseline.id, rows };
}

function appendSweepComparison(root, result, formatNumber) {
  const scenarios = Array.isArray(result?.scenarios) ? result.scenarios : [];
  if (!scenarios.length) return;

  const section = document.createElement("section");
  section.className = "wds-results-table-section";
  const heading = document.createElement("h3");
  heading.textContent = "Sweep scenario comparison";
  section.append(heading);

  const note = document.createElement("p");
  note.className = "wds-results-note";
  if (result.pairing) {
    const mode = result.pairing.mode === "common-random-numbers"
      ? "Common-random-numbers pairing"
      : result.pairing.mode;
    note.textContent = `${mode}: baseline ${result.pairing.baselineScenarioId}, base seed ${result.pairing.seed}. Paired differences compare later scenarios with the baseline.`;
  } else {
    note.textContent = "Independent scenarios: no paired differences. Scenario seeds determine independent random streams.";
  }
  section.append(note);

  const parameterRows = scenarios.map((scenario) => [
    scenario.id,
    parameterText(scenario.parameters),
  ]);
  appendPagedTable(section, "Sweep parameters", ["Scenario", "Parameters"], parameterRows,
    (row) => [row[0], row[1]]);

  const scenarioIDs = scenarios.map((scenario) => scenario.id);
  const outputNames = [...new Set(scenarios.flatMap((scenario) =>
    Object.keys(scenario.result?.summaries || {})))];
  const comparisonRows = [];
  for (const outputName of outputNames) {
    for (const [metric, field] of [
      ["Count", "count"],
      ["Mean", "mean"],
      ["Variance", "variance"],
      ["Min", "min"],
      ["Max", "max"],
      ["Median (P50)", "P50"],
    ]) {
      const values = scenarios.map((scenario) => {
        const summary = scenario.result?.summaries?.[outputName];
        if (!summary) return "-";
        const value = field === "P50" ? summary.quantiles?.P50 : summary[field];
        return value === undefined ? "-" : formatNumber(value);
      });
      comparisonRows.push([outputName, metric, ...values]);
    }
  }
  appendPagedTable(
    section,
    "Output summaries",
    ["Output", "Metric", ...scenarioIDs],
    comparisonRows,
    (row) => row,
  );

  const differenceRows = [];
  for (const scenario of scenarios) {
    if (scenario.id === result.pairing?.baselineScenarioId) continue;
    for (const [outputName, difference] of Object.entries(scenario.pairedDifferences || {})) {
      if (!difference) continue;
      const normal = difference.meanConfidenceInterval95
        ? `[${formatNumber(difference.meanConfidenceInterval95.lower)}, ${formatNumber(difference.meanConfidenceInterval95.upper)}]`
        : "-";
      const student = difference.meanStudentTConfidenceInterval95
        ? `[${formatNumber(difference.meanStudentTConfidenceInterval95.lower)}, ${formatNumber(difference.meanStudentTConfidenceInterval95.upper)}] (${difference.meanStudentTConfidenceInterval95.method})`
        : "-";
      differenceRows.push([
        scenario.id,
        outputName,
        difference.count,
        formatNumber(difference.mean),
        formatNumber(difference.variance),
        normal,
        student,
        difference.method,
      ]);
    }
  }
  if (result.pairing) {
    appendPagedTable(
      section,
      "Paired differences",
      ["Scenario", "Output", "Count", "Mean difference", "Variance", "Normal 95%", "Student-t 95%", "Method"],
      differenceRows,
      (row) => row.map((value) => String(value)),
    );
  }

  const sensitivity = buildSensitivityRows(result);
  const chartSection = document.createElement("section");
  chartSection.className = "wds-results-chart";
  const chartHeading = document.createElement("h4");
  chartHeading.textContent = "Tornado chart: ranked one-at-a-time effects";
  chartSection.append(chartHeading);
  if (sensitivity.status === "unsupported") {
    const note = document.createElement("p");
    note.className = "wds-results-note";
    note.textContent = `Tornado chart unavailable: ${sensitivity.reason}`;
    chartSection.append(note);
  } else {
    const outputNames = [...new Set(sensitivity.rows.map((row) => row.output))];
    for (const outputName of outputNames) {
      const chart = document.createElement("figure");
      chart.className = "wds-tornado";
      chart.setAttribute("aria-label", `Ranked effects on ${outputName}`);
      const caption = document.createElement("figcaption");
      caption.textContent = `Baseline scenario ${sensitivity.baselineId}; effect is relative mean output change.`;
      chart.append(caption);
      const outputRows = sensitivity.rows
        .filter((row) => row.output === outputName)
        .sort((left, right) => Math.abs(right.effect) - Math.abs(left.effect));
      const maxEffect = Math.max(...outputRows.map((row) => Math.abs(row.effect)), 1);
      for (const row of outputRows) {
        const barRow = document.createElement("div");
        barRow.className = "wds-tornado-row";
        const label = document.createElement("span");
        label.className = "wds-tornado-label";
        label.textContent = `${row.parameter} = ${JSON.stringify(row.variedValue)} (baseline ${JSON.stringify(row.baselineValue)})`;
        const track = document.createElement("span");
        track.className = "wds-tornado-track";
        const bar = document.createElement("span");
        bar.className = `wds-tornado-bar wds-tornado-bar--${row.direction.replace(" ", "-")}`;
        bar.style.width = `${Math.max(2, (Math.abs(row.effect) / maxEffect) * 100)}%`;
        track.append(bar);
        const value = document.createElement("span");
        value.className = "wds-tornado-value";
        value.textContent = `${row.effect > 0 ? "+" : ""}${formatNumber(row.effect)} (${row.direction})`;
        barRow.append(label, track, value);
        chart.append(barRow);
      }
      chartSection.append(chart);
    }
  }
  section.append(chartSection);
  root.append(section);
}

export function renderResults(root, result, { decimalPlaces = DEFAULT_DECIMAL_PLACES, preserveControls = false } = {}) {
  if (!root) return;
  const formatNumber = (value) => formatDisplayedNumber(value, decimalPlaces);
  const previousControls = preserveControls && root.querySelectorAll
    ? [...root.querySelectorAll(".wds-path-results")].map((section) => ({
      threshold: section.querySelector("[data-path-threshold]")?.value,
      direction: section.querySelector("[data-path-direction]")?.value,
    }))
    : [];
  const restoreControls = () => {
    if (!previousControls.length) return;
    [...root.querySelectorAll(".wds-path-results")].forEach((section, index) => {
      const previous = previousControls[index];
      if (!previous) return;
      const threshold = section.querySelector("[data-path-threshold]");
      const direction = section.querySelector("[data-path-direction]");
      if (!threshold || !direction) return;
      threshold.value = previous.threshold;
      direction.value = previous.direction;
      threshold.dispatchEvent(new Event("input"));
    });
  };
  root.replaceChildren();

  if (Array.isArray(result?.scenarios)) {
    appendSweepComparison(root, result, formatNumber);
    for (const scenario of result.scenarios) {
      const section = document.createElement("section");
      section.className = "wds-results-output";
      const heading = document.createElement("h3");
      heading.textContent = `Existing results: ${scenario.id} (${parameterText(scenario.parameters)})`;
      section.append(heading);
      const scenarioRoot = document.createElement("div");
      renderResults(scenarioRoot, scenario.result, { decimalPlaces });
      section.append(...scenarioRoot.children);
      root.append(section);
    }
    restoreControls();
    return;
  }

  if (result?.timeSeries && Object.keys(result.timeSeries).length) {
    appendTimeSeriesResults(root, result, formatNumber);
  }

  if (result?.valueAtRisk && Object.keys(result.valueAtRisk).length) {
    const riskSection = document.createElement("section");
    riskSection.className = "wds-results-output";
    const heading = document.createElement("h3");
    heading.textContent = "Empirical value at risk";
    riskSection.append(heading);
    for (const [key, risk] of Object.entries(result.valueAtRisk)) {
      const table = document.createElement("dl");
      for (const [label, value] of [
        ["Output", risk.output || key],
        ["Confidence", risk.confidence],
        ["Horizon", risk.horizon],
        ["Horizon unit", risk.horizonUnit],
        ["VaR loss", risk.value],
        ["Loss sign convention", risk.lossSignConvention],
        ["Quantile method", risk.quantileMethod],
        ["Quantile basis", risk.quantileBasis],
        ["Observed samples", risk.observedSampleCount],
        ["Retained samples", risk.retainedSampleCount],
      ]) {
        if (value === undefined) continue;
        const term = document.createElement("dt");
        term.textContent = label;
        const detail = document.createElement("dd");
        detail.textContent = typeof value === "string" ? value : formatNumber(value);
        table.append(term, detail);
      }
      riskSection.append(table);
    }
    root.append(riskSection);
  }

  if (result?.expectedShortfall && Object.keys(result.expectedShortfall).length) {
    const riskSection = document.createElement("section");
    riskSection.className = "wds-results-output";
    const heading = document.createElement("h3");
    heading.textContent = "Empirical expected shortfall";
    riskSection.append(heading);
    for (const [key, risk] of Object.entries(result.expectedShortfall)) {
      const table = document.createElement("dl");
      for (const [label, value] of [
        ["Output", risk.output || key],
        ["Confidence", risk.confidence],
        ["Horizon", risk.horizon],
        ["Horizon unit", risk.horizonUnit],
        ["Expected shortfall loss", risk.value],
        ["Loss sign convention", risk.lossSignConvention],
        ["Quantile method", risk.quantileMethod],
        ["Quantile basis", risk.quantileBasis],
        ["Tail boundary method", risk.tailBoundaryMethod],
        ["Tail samples", risk.tailSampleCount],
        ["Observed samples", risk.observedSampleCount],
        ["Retained samples", risk.retainedSampleCount],
        ["Uncertainty method", risk.uncertaintyMethod],
      ]) {
        if (value === undefined) continue;
        const term = document.createElement("dt");
        term.textContent = label;
        const detail = document.createElement("dd");
        detail.textContent = typeof value === "string" ? value : formatNumber(value);
        table.append(term, detail);
      }
      riskSection.append(table);
    }
    root.append(riskSection);
  }

  const summary = document.createElement("div");
  summary.className = "wds-results-summary";
  const discrete = result?.summary && Array.isArray(result.waitTimes);
  const unit = discrete ? (result.timeUnit || "time units") : "";
  const summaries = Object.entries(resultSummaries(result));
  if (!summaries.length && !result?.timeSeries) {
    const empty = document.createElement("p");
    empty.textContent = "No summary results available.";
    summary.append(empty);
  }
  for (const [name, values] of summaries) {
    const section = document.createElement("section");
    section.className = "wds-results-output";

    const heading = document.createElement("h3");
    heading.textContent = name;
    section.append(heading);

    const table = document.createElement("dl");
    const replicationCount = Array.isArray(result.replications) ? result.replications.length : null;
    const count = discrete && replicationCount !== null
      ? `${values.count} ${values.count === 1 ? "wait" : "waits"} across ${replicationCount} ${replicationCount === 1 ? "replication" : "replications"}`
      : values.count;
    for (const [label, value] of [
      ["Count", count],
      ["Retained", values.retained],
      [unit ? `Mean (${unit})` : "Mean", values.mean],
      [unit ? `Variance (${unit}²)` : "Variance", values.variance],
      [unit ? `Standard error (${unit})` : "Standard error", values.standardError],
      [unit ? `Min (${unit})` : "Min", values.min],
      [unit ? `Max (${unit})` : "Max", values.max],
    ]) {
      if (value === undefined) continue;
      const term = document.createElement("dt");
      term.textContent = label;
      const detail = document.createElement("dd");
      detail.textContent = typeof value === "string" ? value : formatNumber(value);
      table.append(term, detail);
    }
    for (const [key, value] of Object.entries(values.quantiles || {}).sort(([left], [right]) => {
      return Number(left.slice(1)) - Number(right.slice(1));
    })) {
      if (!Number.isFinite(value)) continue;
      const level = key.startsWith("P") ? key.slice(1) : key;
      const label = level === "50" ? "Median (P50)" : `${level}th percentile (${key})`;
      const term = document.createElement("dt");
      term.textContent = unit ? `${label} (${unit})` : label;
      const detail = document.createElement("dd");
      detail.textContent = formatNumber(value);
      table.append(term, detail);
    }
    for (const threshold of values.thresholds || []) {
      const thresholdLabel = threshold.comparison === "greater-than-or-equal"
        ? `Threshold: greater than or equal to ${formatNumber(threshold.value)}`
        : `Threshold: greater than ${formatNumber(threshold.value)}`;
      for (const [label, value] of [
        [thresholdLabel, threshold.count],
        ["Threshold count", threshold.count],
        ["Threshold probability", threshold.probability],
        ["Threshold standard error", threshold.standardError],
      ]) {
        if (value === undefined) continue;
        const term = document.createElement("dt");
        term.textContent = label;
        const detail = document.createElement("dd");
        detail.textContent = typeof value === "number" ? formatNumber(value) : String(value);
        table.append(term, detail);
      }
    }
    section.append(table);
    for (const [label, interval] of [
      ["Normal 95% mean interval", values.meanConfidenceInterval95],
      ["Student-t 95% mean interval", values.meanStudentTConfidenceInterval95],
    ]) {
      if (!interval) continue;
      const method = document.createElement("p");
      method.className = "wds-results-note";
      const degrees = interval.degreesOfFreedom !== undefined
        ? `; ${interval.degreesOfFreedom} degrees of freedom`
        : "";
      const assumptions = interval.assumptions
        ? `; assumes ${interval.assumptions.replaceAll("-", " ")}`
        : "";
      method.textContent = `${label}: [${formatNumber(interval.lower)}, ${formatNumber(interval.upper)}]${unit ? ` ${unit}` : ""} (${interval.method}${degrees}${assumptions}; sample size ${interval.sampleSize ?? values.count}).`;
      section.append(method);
    }
    for (const threshold of values.thresholds || []) {
      if (!threshold.confidenceInterval95) continue;
      const interval = threshold.confidenceInterval95;
      const method = document.createElement("p");
      method.className = "wds-results-note";
      const assumptions = interval.assumptions
        ? `; assumes ${interval.assumptions.replaceAll("-", " ")}`
        : "";
      method.textContent = `Threshold 95% interval for ${threshold.comparison === "greater-than-or-equal" ? "≥" : ">"} ${formatNumber(threshold.value)}: [${formatNumber(interval.lower)}, ${formatNumber(interval.upper)}] (${interval.method}${assumptions}; sample size ${interval.sampleSize ?? values.count}).`;
      section.append(method);
    }
    const rows = discrete ? waitHistogram(result.waitTimes) : histogramRows(result, name);
    appendHistogram(section, name, rows, unit, values.count, formatNumber);
    if (values.quantiles && Object.keys(values.quantiles).length) {
      const note = document.createElement("p");
      note.className = "wds-results-note";
      const method = values.quantileMethod ? `Method: ${values.quantileMethod}. ` : "";
      const basis = values.quantileBasis === "retained-samples-capped"
        ? "Basis: capped retained samples."
        : "Basis: all retained samples.";
      note.textContent = `Percentiles are based on retained samples. ${method}${basis}`;
      section.append(note);
    }
    if (!discrete && rows.length) {
      appendPagedTable(section, "Distribution bins", ["From", "To", "Observations"], rows,
        (row) => [formatNumber(row.min), formatNumber(row.max), row.count]);
    }
    summary.append(section);
  }
  root.append(summary);
  if (discrete) {
    appendPagedTable(root, "Replications", ["Replication", "Waits", `Mean (${unit})`, `Min (${unit})`, `Max (${unit})`],
      result.replications || [], (replication) => [
        replication.replication + 1, replication.summary?.count ?? replication.waitTimes.length,
        formatNumber(replication.summary?.mean), formatNumber(replication.summary?.min),
        formatNumber(replication.summary?.max),
      ]);
    appendPagedTable(root, "Event trace", ["Replication", `Time (${unit})`, "Event", "Node", "Entity", `Wait (${unit})`],
      result.trace || [], (event) => [
        event.replication + 1, formatNumber(event.time), eventLabels[event.event] || event.event, event.nodeId, event.entityId,
        event.event === "serviceStart" ? formatNumber(event.waitTime ?? 0) : "-",
      ]);
    appendDiscreteRecordDetails(root, result, unit, formatNumber);
  } else {
    appendNumericalRecordDetails(root, result, formatNumber);
  }
  restoreControls();
}
