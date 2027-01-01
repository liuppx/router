import React, { useEffect, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { Link } from 'react-router-dom';
import { API, timestamp2string, withCardLabels } from '../../../helpers';
import { AppButton, AppPagination, AppSegmented, AppTable, AppTag } from '../../../router-ui';

const FulfillmentAudit = () => {
  const { t } = useTranslation();
  const label = (key, args) => t(`billing.audit.${key}`, args);
  const [query, setQuery] = useState({ status: 'open', page: 1, page_size: 20 });
  const [report, setReport] = useState(null);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    let active = true;
    setFailed(false);
    setReport(null);
    API.get('/api/v1/admin/flow/payment/audit', { params: query })
      .then(({ data }) => {
        if (!active) return;
        if (data.success && data.data?.summary) setReport(data.data);
        else setFailed(true);
      })
      .catch(() => { if (active) setFailed(true); });
    return () => { active = false; };
  }, [query]);

  if (failed) {
    return (
      <div className='billing-audit-summary'>
        {label('load_failed')}
        <AppButton onClick={() => setQuery({ ...query })}>{t('task.buttons.refresh')}</AppButton>
      </div>
    );
  }

  const summary = report?.summary;
  const merchantAudit = report?.merchant_audit ?? {};
  const status = summary?.failed_at ? 'failed' : !summary?.checked_at ? 'waiting'
    : report.open ? 'diff' : summary.orders ? 'consistent' : 'empty';
  const timeKey = query.status === 'resolved' ? 'resolved_at' : 'detected_at';
  const columns = [
    {
      title: label('record_id'), dataIndex: 'record_id', key: 'record_id', width: 300,
      render: (id, row) => row.order_id
        ? <Link to={`/admin/entitlement/topup/payment/${encodeURIComponent(row.order_id)}`}>{row.order_id}</Link>
        : id,
    },
    { title: label('reason'), dataIndex: 'reason', key: 'reason', render: (reason) => label(reason) },
    { title: label('evidence'), dataIndex: 'evidence', key: 'evidence', ellipsis: true },
    { title: label(timeKey), dataIndex: timeKey, key: timeKey, width: 190, render: (at) => timestamp2string(at) },
  ];

  return (
    <>
      <div className='billing-audit-summary'>
        <AppSegmented
          options={[
            { value: 'open', label: label('open', { count: report?.open ?? 0 }) },
            { value: 'resolved', label: label('resolved') },
          ]}
          value={query.status}
          onChange={(_, { value }) => setQuery({ ...query, status: value, page: 1 })}
        />
        {summary && (
          <>
            <AppTag color={{ failed: 'red', diff: 'orange', consistent: 'green' }[status]}>
              {label(status)}
            </AppTag>
            {summary.failed_at ? timestamp2string(summary.failed_at) : summary.checked_at > 0 && (
              <span>
                {timestamp2string(summary.from_at)} - {timestamp2string(summary.through)}
                {' · '}{label('count', { count: summary.orders })}
              </span>
            )}
            {Object.entries(merchantAudit).map(([resource, checkpoint]) => {
              const scanStatus = checkpoint.failed_at ? 'scan_failed' : checkpoint.checked_at ? 'scan_checked' : 'scan_waiting';
              return (
                <AppTag key={resource} color={scanStatus === 'scan_failed' ? 'red' : scanStatus === 'scan_checked' ? 'green' : 'default'}>
                  {label(`merchant_${resource}s`)} · {label(scanStatus)}
                  {checkpoint.checked_at > 0 && ` · ${timestamp2string(checkpoint.checked_at)}`}
                </AppTag>
              );
            })}
          </>
        )}
      </div>
      <div className='router-table-scroll-x'>
        <AppTable
          className='router-list-table router-table-cardify'
          rowKey={(item) => [item.resource_type, item.record_id, item.reason].join(':')}
          loading={!report}
          pagination={false}
          scroll={{ x: 850 }}
          columns={withCardLabels(columns)}
          dataSource={report?.items ?? []}
        />
      </div>
      <div className='router-pagination-wrap-md'>
        <AppPagination
          activePage={query.page}
          total={report?.total ?? 0}
          pageSize={query.page_size}
          onPageChange={(_, { activePage, pageSize }) => setQuery({
            ...query, page: pageSize && pageSize !== query.page_size ? 1 : activePage,
            page_size: pageSize || query.page_size,
          })}
        />
      </div>
    </>
  );
};

export default FulfillmentAudit;
