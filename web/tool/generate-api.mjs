import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, readFileSync, renameSync, rmSync } from 'node:fs';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const IMAGE =
  'openapitools/openapi-generator-cli:v7.28.0@sha256:249e571fca62e542534772bbc20a9f9f76bccedd3632c865a9c12a0450cbfb30';

const web = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const contracts = resolve(web, '..', 'contracts');
const generated = join(web, 'src', 'generated');
const target = join(generated, 'api');
const staging = join(web, 'node_modules', '.cache', 'api-client');

function angularVersion() {
  const installed = join(web, 'node_modules', '@angular', 'core', 'package.json');
  if (existsSync(installed)) {
    return JSON.parse(readFileSync(installed, 'utf8')).version;
  }
  const declared = JSON.parse(readFileSync(join(web, 'package.json'), 'utf8'));
  return declared.dependencies['@angular/core'].replace(/^[^\d]*/, '');
}

if (!existsSync(join(contracts, 'openapi.yaml'))) {
  console.error(`Contract not found: ${join(contracts, 'openapi.yaml')}`);
  process.exit(1);
}

rmSync(staging, { recursive: true, force: true });
mkdirSync(staging, { recursive: true });

const user =
  typeof process.getuid === 'function' ? ['--user', `${process.getuid()}:${process.getgid()}`] : [];
const result = spawnSync(
  'docker',
  [
    'run',
    '--rm',
    '--network',
    'none',
    ...user,
    '-v',
    `${contracts}:/contracts:ro`,
    '-v',
    `${staging}:/out`,
    IMAGE,
    'generate',
    '-i',
    '/contracts/openapi.yaml',
    '-g',
    'typescript-angular',
    '-o',
    '/out',
    `--additional-properties=ngVersion=${angularVersion()}`,
  ],
  { stdio: ['ignore', 'pipe', 'inherit'], encoding: 'utf8' },
);

for (const line of (result.stdout ?? '').split('\n')) {
  if (/\b(WARN|ERROR)\b/.test(line)) {
    console.warn(line);
  }
}

if (result.error || result.status !== 0) {
  rmSync(staging, { recursive: true, force: true });
  const reason = result.error ? result.error.message : `exit code ${result.status}`;
  console.error(
    `API client generation failed (${reason}): Docker unavailable or contract rejected by the generator (see above). The previous client was kept.`,
  );
  process.exit(1);
}

mkdirSync(generated, { recursive: true });
rmSync(target, { recursive: true, force: true });
renameSync(staging, target);
console.log(`API client generated in ${target}`);
