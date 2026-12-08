import fs from 'node:fs';

const manifestPath = new URL('../package/hv-launcher/plugin.json', import.meta.url);
const manifest = JSON.parse(fs.readFileSync(manifestPath, 'utf8'));
const flags = Array.isArray(manifest.flags) ? manifest.flags.filter((flag) => flag !== 'debug') : [];

if (process.env.HV_LAUNCHER_DECKY_DEBUG === '1') flags.push('debug');
if (flags.length > 0) manifest.flags = flags;
else delete manifest.flags;

fs.writeFileSync(manifestPath, `${JSON.stringify(manifest, null, 2)}\n`);
