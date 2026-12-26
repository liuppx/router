import React from 'react';
import { timestamp2string } from '../../helpers';
import { formatRequestCount } from '../../helpers/package';
import BalanceGroup, {
  isBalanceGroupPaused,
} from '../../components/BalanceGroup';
import { AppIcon, AppTag } from '../../router-ui';

const renderQuotaCardStatus = (status, t) => {
  switch (String(status || '').trim()) {
    case 'active':
      return (
        <AppTag color='green'>{t('topup.quota_cards.status.active')}</AppTag>
      );
    case 'expired':
      return (
        <AppTag color='grey'>{t('topup.quota_cards.status.expired')}</AppTag>
      );
    case 'exhausted':
      return (
        <AppTag color='grey'>{t('topup.quota_cards.status.exhausted')}</AppTag>
      );
    case 'replaced':
      return (
        <AppTag color='blue'>{t('topup.quota_cards.status.replaced')}</AppTag>
      );
    case 'canceled':
      return (
        <AppTag color='red'>{t('topup.quota_cards.status.canceled')}</AppTag>
      );
    default:
      return <AppTag>{t('topup.quota_cards.status.unknown')}</AppTag>;
  }
};

const getQuotaCardKindLabel = (kind, t) => {
  switch (String(kind || '').trim()) {
    case 'package':
      return t('topup.quota_cards.kind.package');
    case 'redemption':
      return t('topup.quota_cards.kind.redemption');
    case 'gift':
      return t('topup.quota_cards.kind.gift');
    case 'topup':
    default:
      return t('topup.quota_cards.kind.topup');
  }
};

const QuotaCardItem = ({ card, renderAmount, onClick, t }) => {
  const isRequestCount = card?.metric === 'request_count';
  const active = card?.status === 'active';
  const unlimited =
    isRequestCount &&
    (card?.package?.usage?.unlimited === true ||
      Number(card?.package?.period_limit || 0) <= 0);
  const formatValue = (value, allowUnlimited = false) => {
    if (isRequestCount) {
      if (allowUnlimited && unlimited) {
        return t('common.unlimited');
      }
      return `${formatRequestCount(value)} ${t('package_manage.request_unit')}`;
    }
    return renderAmount(value);
  };
  const primaryValue = active ? card?.remaining_amount : card?.total_amount;
  const primaryLabel = active
    ? t('topup.quota_cards.remaining')
    : t('topup.quota_cards.total');

  return (
    <button
      type='button'
      className='router-quota-card'
      onClick={() => onClick?.(card)}
    >
      <div className='router-quota-card-header'>
        <div className='router-quota-card-heading'>
          <span className='router-quota-card-kind'>
            <AppIcon
              name={
                card.kind === 'package'
                  ? 'cubes'
                  : card.kind === 'topup'
                  ? 'wallet'
                  : 'gift'
              }
            />{' '}
            {card?.balance_lot?.group_status === 'shared'
              ? t('topup.balance_lots.group.shared')
              : getQuotaCardKindLabel(card?.kind, t)}
          </span>
          <span className='router-quota-card-name' title={card?.name}>
            {card?.name || '-'}
          </span>
        </div>
        {(!active || !isBalanceGroupPaused(card?.balance_lot)) &&
          renderQuotaCardStatus(card?.status, t)}
      </div>
      <div className='router-quota-card-primary'>
        <span>{primaryLabel}</span>
        <strong>{formatValue(primaryValue, active)}</strong>
      </div>
      <div className='router-quota-card-metrics'>
        <div>
          <span>
            {t(
              active ? 'topup.quota_cards.total' : 'topup.quota_cards.remaining'
            )}
          </span>
          <strong>
            {formatValue(
              active ? card?.total_amount : card?.remaining_amount,
              active
            )}
          </strong>
        </div>
        <div>
          <span>{t('topup.quota_cards.used')}</span>
          <strong>{formatValue(card?.used_amount)}</strong>
        </div>
      </div>
      <div className='router-quota-card-footer'>
        {card?.balance_lot && card.balance_lot.group_status !== 'shared' && (
          <BalanceGroup lot={card.balance_lot} />
        )}
        <span>
          {t('topup.quota_cards.expires_at')}{' '}
          {Number(card?.expires_at || 0) > 0
            ? timestamp2string(card.expires_at)
            : t('common.never')}
        </span>
        <AppIcon name='right chevron' />
      </div>
    </button>
  );
};

export default QuotaCardItem;
