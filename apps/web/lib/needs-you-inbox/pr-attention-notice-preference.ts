import { getSessionStorage, setSessionStorage, removeSessionStorage } from "@/lib/local-storage";
export function prAttentionNoticeKey(identity: string, workspaceId: string, noticeClass: string) {
  return `pr-attention-notice:${encodeURIComponent(identity)}:${encodeURIComponent(workspaceId)}:${noticeClass}`;
}
export function isPRAttentionNoticeHidden(key: string) {
  return getSessionStorage<boolean>(key, false) === true;
}
export function setPRAttentionNoticeHidden(key: string, hidden: boolean) {
  if (hidden) setSessionStorage(key, true);
  else removeSessionStorage(key);
}
