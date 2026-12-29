import React from 'react';
import {
  AppButton,
  AppField,
  AppFormActions,
  AppFormRow,
  AppInput,
  AppModal,
  AppSelect,
  AppSwitch,
} from '../../../router-ui';

const ChannelModelEditorModal = ({
  t,
  open,
  onClose,
  detailModelMutating,
  detailEditingModelRow,
  normalizeChannelModelType,
  updateModelConfigField,
  providerDataLoading,
  getProviderSelectOptionsForModel,
  resolvePreferredProviderForModel,
  openAppendProviderModal,
  canSelectChannelModel,
  toggleModelSelection,
  saveDetailModelsConfig,
}) => {
  const canToggleModelEnabled = canSelectChannelModel(detailEditingModelRow || {});

  return (
    <AppModal
      size='small'
      open={open}
      onClose={onClose}
      closeOnDimmerClick={!detailModelMutating}
      closeOnEscape={!detailModelMutating}
      className='router-channel-model-editor-modal'
      title={`${t('common.edit')} · ${detailEditingModelRow?.upstream_model || '-'}`}
      footer={
        <AppFormActions>
          <AppButton
            type='button'
            className='router-modal-button'
            onClick={onClose}
            disabled={detailModelMutating}
          >
            {t('channel.edit.buttons.cancel')}
          </AppButton>
          <AppButton
            type='button'
            className='router-modal-button'
            color='blue'
            loading={detailModelMutating}
            disabled={detailModelMutating}
            onClick={saveDetailModelsConfig}
          >
            {t('channel.edit.buttons.save')}
          </AppButton>
        </AppFormActions>
      }
    >
      {detailEditingModelRow ? (
        <div className='router-channel-model-editor-form'>
          <div className='router-channel-model-editor-card'>
            <div className='router-channel-model-editor-section-title'>
              {t('channel.edit.model_selector.editor.info_title')}
            </div>
            <AppFormRow>
              <AppField label={t('channel.edit.model_selector.table.name')} readOnly>
                <AppInput
                  className='router-modal-input'
                  value={detailEditingModelRow.upstream_model || '-'}
                  readOnly
                />
              </AppField>
              <AppField label={t('channel.edit.model_selector.table.type')} readOnly>
                <AppInput
                  className='router-modal-input'
                  value={t(
                    `channel.model_types.${normalizeChannelModelType(detailEditingModelRow.type)}`,
                  )}
                  readOnly
                />
              </AppField>
            </AppFormRow>
            <AppField label={t('channel.edit.model_selector.table.providers')}>
              <div className='router-channel-model-editor-provider-row'>
                <AppSelect
                  fluid
                  className='router-modal-dropdown'
                  placeholder={t(
                    'channel.edit.model_selector.editor.provider_placeholder',
                  )}
                  options={getProviderSelectOptionsForModel(
                    detailEditingModelRow,
                  )}
                  value={resolvePreferredProviderForModel(
                    detailEditingModelRow,
                  )}
                  disabled={
                    providerDataLoading ||
                    getProviderSelectOptionsForModel(detailEditingModelRow)
                      .length === 0
                  }
                  onChange={(e, { value }) =>
                    updateModelConfigField(
                      detailEditingModelRow.upstream_model,
                      'provider',
                      value || '',
                    )
                  }
                />
                {getProviderSelectOptionsForModel(detailEditingModelRow)
                  .length === 0 ? (
                  <>
                    <span className='router-text-meta'>
                      {t('channel.edit.model_selector.editor.provider_empty')}
                    </span>
                    <AppButton
                      type='button'
                      className='router-inline-button'
                      basic
                      onClick={() => openAppendProviderModal(detailEditingModelRow)}
                    >
                      {t('channel.edit.model_selector.provider_add')}
                    </AppButton>
                  </>
                ) : null}
              </div>
            </AppField>
          </div>

          <div className='router-channel-model-editor-card'>
            <div className='router-channel-model-editor-section-title'>
              {t('channel.edit.model_selector.editor.status_title')}
            </div>
            <AppFormRow>
              <AppField
                label={t('channel.edit.model_selector.editor.upstream_return_title')}
                readOnly
              >
                <AppInput
                  className='router-modal-input'
                  value={[
                    t(
                      `channel.edit.model_selector.upstream_return_status.${
                        detailEditingModelRow.sync_status || 'unknown'
                      }`,
                    ),
                    Number(detailEditingModelRow.last_synced_at || 0) > 0
                      ? new Date(
                          detailEditingModelRow.last_synced_at * 1000,
                        ).toLocaleString()
                      : '',
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                  readOnly
                />
              </AppField>
            </AppFormRow>
            <AppFormRow>
              <AppField
                label={t('channel.edit.model_selector.editor.enable_block_reason_title')}
                readOnly
              >
                <AppInput
                  className='router-modal-input'
                  value={detailEditingModelRow.enable_block_reason || '-'}
                  readOnly
                />
              </AppField>
            </AppFormRow>
            <div className='router-channel-model-editor-toggle-row'>
              <div className='router-channel-model-editor-toggle-copy'>
                <div className='router-channel-model-editor-toggle-label'>
                  {t('channel.edit.model_selector.table.selected')}
                </div>
                <div className='router-channel-model-editor-toggle-hint'>
                  {t('channel.edit.model_selector.editor.status_hint')}
                </div>
              </div>
              <AppSwitch
                checked={!!detailEditingModelRow.selected}
                disabled={
                  detailModelMutating ||
                  providerDataLoading ||
                  (!canToggleModelEnabled && !detailEditingModelRow.selected)
                }
                onChange={(_, { checked }) =>
                  toggleModelSelection(
                    detailEditingModelRow.upstream_model,
                    checked === true,
                  )
                }
              />
            </div>
          </div>

        </div>
      ) : null}
    </AppModal>
  );
};

export default ChannelModelEditorModal;
