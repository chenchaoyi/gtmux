import type {Asset} from 'react-native-image-picker';

// Leave space for multipart headers inside the server's 30 MiB request limit.
const maxVideoBytes = 30_000_000;
const videoTypes = new Map([
  ['mp4', 'video/mp4'], ['mov', 'video/quicktime'], ['m4v', 'video/x-m4v'],
  ['webm', 'video/webm'], ['3gp', 'video/3gpp'], ['mkv', 'video/x-matroska'],
]);

type Clip = {uri: string; name: string; type: string};

export function libraryVideo(assets?: Asset[]): Clip | 'unreadable' | 'too-large' {
  const asset = assets?.length === 1 ? assets[0] : undefined;
  if (!asset) return 'unreadable';
  // Large iOS clips return a size only, before making a local copy.
  const uri = asset.uri;
  const size = asset.fileSize;
  if (size != null) {
    if (!Number.isSafeInteger(size) || size <= 0) return 'unreadable';
    if (size > maxVideoBytes) return 'too-large';
  }
  if (!uri || !/^(file|content):\/\/[^\r\n]+$/i.test(uri)) return 'unreadable';

  // Android may supply only a content identifier. Never use a query string
  // or provider path as a multipart filename.
  const base = (asset.fileName?.trim() || uri).split(/[?#]/)[0].split(/[\\/]/).pop() ?? '';
  const name = base.replace(/["\r\n]/g, '_').trim();
  const extension = /\.([a-z0-9]+)$/i.exec(name)?.[1].toLowerCase();
  const mime = asset.type?.trim().toLowerCase();
  const type = !mime || mime === 'application/octet-stream' || mime === 'video/*'
    ? videoTypes.get(extension ?? '')
    : mime;
  if (!type || !/^video\/[a-z0-9.+-]+$/.test(type)) return 'unreadable';
  if (extension && videoTypes.has(extension)) return {uri, type, name};
  const suffix = [...videoTypes].find(([, value]) => value === type)?.[0];
  return {uri, type, name: suffix ? 'video.' + suffix : 'video'};
}
