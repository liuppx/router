import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import InfoHint from '../../components/InfoHint';
import { API, showError, showSuccess } from '../../helpers';
import {
  AppButton,
  AppErrorState,
  AppModal,
  AppSkeleton,
} from '../../router-ui';
import './index.css';

const routesPath = '/api/v1/public/community-offer-routing/model-routes';

async function readList(path, params) {
  const { data } = await API.get(path, { params, skipErrorHandler: true });
  if (!data?.success) throw new Error(data?.message);
  return Array.isArray(data.data) ? data.data : [];
}

export function useOffers({ model, pinnedOnly = false } = {}) {
  const [result, setResult] = useState(null);
  const [revision, setRevision] = useState(0);
  const reload = () => setRevision((n) => n + 1);

  useEffect(() => {
    let active = true;
    setResult(null);
    const load = async () => {
      const catalog = () =>
        readList('/api/v1/public/model-services/offers', {
          model: model || undefined,
          limit: 200,
        });
      const routes = readList(routesPath);
      if (!pinnedOnly) return Promise.all([routes, catalog()]);
      const pins = await routes;
      // Unlisted offers and catalog outages must never prevent unpinning.
      return [pins, pins.length ? await catalog().catch(() => []) : []];
    };
    load()
      .then(([routes, offers]) => {
        if (active) setResult({ routes, offers });
      })
      .catch(() => {
        if (active) setResult({ failed: true });
      });
    return () => {
      active = false;
    };
  }, [model, pinnedOnly, revision]);

  return { result, reload };
}

export function OfferStatus({ result, reload }) {
  const { t } = useTranslation();
  if (!result) return <AppSkeleton count={2} />;
  if (!result.failed) return null;
  return (
    <AppErrorState
      message={t('community_services.load_failed')}
      retryText={t('common.retry')}
      onRetry={reload}
    />
  );
}

export const offerPrice = (micros) => String(micros / 1_000_000);

export function SourceDialog({ selection, onClose, onSaved }) {
  const { t } = useTranslation();
  const [saving, setSaving] = useState(false);
  if (!selection) return null;
  const { action, row } = selection;
  const remove = action === 'remove';
  const label = t(`community_services.${action}`);
  const submit = async () => {
    setSaving(true);
    try {
      const { data } = remove
        ? await API.delete(`${routesPath}/${encodeURIComponent(row.model)}`)
        : await API.put(routesPath, {
            model: row.model,
            offer_id: row.offer_id,
          });
      if (!data?.success) throw new Error(data?.message);
      showSuccess(
        t(remove ? 'community_services.removed' : 'community_services.saved', {
          model: row.model,
        })
      );
      onClose();
      onSaved();
    } catch (error) {
      showError(error?.message || t('community_services.save_failed'));
    } finally {
      setSaving(false);
    }
  };
  return (
    <AppModal
      open
      size='tiny'
      title={label}
      onClose={() => !saving && onClose()}
      footer={
        <>
          <AppButton disabled={saving} onClick={onClose}>
            {t('common.cancel')}
          </AppButton>
          <AppButton color='blue' onClick={submit} loading={saving}>
            {label}
          </AppButton>
        </>
      }
    >
      <div className='offer-confirmation'>
        {remove ? (
          t('community_services.restore', { model: row.model })
        ) : (
          <>
            <strong>{row.model}</strong>
            <div>
              {row.service_name} · {row.publisher_display_name}
            </div>
            <div>
              {t('community_services.input')}{' '}
              {offerPrice(row.input_price_micros)} ·{' '}
              {t('community_services.output')}{' '}
              {offerPrice(row.output_price_micros)} (
              {t('community_services.unit')})
            </div>
            <p>{t('community_services.effect')}</p>
          </>
        )}
      </div>
    </AppModal>
  );
}

export default function FixedSources() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const { result, reload } = useOffers({ pinnedOnly: true });
  const [selection, setSelection] = useState(null);
  const byID = new Map(result?.offers?.map((row) => [row.offer_id, row]));
  return (
    <section className='fixed-sources'>
      <div className='fixed-source-row'>
        <h2>
          {t('community_services.sources')}
          <InfoHint label={t('community_services.sources')}>
            {t('community_services.effect')}
          </InfoHint>
        </h2>
        <AppButton onClick={() => navigate('/workspace/community-services')}>
          {t('community_services.title')}
        </AppButton>
      </div>
      <OfferStatus result={result} reload={reload} />
      {result?.routes?.map((route) => {
        const offer = byID.get(route.offer_id);
        return (
          <div key={route.model} className='fixed-source-row'>
            <div>
              <strong>{route.model}</strong>
              <div>
                {offer
                  ? `${offer.service_name} · ${offer.publisher_display_name}`
                  : t('community_services.pinned')}
              </div>
            </div>
            <div className='fixed-source-actions'>
              <AppButton
                onClick={() =>
                  navigate(
                    `/workspace/community-services?model=${encodeURIComponent(
                      route.model
                    )}`
                  )
                }
              >
                {t('community_services.replace')}
              </AppButton>
              <AppButton
                onClick={() => setSelection({ action: 'remove', row: route })}
              >
                {t('community_services.remove')}
              </AppButton>
            </div>
          </div>
        );
      })}
      <SourceDialog
        selection={selection}
        onClose={() => setSelection(null)}
        onSaved={reload}
      />
    </section>
  );
}
