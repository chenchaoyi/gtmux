import {NativeModules} from 'react-native';
import {WebPreviewError} from './localhostUrl';

export interface WebPreviewRequest {
  sessionURL: string;
  baseURL: string;
  basePath?: string;
  headers: Record<string, string>;
  url: string;
  title: string;
  lang: string;
  appearance?: 'light' | 'dark';
}

export interface WebPreviewAdapter {
  open(request: WebPreviewRequest): Promise<void>;
}

export const nativeWebPreview: WebPreviewAdapter = {
  async open(request) {
    const module = NativeModules.GtmuxWebPreview;
    if (typeof module?.open !== 'function') throw new WebPreviewError('unsupported');
    await module.open(request);
  },
};
