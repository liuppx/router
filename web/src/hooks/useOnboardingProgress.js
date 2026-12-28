import { useCallback, useEffect, useState } from 'react';
import { API } from '../helpers';

const TOTAL_ITEMS = 3;

export const getOnboardingSteps = (progress) => {
  if (!progress) return [];

  const hasModels = Boolean(progress.has_available_models);
  const hasToken = hasModels && Boolean(progress.has_token);
  const hasApiCall = hasToken && Boolean(progress.has_api_call);

  return [
    { key: 'models', done: hasModels },
    { key: 'token', done: hasToken },
    { key: 'call', done: hasApiCall },
  ];
};

const computeDoneCount = (progress) => {
  if (!progress) return 0;
  const steps = getOnboardingSteps(progress);
  const nextStep = steps.findIndex((step) => !step.done);
  return nextStep === -1 ? TOTAL_ITEMS : nextStep;
};

export const useOnboardingProgress = (enabled = true) => {
  const [progress, setProgress] = useState(null);
  const [loading, setLoading] = useState(enabled);
  const [error, setError] = useState(false);
  const [requestKey, setRequestKey] = useState(0);

  useEffect(() => {
    if (!enabled) {
      setProgress(null);
      setLoading(false);
      setError(false);
      return undefined;
    }

    let cancelled = false;
    setLoading(true);
    setError(false);
    API.get('/api/v1/public/user/onboarding/progress', {
      skipErrorHandler: true,
    })
      .then((response) => {
        if (cancelled) return;
        const data = response?.data?.success
          ? response?.data?.data || null
          : null;
        const validProgress =
          data &&
          typeof data.has_available_models === 'boolean' &&
          typeof data.has_token === 'boolean' &&
          typeof data.has_api_call === 'boolean';
        if (!validProgress) {
          setProgress(null);
          setError(true);
          return;
        }
        setProgress(data);
      })
      .catch(() => {
        if (cancelled) return;
        setProgress(null);
        setError(true);
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });

    return () => {
      cancelled = true;
    };
  }, [enabled, requestKey]);

  const retry = useCallback(() => {
    setRequestKey((current) => current + 1);
  }, []);

  useEffect(() => {
    if (!enabled) return undefined;
    const refreshOnFocus = () => {
      if (document.visibilityState === 'visible') retry();
    };
    window.addEventListener('focus', refreshOnFocus);
    return () => window.removeEventListener('focus', refreshOnFocus);
  }, [enabled, retry]);

  return {
    progress,
    loading,
    error,
    retry,
    steps: getOnboardingSteps(progress),
    doneCount: computeDoneCount(progress),
    total: TOTAL_ITEMS,
  };
};

export default useOnboardingProgress;
