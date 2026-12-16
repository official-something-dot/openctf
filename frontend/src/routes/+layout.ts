import * as api from "#library/api/api.js";
import type { LayoutLoad } from "./$types";

export const ssr = false;

export const load: LayoutLoad = async () => {
  const settings = api.settings().catch(() => null);
  try {
    const user = await api.me();
    return { user, signedOutBy: null, settings: await settings };
  } catch (error) {
    if (!(error instanceof api.ApiError) || (error.status !== 401 && error.status !== 403)) throw error;
    const signedOutBy = error.status === 403 || api.session.expired ? String(error.status) : null;
    return { user: null, signedOutBy, settings: await settings };
  }
};
