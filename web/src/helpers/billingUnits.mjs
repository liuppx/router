export const YYC_DISPLAY_CODE = 'YYC';
export const YYC_SYMBOL = 'Ɏ';
const YYC_PER_USD = 1_000_000;

export const getYYCPerUSD = (storage = globalThis.localStorage) => {
  const rate = Number(storage?.getItem('yyc_per_usd'));
  return Number.isSafeInteger(rate) && rate > 0 ? rate : YYC_PER_USD;
};

export const isFixedBillingCurrency = (code) =>
  ['USD', YYC_DISPLAY_CODE].includes(String(code ?? '').trim().toUpperCase());

export const parseReserveTokens = (input) => {
  const text = String(input ?? '').trim();
  if (!/^\d+$/.test(text)) return null;
  const count = Number(text);
  return Number.isSafeInteger(count) ? count : null;
};

export function formatCompactNumber(value, locale = 'zh') {
  const num = Number(value);
  if (!Number.isFinite(num)) return '0';
  const abs = Math.abs(num);
  if (typeof locale === 'string' && locale.startsWith('en')) {
    return num.toLocaleString('en', { notation: 'compact', maximumSignificantDigits: 4 });
  }
  const units = [
    { value: 1e20, symbol: '垓' },
    { value: 1e16, symbol: '京' },
    { value: 1e12, symbol: '兆' },
    { value: 1e8, symbol: '亿' },
    { value: 1e4, symbol: '万' },
  ];
  let unit = '';
  let display = num;
  for (const item of units) {
    if (abs >= item.value) {
      unit = item.symbol;
      display = num / item.value;
      break;
    }
  }
  const absDisplay = Math.abs(display);
  const integerDigits =
    absDisplay >= 1 ? Math.floor(Math.log10(absDisplay)) + 1 : 0;
  const decimals = Math.max(0, 4 - integerDigits);
  const factor = 10 ** decimals;
  const truncated = Math.trunc(display * factor) / factor;
  const text = decimals ? truncated.toFixed(decimals).replace(/\.?0+$/, '') : String(truncated);
  return `${text}${unit}`;
}

// Preserve the precision chosen by the caller, including fixed-decimal statements.
export function formatUnitText(text, unit) {
  if (unit?.toUpperCase() !== YYC_DISPLAY_CODE) {
    return unit ? `${text} ${unit}` : String(text);
  }
  const amount = Number.isSafeInteger(text) ? text.toLocaleString() : String(text);
  return amount.replace(/^([+−-]?)/, `$1${YYC_SYMBOL}`);
}

export function formatCreditAmount(chargeAmount, compact = false, locale) {
  const value = Number(chargeAmount);
  const amount = Number.isFinite(value) && value !== 0 ? value : 0;
  const abbreviate = compact && (Math.abs(amount) >= 10000 || !Number.isInteger(amount));
  const text = abbreviate
    ? formatCompactNumber(amount, locale)
    : amount.toLocaleString(locale);
  return formatUnitText(text, YYC_DISPLAY_CODE);
}

const formatPlanNumber = (value) => {
  const numeric = Number(value || 0);
  if (!Number.isFinite(numeric)) {
    return '0';
  }
  if (Math.abs(numeric - Math.round(numeric)) < 0.000001) {
    return Math.round(numeric);
  }
  return numeric.toFixed(6).replace(/\.?0+$/, '');
};

export function formatTopupPlanAmounts(plan) {
  const price = formatPlanNumber(plan.amount ?? plan.sale_price);
  const currency = String(plan.amount_currency || plan.sale_currency || '').trim().toUpperCase();
  const unit = String(plan.quota_currency || '').trim().toUpperCase();
  const quota = formatUnitText(formatPlanNumber(plan.quota_amount), unit);
  return `${price} ${currency} / ${quota}`;
}
