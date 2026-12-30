// Names and little pictures for things the engine only knows by an id.
import { num } from './i18n.js';
import { MAC } from './modules.js';

export function itemName(i, t) {
  if (i.name) return i.name;
  if (i.kind) return t.junk.kind(num(i.count), i.kind.toUpperCase());
  if (i.id && i.id.startsWith('bin:')) return t.junk.bin(i.drive || (MAC ? '' : i.id.slice(4)));
  return t.junk[i.id] || i.id;
}
const GL = {
  user_temp: 'temp', win_temp: 'temp', crash: 'crash', crash_sys: 'crash', logs: 'logs', thumbs: 'images', shader: 'shader', update: 'update', delivery: 'update', leftover: 'leftover', updaters: 'update', windows_old: 'disk', inet: 'globe', store: 'store',
  dns: 'dns', trim: 'disk', icons: 'images', component: 'leftover', explorer: 'folder', sfc: 'wrench', sigs: 'shieldok',
  antivirus: 'shieldok', signatures: 'update', threats: 'bug', firewall: 'wall', uac: 'user', smartscreen: 'eye', reboot: 'power', updates: 'update', disk: 'heart', space: 'disk',
  gatekeeper: 'shieldok', sip: 'eye', filevault: 'user', firmware: 'update',
};
const BY = { browser: 'globe', apps: 'app', dev: 'code', bins: 'trash', tasks: 'bolt' };
export const itemGlyph = (i, group) => (i.id && /^tmp(in)?:/.test(i.id) ? 'temp' : group === 'tasks' && i.id === 'store' ? 'store' : GL[i.id]) || BY[group] || 'doc';
