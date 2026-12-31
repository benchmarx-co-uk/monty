"use strict";

export const DEFAULT_DECIMAL_PLACES = 3;
export const MAX_DECIMAL_PLACES = 12;
const STORAGE_KEY = "mimic-default-decimal-places";

export function validDecimalPlaces(value) {
  return Number.isInteger(value) && value >= 0 && value <= MAX_DECIMAL_PLACES;
}

function parseDecimalPlaces(text) {
  const trimmed = text.trim();
  const value = Number(trimmed);
  if (!/^\d+$/.test(trimmed) || !validDecimalPlaces(value)) {
    throw new Error(`Decimal places must be an integer between 0 and ${MAX_DECIMAL_PLACES}.`);
  }
  return value;
}

export function formatDisplayedNumber(value, decimalPlaces = DEFAULT_DECIMAL_PLACES) {
  if (!validDecimalPlaces(decimalPlaces)) throw new Error("Invalid decimal places.");
  if (!Number.isFinite(value)) return "-";
  if (value !== 0 && Math.abs(value) < 10 ** -decimalPlaces) {
    const [mantissa, exponent] = value.toExponential(decimalPlaces).split("e");
    return `${Number(mantissa)}e${exponent}`;
  }
  return String(Number(value.toFixed(decimalPlaces)));
}

export function createPrecisionSettings({ defaultInput, overrideInput, storage, onChange, onError }) {
  let fallback = DEFAULT_DECIMAL_PLACES;
  try {
    const stored = storage().getItem(STORAGE_KEY);
    if (stored !== null) fallback = parseDecimalPlaces(stored);
  } catch (error) {
    onError(`Could not load application decimal places: ${error.message}`);
  }
  defaultInput.value = String(fallback);

  const override = () => {
    const value = overrideInput.value.trim();
    return value === "" ? undefined : parseDecimalPlaces(value);
  };
  defaultInput.addEventListener("change", () => {
    let value;
    try {
      value = parseDecimalPlaces(defaultInput.value);
      storage().setItem(STORAGE_KEY, String(value));
    } catch (error) {
      defaultInput.value = String(fallback);
      onError(`Could not save application decimal places: ${error.message}`);
      return;
    }
    fallback = value;
    defaultInput.value = String(value);
    onChange();
  });
  overrideInput.addEventListener("change", () => {
    try {
      override();
    } catch (error) {
      onError(error.message);
      return;
    }
    onChange();
  });
  return {
    override,
    effective: () => override() ?? fallback,
    setOverride: (value) => {
      if (value != null && !validDecimalPlaces(value)) throw new Error("Invalid simulation decimal places.");
      overrideInput.value = value == null ? "" : String(value);
    },
  };
}
