import React, { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate, useSearchParams } from 'react-router-dom';
import InfoHint from '../../components/InfoHint';
import {
  AppButton,
  AppEmpty,
  AppFilterHeader,
  AppInput,
  AppTag,
} from '../../router-ui';
import {
  OfferStatus,
  SourceDialog,
  offerPrice,
  useOffers,
} from './FixedSources';

function policyText(value, t) {
  if (!value) return '';
  try {
    const policy = typeof value === 'string' ? JSON.parse(value) : value;
    return Object.entries(policy)
      .map(([key, item]) => {
        if (key === 'retention' && item === 'none')
          return t('community_services.no_retention');
        if (key === 'training_usage' && item === 'prohibited')
          return t('community_services.no_training');
        return `${key}: ${
          typeof item === 'string' ? item : JSON.stringify(item)
        }`;
      })
      .join(' · ');
  } catch {
    return String(value);
  }
}

export default function CommunityServices() {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [params, setParams] = useSearchParams();
  const model = params.get('model') || '';
  const [query, setQuery] = useState(model);
  const [selection, setSelection] = useState(null);
  const { result, reload } = useOffers({ model });
  const pinned = new Map(
    result?.routes?.map((route) => [route.model, route.offer_id])
  );
  const filter = (value) => {
    setQuery(value);
    if (model === value) reload();
    else setParams(value ? { model: value } : {}, { replace: true });
  };
  const input = t('community_services.input');
  const output = t('community_services.output');

  return (
    <div className='dashboard-container community-services-page'>
      <AppFilterHeader
        breadcrumbs={[
          {
            key: 'channels',
            label: t('personal_routing.title'),
            onClick: () => navigate('/workspace/channels'),
          },
          {
            key: 'rules',
            label: t('community_services.routing'),
            onClick: () => navigate('/workspace/channels?tab=routes'),
          },
          {
            key: 'offers',
            label: (
              <span role='heading' aria-level={1}>
                {t('community_services.title')}
              </span>
            ),
            active: true,
          },
        ]}
        meta={
          <InfoHint label={t('community_services.sources')}>
            {t('community_services.effect')}
          </InfoHint>
        }
      />
      <div className='offer-toolbar'>
        <form
          onSubmit={(event) => {
            event.preventDefault();
            filter(query.trim());
          }}
        >
          <AppInput
            value={query}
            placeholder={t('community_services.filter')}
            aria-label={t('community_services.filter')}
            allowClear
            onClear={() => filter('')}
            onChange={(event) => setQuery(event.target.value)}
          />
          <AppButton color='blue' htmlType='submit'>
            {t('community_services.search')}
          </AppButton>
        </form>
        <span>{t('community_services.unit')}</span>
      </div>
      <OfferStatus result={result} reload={reload} />
      {result?.offers?.length === 0 && (
        <AppEmpty>{t('community_services.empty')}</AppEmpty>
      )}
      {result?.offers?.length > 0 && (
        <table
          className='offer-table'
          aria-label={t('community_services.title')}
        >
          <thead>
            <tr>
              <th>{t('community_services.model')}</th>
              <th>{t('community_services.source')}</th>
              <th>{input}</th>
              <th>{output}</th>
              <th>{t('common.operation')}</th>
            </tr>
          </thead>
          <tbody>
            {result.offers.map((row) => {
              const current = pinned.get(row.model);
              const selected = current === row.offer_id;
              const action = selected ? 'remove' : current ? 'replace' : 'pin';
              const policy = policyText(row.data_policy, t);
              return (
                <tr key={row.offer_id}>
                  <td>
                    <strong>{row.model}</strong>{' '}
                    {selected && (
                      <AppTag color='blue'>
                        {t('community_services.pinned')}
                      </AppTag>
                    )}
                  </td>
                  <td>
                    {row.service_name}
                    {policy && (
                      <InfoHint label={t('community_services.policy')}>
                        {policy}
                      </InfoHint>
                    )}
                    <div className='offer-publisher'>
                      {[
                        row.publisher_display_name,
                        row.region,
                        row.publisher_level === 'verified_community' &&
                          t('community_services.verified'),
                      ]
                        .filter(Boolean)
                        .join(' · ')}
                    </div>
                  </td>
                  <td data-label={input}>
                    {offerPrice(row.input_price_micros)}
                  </td>
                  <td data-label={output}>
                    {offerPrice(row.output_price_micros)}
                  </td>
                  <td>
                    <AppButton onClick={() => setSelection({ row, action })}>
                      {t(`community_services.${action}`)}
                    </AppButton>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      )}
      <SourceDialog
        selection={selection}
        onClose={() => setSelection(null)}
        onSaved={reload}
      />
    </div>
  );
}
