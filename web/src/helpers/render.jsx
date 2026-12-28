import { formatCreditAmount, formatUnitText, getYYCPerUSD, YYC_DISPLAY_CODE } from './billingUnits.mjs';
import { getChannelProtocolOption } from './helper';
import React from 'react';
import { AppAlert, AppTag, AppTooltip } from '../router-ui';

export { formatCreditAmount, YYC_DISPLAY_CODE };
export { formatCompactNumber } from './billingUnits.mjs';

export function renderText(text, limit) {
  if (text.length > limit) {
    return text.slice(0, limit - 3) + '...';
  }
  return text;
}

export function formatIdentifierPreview(value, prefixLength = 10, suffixLength = 8) {
  const normalized = (value || '').toString().trim();
  if (!normalized) return '';
  if (normalized.length <= prefixLength + suffixLength + 3) {
    return normalized;
  }
  return `${normalized.slice(0, prefixLength)}...${normalized.slice(-suffixLength)}`;
}

export function renderGroup(group) {
  if (group === '') {
    return '-';
  }
  let groups = group.split(',');
  groups.sort();
  return (
    <div className='router-group-tag-list'>
      {groups.map((group) => {
        if (group === 'vip' || group === 'pro') {
          return (
            <AppTag key={group} color='yellow'>
              {group}
            </AppTag>
          );
        } else if (group === 'svip' || group === 'premium') {
          return (
            <AppTag key={group} color='red'>
              {group}
            </AppTag>
          );
        }
        return <AppTag key={group}>{group}</AppTag>;
      })}
    </div>
  );
}

export function renderNumber(num) {
  if (num >= 1000000000) {
    return (num / 1000000000).toFixed(1) + 'B';
  } else if (num >= 1000000) {
    return (num / 1000000).toFixed(1) + 'M';
  } else if (num >= 10000) {
    return (num / 1000).toFixed(1) + 'k';
  } else {
    return num;
  }
}

function formatChargeEquivalentAmount(chargeAmount, precision = 6) {
  const normalized = Number(chargeAmount || 0);
  const chargeRate = getYYCPerUSD();
  if (!Number.isFinite(normalized)) {
    return '';
  }
  return (normalized / chargeRate)
    .toFixed(precision)
    .replace(/\.?0+$/, '');
}

export function formatDecimalNumber(value, maximumFractionDigits = 8) {
  const normalized = Number(value);
  if (!Number.isFinite(normalized)) {
    return '0';
  }
  return new Intl.NumberFormat(undefined, {
    minimumFractionDigits: 0,
    maximumFractionDigits,
  }).format(normalized);
}

export function formatAmountWithUnit(amount, unit, maximumFractionDigits = 8) {
  const normalizedUnit = (unit || '').toString().trim().toUpperCase();
  return formatUnitText(formatDecimalNumber(amount, maximumFractionDigits), normalizedUnit);
}

// Single source of truth for a fiat PAYMENT amount (the money a user actually paid
// for an order/top-up), as opposed to the credited quota/额度 which has its own
// YYC rendering (formatCreditAmount / formatAmountWithUnit).
// Canonical style: currency code first, then a 2-decimal amount — e.g. "CNY 12.00".
// This intentionally matches the majority of existing payment-amount callsites so
// adopting it is a pure centralization at those sites; the number-first outliers
// ("12.00 CNY") converge onto this one form.
export function formatPaymentAmount(amount, currency, fractionDigits = 2) {
  const code = (currency || 'CNY').toString().trim().toUpperCase();
  const normalized = Number(amount);
  const value = Number.isFinite(normalized) ? normalized : 0;
  return `${code} ${value.toFixed(fractionDigits)}`;
}

export function renderChargeAmount(chargeAmount, t, compact = true, amountPrecision = 6) {
  const normalized = Number(chargeAmount || 0);
  const triggerText = formatCreditAmount(normalized, compact);
  const amount = formatChargeEquivalentAmount(normalized, amountPrecision);
  if (!amount || typeof t !== 'function') {
    return <span>{triggerText}</span>;
  }
  return (
    <AppTooltip
      title={`${formatCreditAmount(normalized, false)} (${t('common.quota.display', { amount })})`}
    >
      <span>{triggerText}</span>
    </AppTooltip>
  );
}

const colors = [
  'red',
  'orange',
  'yellow',
  'olive',
  'green',
  'teal',
  'blue',
  'violet',
  'purple',
  'pink',
  'brown',
  'grey',
  'black',
];

export function renderColorLabel(text) {
  let hash = 0;
  for (let i = 0; i < text.length; i++) {
    hash = text.charCodeAt(i) + ((hash << 5) - hash);
  }
  let index = Math.abs(hash % colors.length);
  return (
    <AppTag color={colors[index]} className='router-tag'>
      {text}
    </AppTag>
  );
}

export function renderChannelTip(protocol) {
  let channel = getChannelProtocolOption(protocol);
  if (channel === undefined || channel.tip === undefined) {
    return <></>;
  }
  return (
    <AppAlert
      type='info'
      showIcon
      className='router-section-message'
      title={<div dangerouslySetInnerHTML={{ __html: channel.tip }}></div>}
    />
  );
}
