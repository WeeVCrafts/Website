const fs = require('node:fs');
const path = require('node:path');

const cmakePath = path.join(
  process.cwd(),
  'node_modules',
  'expo-modules-core',
  'android',
  'cmake',
  'worklets.cmake',
);

if (!fs.existsSync(cmakePath)) {
  process.exit(0);
}

const marker = 'WORKLETS_STABLE_API_TARGET';
const source = fs.readFileSync(cmakePath, 'utf8');
if (source.includes(marker)) {
  process.exit(0);
}

const target = 'add_library(\n  expo-modules-worklets\n  SHARED\n  ${worklets_sources}\n)';
const replacement = `${target}\n\ntarget_compile_definitions(\n  expo-modules-worklets\n  PRIVATE\n  "WORKLETS_STABLE_API_TARGET=\\"0.14.0\\""\n)`;

if (!source.includes(target)) {
  throw new Error(`Could not find expo-modules-core worklets target in ${cmakePath}`);
}

fs.writeFileSync(cmakePath, source.replace(target, replacement));
