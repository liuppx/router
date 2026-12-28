import React from 'react';
import { useTranslation } from 'react-i18next';
import { useNavigate } from 'react-router-dom';
import {
  AppButton,
  AppFilterHeader,
  AppIcon,
  AppSection,
} from '../../router-ui';
import useOnboardingProgress from '../../hooks/useOnboardingProgress';

const WorkspaceStart = () => {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const chatLink = String(localStorage.getItem('chat_link') || '').trim();
  const { progress, loading, error, retry, steps, doneCount, total } =
    useOnboardingProgress();

  const currentStepIndex = steps.findIndex((step) => !step.done);
  const complete = progress && currentStepIndex === -1;

  const openChat = () => window.open(chatLink, '_blank', 'noopener,noreferrer');
  const renderCallActions = () => (
    <div className='router-workspace-start-actions'>
      {chatLink ? (
        <AppButton
          type='button'
          color='blue'
          className='router-inline-button'
          onClick={openChat}
        >
          {t('workspace_start.actions.open_chat')}
        </AppButton>
      ) : null}
      <AppButton
        type='button'
        className='router-inline-button'
        onClick={() => navigate('/workspace/service/cli-guide')}
      >
        {t('workspace_start.actions.view_guide')}
      </AppButton>
    </div>
  );

  const renderActions = (key) => {
    if (key === 'models') {
      return (
        <div className='router-workspace-start-actions'>
          <AppButton
            type='button'
            color='blue'
            className='router-inline-button'
            onClick={() => navigate('/workspace/service/pricing')}
          >
            {t('workspace_start.actions.view_pricing')}
          </AppButton>
          <AppButton
            type='button'
            className='router-inline-button'
            onClick={() => navigate('/workspace/channels')}
          >
            {t('workspace_start.actions.configure_personal_channel')}
          </AppButton>
        </div>
      );
    }
    if (key === 'token') {
      return (
        <AppButton
          type='button'
          color='blue'
          className='router-inline-button'
          onClick={() => navigate('/workspace/token/add')}
        >
          {t('workspace_start.actions.create_token')}
        </AppButton>
      );
    }
    return renderCallActions();
  };

  return (
    <div className='dashboard-container router-workspace-start-page'>
      <AppFilterHeader
        breadcrumbs={[
          { key: 'workspace', label: t('header.workspace') },
          { key: 'start', label: t('workspace_start.title'), active: true },
        ]}
        title={t('workspace_start.title')}
      />

      {loading && !progress ? (
        <AppSection className='router-workspace-start-panel'>
          <div
            className='router-workspace-start-state'
            role='status'
            aria-busy='true'
          >
            {t('common.loading')}
          </div>
        </AppSection>
      ) : error || !progress ? (
        <AppSection className='router-workspace-start-panel'>
          <div
            className='router-workspace-start-state'
            role='alert'
            aria-live='assertive'
          >
            <AppIcon name='warning sign' />
            <span>{t('workspace_start.progress.load_failed')}</span>
            <AppButton
              type='button'
              className='router-inline-button'
              onClick={retry}
            >
              {t('common.retry')}
            </AppButton>
          </div>
        </AppSection>
      ) : (
        <AppSection className='router-workspace-start-panel'>
          <div className='router-workspace-start-progress-header'>
            <span>
              {complete
                ? t('workspace_start.progress.complete')
                : t('workspace_start.progress.label', {
                    done: doneCount,
                    total,
                  })}
            </span>
            <div
              className='router-workspace-start-progress-track'
              role='progressbar'
              aria-label={t('workspace_start.progress.aria_label', {
                done: doneCount,
                total,
              })}
              aria-valuemin={0}
              aria-valuemax={total}
              aria-valuenow={doneCount}
            >
              <span
                className='router-workspace-start-progress-fill'
                style={{ width: `${(doneCount / total) * 100}%` }}
              />
            </div>
          </div>

          <ol className='router-workspace-start-steps'>
            {steps.map((step, index) => {
              const current = index === currentStepIndex;
              return (
                <li
                  key={step.key}
                  className={[
                    'router-workspace-start-step',
                    step.done ? 'is-done' : '',
                    current ? 'is-current' : '',
                  ]
                    .filter(Boolean)
                    .join(' ')}
                  aria-current={current ? 'step' : undefined}
                  aria-label={t('workspace_start.progress.step_aria_label', {
                    step: t(`workspace_start.steps.${step.key}.title`),
                    status: t(
                      step.done
                        ? 'workspace_start.progress.status.done'
                        : current
                          ? 'workspace_start.progress.status.current'
                          : 'workspace_start.progress.status.upcoming',
                    ),
                  })}
                >
                  <span
                    className='router-workspace-start-step-status'
                    aria-hidden='true'
                  >
                    {step.done ? <AppIcon name='check' /> : index + 1}
                  </span>
                  <span className='router-workspace-start-step-title'>
                    {t(`workspace_start.steps.${step.key}.title`)}
                  </span>
                  {current ? (
                    <div className='router-workspace-start-step-actions'>
                      {renderActions(step.key)}
                    </div>
                  ) : null}
                </li>
              );
            })}
          </ol>

          {complete ? (
            <div className='router-workspace-start-complete-actions'>
              {renderCallActions()}
            </div>
          ) : null}
        </AppSection>
      )}
    </div>
  );
};

export default WorkspaceStart;
