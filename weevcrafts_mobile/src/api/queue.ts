export function inventoryPreview(available: number, text: string) {
  const delta = /^[-+]?\d+$/.test(text.trim()) ? Number(text) : NaN;
  if (!Number.isSafeInteger(delta) || !delta || Math.abs(delta) > 100000 ||
      !Number.isSafeInteger(available + delta) || available + delta < 0) return null;
  return { delta, after: available + delta };
}

export function caseAge(created?: string, now = Date.now()) {
  if (!created) return null;
  const minutes = Math.floor((now - Date.parse(created)) / 60000);
  if (!Number.isFinite(minutes) || minutes < 0 || created.startsWith('0001-')) return null;
  if (minutes < 60) return minutes + ' min';
  if (minutes < 1440) return Math.floor(minutes / 60) + ' h';
  return Math.floor(minutes / 1440) + ' d';
}

export function indiaDate(now = Date.now()) {
  return new Date(now + 330 * 60000).toISOString().slice(0, 10);
}
