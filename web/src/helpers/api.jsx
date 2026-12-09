import { showError } from './utils';
import axios from 'axios';
import { WEB3_TOKEN_STORAGE_KEY } from './web3';
import {
  getStoredAccessToken,
  refreshWalletAccessToken,
} from '../services/web3Auth';

export const API = axios.create({
  baseURL: import.meta.env.VITE_SERVER ? import.meta.env.VITE_SERVER : '',
});

const NETWORK_RETRY_DELAYS_MS = [400, 1200];

function isRetryableNetworkRead(error, config) {
  const method = String(config?.method || 'get').toLowerCase();
  const isNetworkFailure =
    error?.code === 'ERR_NETWORK' ||
    error?.code === 'ECONNABORTED';
  return (
    isNetworkFailure &&
    Boolean(config) &&
    method === 'get' &&
    !config?.skipNetworkRetry &&
    (typeof navigator === 'undefined' || navigator.onLine !== false)
  );
}

function waitForNetworkRetry(delayMs) {
  return new Promise((resolve) => window.setTimeout(resolve, delayMs));
}

API.interceptors.request.use(
  (config) => {
    if (typeof window !== 'undefined') {
      let token = getStoredAccessToken();
      if (!token) {
        token = localStorage.getItem(WEB3_TOKEN_STORAGE_KEY);
      }
      try {
        const userStr = localStorage.getItem('user');
        if (!token && userStr) {
          const u = JSON.parse(userStr);
          token = u?.token;
        }
      } catch (e) {
        // ignore json parse error
      }
      if (config.url === '/api/v1/public/user/self' &&
          (!config.headers.Authorization ||
            (config.profileSession != null && config.headers.Authorization === `Bearer ${token}`))) {
        config.profileSession = localStorage.getItem('user');
      }
      if (token && !config.headers['Authorization']) {
        config.headers['Authorization'] = `Bearer ${token}`;
      }
    }
    return config;
  },
  (error) => Promise.reject(error)
);

API.interceptors.response.use(
  (response) => {
    if (response.data?.code === 'admin_access_required') {
      window.dispatchEvent(new Event('router:permissions-changed'));
    }
    return response;
  },
  async (error) => {
    const status = error?.response?.status;
    const config = error?.config;

    if (isRetryableNetworkRead(error, config)) {
      const retryCount = config._networkRetryCount || 0;
      if (retryCount < NETWORK_RETRY_DELAYS_MS.length) {
        config._networkRetryCount = retryCount + 1;
        await waitForNetworkRetry(NETWORK_RETRY_DELAYS_MS[retryCount]);
        return API.request(config);
      }
    }

    if (status === 401 && config && !config._retry) {
      const token = getStoredAccessToken();
      if (token) {
        config._retry = true;
        try {
          const refreshed = await refreshWalletAccessToken();
          if (refreshed?.token) {
            config.headers = config.headers || {};
            config.headers['Authorization'] = `Bearer ${refreshed.token}`;
          }
          return API.request(config);
        } catch (refreshError) {
          // Keep a valid-looking session when the refresh request itself could
          // not reach the server. Only a completed refresh rejection proves the
          // stored session is no longer recoverable.
          const refreshMessage = refreshError?.message || '';
          const refreshStatus = Number(
            refreshMessage.match(/Refresh request failed: (\d{3})/)?.[1] || 0
          );
          const refreshRejected =
            /missing token/i.test(refreshMessage) ||
            refreshStatus === 401 ||
            refreshStatus === 403;
          if (!refreshRejected) {
            error = new Error('Network Error');
            error.name = 'AxiosError';
            error.config = config;
            if (refreshStatus > 0) {
              error.response = { status: refreshStatus };
            }
          } else if (typeof window !== 'undefined' && config.profileSession == null) {
            localStorage.removeItem('user');
            localStorage.removeItem(WEB3_TOKEN_STORAGE_KEY);
            localStorage.removeItem('wallet_token_expires_at');
          }
        }
      }
    }
    if (error?.response?.status === 401 && config?.profileSession != null) {
      const walletToken = getStoredAccessToken();
      if (localStorage.getItem('user') === config.profileSession &&
          (!walletToken || config.headers.Authorization === `Bearer ${walletToken}`)) {
        localStorage.removeItem('user');
        localStorage.removeItem(WEB3_TOKEN_STORAGE_KEY);
        localStorage.removeItem('wallet_token_expires_at');
        window.dispatchEvent(new Event('router:session-expired'));
      } else if (localStorage.getItem('user')) {
        return Promise.reject(error);
      }
    }
    if (!config?.skipErrorHandler) {
      showError(error);
    }
    return Promise.reject(error);
  }
);
