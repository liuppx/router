import React, { useCallback, useEffect, useState } from 'react';
import InfoHint from '../../components/InfoHint';
import { useTranslation } from 'react-i18next';
import { useLocation, useNavigate } from 'react-router-dom';
import { API } from '../../helpers';
import {
  AppButton,
  AppErrorState,
  AppIcon,
  AppSegmented,
  AppSkeleton,
  AppTooltip,
} from '../../router-ui';
import { formatCreditAmount } from '../../helpers/render';
import BalanceGroup, {
  isBalanceGroupPaused,
} from '../../components/BalanceGroup';
import QuotaCardItem from './QuotaCardItem';
import SpendingCalendar from './SpendingCalendar';
import RedeemCodePage from './RedeemCodePage';
import { useTopUpWorkspace } from './shared.jsx';

const QuotaAmount = ({ label, children }) => (
  <div className='router-quota-summary-item router-topup-statistic'>
    <span>{label}</span>
    <strong>{children}</strong>
  </div>
);

const QuotaPage = () => {
  const { t, i18n } = useTranslation();
  const navigate = useNavigate();
  const location = useLocation();
  const currentPagePath = `${location.pathname}${location.search}${location.hash}`;
  const { renderDisplayAmount } = useTopUpWorkspace();
  const [format, setFormat] = useState('compact');
  const renderAmount = (value) =>
    renderDisplayAmount(
      value,
      format === 'compact' ? i18n.language : undefined
    );
  const [overview, setOverview] = useState(null);
  const [cards, setCards] = useState([]);
  const [spend, setSpend] = useState(null);
  const [tokenTotal, setTokenTotal] = useState(null);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState('');
  const [redeemOpen, setRedeemOpen] = useState(false);

  const loadQuotaPage = useCallback(async () => {
    setLoading(true);
    setLoadError('');
    try {
      const [overviewResponse, cardsResponse, spendResponse, tokenResponse] =
        await Promise.all([
          API.get('/api/v1/public/user/quota/overview', {
            skipErrorHandler: true,
          }),
          API.get('/api/v1/public/user/quota/cards', {
            skipErrorHandler: true,
            params: { scope: 'active', page: 1, page_size: 50 },
          }),
          API.get('/api/v1/public/user/spend/overview', {
            skipErrorHandler: true,
            params: { period: 'last_30_days' },
          }).catch(() => null),
          API.get('/api/v1/public/token/?page=1', {
            skipErrorHandler: true,
          }).catch(() => null),
        ]);
      const overviewPayload = overviewResponse?.data || {};
      const cardsPayload = cardsResponse?.data || {};
      if (!overviewPayload.success || !overviewPayload.data) {
        throw new Error(
          overviewPayload.message || t('topup.quota_overview.load_failed')
        );
      }
      if (!cardsPayload.success) {
        throw new Error(
          cardsPayload.message || t('topup.quota_cards.load_failed')
        );
      }
      setOverview(overviewPayload.data || null);
      setCards(
        Array.isArray(cardsPayload.data?.items) ? cardsPayload.data.items : []
      );
      const spendPayload = spendResponse?.data;
      setSpend(spendPayload?.success ? spendPayload.data || null : null);
      const tokenPayload = tokenResponse?.data;
      if (tokenPayload?.success) {
        setTokenTotal(
          Number(
            tokenPayload.meta?.total ||
              (Array.isArray(tokenPayload.data) ? tokenPayload.data.length : 0)
          )
        );
      } else {
        setTokenTotal(null);
      }
    } catch (error) {
      const message = !error?.isAxiosError && error?.message;
      setLoadError(message || t('topup.quota_overview.load_failed'));
    } finally {
      setLoading(false);
    }
  }, [t]);

  useEffect(() => {
    loadQuotaPage().then();
  }, [loadQuotaPage]);

  const openCardDetail = useCallback(
    (card) => {
      const kind = String(card?.kind || '').trim();
      const id = String(card?.id || '').trim();
      if (!kind || !id) {
        return;
      }
      navigate(
        `/workspace/topup/cards/${encodeURIComponent(
          kind
        )}/${encodeURIComponent(id)}`,
        { state: { from: currentPagePath } }
      );
    },
    [navigate, currentPagePath]
  );

  if (loadError) {
    return (
      <AppErrorState
        message={loadError}
        onRetry={loadQuotaPage}
        retryText={t('common.retry')}
      />
    );
  }
  if (!overview && loading) return <AppSkeleton variant='cards' count={3} />;

  return (
    <div className='router-topup-quota-layout' aria-busy={loading}>
      <section>
        <div className='quota-heading'>
          <div className='quota-actions'>
            <h1>
              {t('topup.quota_overview.title')}
              <InfoHint label={t('topup.quota_overview.title')}>
                {t('topup.quota_overview.hint')}
              </InfoHint>
            </h1>
            <AppSegmented
              value={format}
              options={['compact', 'exact'].map((value) => ({
                value,
                label: t(`topup.quota_overview.${value}`),
              }))}
              onChange={(_, { value }) => setFormat(value)}
            />
          </div>
          <div className='quota-actions'>
            <AppTooltip title={t('common.refresh')}>
              <AppButton
                aria-label={t('common.refresh')}
                icon={<AppIcon name='exchange' />}
                loading={loading}
                onClick={loadQuotaPage}
              />
            </AppTooltip>
            <AppButton
              icon={<AppIcon name='gift' />}
              onClick={() => setRedeemOpen(true)}
            >
              {t('topup.redeem.entry_button')}
            </AppButton>
            <AppButton
              color='blue'
              onClick={() => navigate('/workspace/service/pricing')}
            >
              {t('workspace_start.actions.view_pricing')}
            </AppButton>
          </div>
        </div>
        <div className='router-quota-summary-grid'>
          <div className='quota-primary'>
            <QuotaAmount label={t('topup.quota_overview.remaining')}>
              {renderAmount(overview?.remaining_amount)}
            </QuotaAmount>
            {overview?.total_amount > 0 && (
              <progress
                aria-label={t('topup.quota_overview.remaining')}
                max={overview.total_amount}
                value={overview.remaining_amount}
              />
            )}
            <div className='quota-totals'>
              <QuotaAmount label={t('topup.quota_overview.used')}>
                {renderAmount(overview?.used_amount)}
              </QuotaAmount>
              <QuotaAmount label={t('topup.quota_overview.total')}>
                {renderAmount(overview?.total_amount)}
              </QuotaAmount>
            </div>
          </div>
          <div className='quota-sources'>
            <QuotaAmount label={t('topup.quota_overview.balance_card')}>
              {renderAmount(overview?.balance?.current_amount)}
            </QuotaAmount>
            <QuotaAmount label={t('topup.quota_overview.package_remaining')}>
              {renderAmount(overview?.package?.remaining_amount)}
            </QuotaAmount>
            <div className='quota-activity'>
              <span>
                <AppIcon name='key' /> {t('topup.quota_overview.token_count')}{' '}
                <b>{tokenTotal?.toLocaleString() ?? '-'}</b>
              </span>
              <span>
                <AppIcon name='chart line' />{' '}
                {t('topup.quota_overview.recent_requests')}{' '}
                <b>{spend?.period_requests?.toLocaleString() ?? '-'}</b>
              </span>
            </div>
          </div>
        </div>
        {overview?.balance?.groups?.length > 0 && (
          <div className='router-quota-group-list'>
            <span className='router-text-muted'>
              {t('topup.balance_lots.group.available')}
              {overview.balance.shared_refund_amount > 0 && (
                <InfoHint label={t('topup.balance_lots.group.shared')}>
                  {t('topup.balance_lots.group.refund_hint', {
                    amount: formatCreditAmount(overview.balance.shared_refund_amount),
                  })}
                </InfoHint>
              )}
            </span>
            {overview.balance.groups.map((group) => (
              <span
                key={group.group_id || 'unverified'}
                className='router-quota-group-row'
              >
                <BalanceGroup lot={group} />
                {isBalanceGroupPaused(group) ? (
                  <span className='router-text-muted'>
                    {t('topup.balance_lots.group.retained')}{' '}
                    {renderAmount(group.remaining_amount)}
                  </span>
                ) : (
                  <strong>{renderAmount(group.available_amount)}</strong>
                )}
              </span>
            ))}
          </div>
        )}
      </section>

      <section>
        <div className='quota-heading'>
          <h2>{t('topup.quota_cards.active_title')}</h2>
          <AppButton
            icon={<AppIcon name='history' />}
            onClick={() => navigate('/workspace/topup?tab=history')}
          >
            {t('topup.quota_cards.history_button')}
          </AppButton>
        </div>
        {cards.length > 0 ? (
          <div className='router-quota-card-grid'>
            {cards.map((card) => (
              <QuotaCardItem
                key={`${card.kind}-${card.id}`}
                card={card}
                renderAmount={renderAmount}
                onClick={openCardDetail}
                t={t}
              />
            ))}
          </div>
        ) : loading ? (
          <AppSkeleton variant='cards' count={4} />
        ) : (
          <div className='router-empty'>
            <div className='router-empty-cta'>
              <div className='router-empty-cta-text'>
                {t('topup.quota_cards.active_empty')}
              </div>
              <AppButton
                color='blue'
                onClick={() => navigate('/workspace/service/pricing')}
              >
                {t('workspace_start.actions.view_pricing')}
              </AppButton>
            </div>
          </div>
        )}
      </section>

      <div className='dashboard-spend-section'>
        <div className='dashboard-spend-stack'>
          <SpendingCalendar compact={format === 'compact'} />
        </div>
      </div>

      <RedeemCodePage
        open={redeemOpen}
        onClose={() => setRedeemOpen(false)}
        onRedeemed={() => loadQuotaPage()}
      />
    </div>
  );
};

export default QuotaPage;
