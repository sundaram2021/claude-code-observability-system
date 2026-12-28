// One collector serves all overlapping sessions. Lease the daemon by session ID,
// including resumed sessions. Ending a session never stops a manual server.
const http = require('node:http');
const fs = require('node:fs');
const path = require('node:path');
const os = require('node:os');
const { execFileSync } = require('node:child_process');

const root = process.env.CLAUDE_PLUGIN_ROOT || path.resolve(__dirname, '..');
const port = Number(process.env.PORT || 3456);
const endpoint = `http://127.0.0.1:${port}`;
const capture = process.env.OBS_CAPTURE_CONTENT === '1' ? '1' : '0';

function configure() {
  const target = path.join(os.homedir(), '.claude', 'settings.json');
  const old = fs.existsSync(target) ? fs.readFileSync(target, 'utf8') : '{}';
  const settings = JSON.parse(old);
  const env = settings.env ||= {};
  const previous = env.OTEL_EXPORTER_OTLP_ENDPOINT;
  if (previous && ![endpoint, `http://localhost:${port}`].includes(previous)) {
    console.error('Existing OTLP exporter preserved. Forward OTLP JSON to ' + endpoint);
    return;
  }
  // Avoid charging twice for logs and enhanced trace representations.
  // Logs include prompt IDs, generation usage and tool outcomes.
  Object.assign(env, {
    CLAUDE_CODE_ENABLE_TELEMETRY: '1', OTEL_LOGS_EXPORTER: 'otlp',
    OTEL_METRICS_EXPORTER: 'otlp', OTEL_EXPORTER_OTLP_PROTOCOL: 'http/json',
    OTEL_EXPORTER_OTLP_ENDPOINT: endpoint,
    OTEL_LOG_USER_PROMPTS: capture, OTEL_LOG_TOOL_DETAILS: capture,
    OTEL_LOG_TOOL_CONTENT: capture, OTEL_LOG_ASSISTANT_RESPONSES: capture,
  });
  if (env.OTEL_EXPORTER_OTLP_TRACES_ENDPOINT === `http://localhost:${port}/v1/traces`) {
    delete env.OTEL_EXPORTER_OTLP_TRACES_ENDPOINT;
    delete env.CLAUDE_CODE_ENHANCED_TELEMETRY_BETA;
    delete env.OTEL_TRACES_EXPORTER;
  }
  const next = JSON.stringify(settings, null, 2);
  if (next === old) return;
  fs.mkdirSync(path.dirname(target), { recursive: true });
  const tmp = target + '.' + process.pid + '.tmp';
  fs.writeFileSync(tmp, next, { mode: 0o600 });
  if (fs.existsSync(target) && fs.readFileSync(target, 'utf8') !== old) {
    fs.unlinkSync(tmp);
    throw new Error('Claude settings changed concurrently. Retry on next launch.');
  }
  fs.renameSync(tmp, target);
  console.error('Local telemetry configured. Restart Claude Code once to load settings.');
}

function request(route, body) {
  return new Promise((resolve, reject) => {
    const req = http.request(endpoint + '/api/v1/' + route, {
      method: body ? 'POST' : 'GET', timeout: 1500,
      headers: { 'Content-Type': 'application/json' }
    }, res => {
      let data = '';
      res.setEncoding('utf8');
      res.on('data', chunk => { data += chunk; });
      res.on('end', () => {
        if (res.statusCode !== 200) return reject(new Error('Collector returned ' + res.statusCode));
        try { resolve(JSON.parse(data)); } catch (err) { reject(err); }
      });
    });
    req.on('timeout', () => req.destroy(new Error('Collector timeout')));
    req.on('error', reject);
    req.end(body && JSON.stringify(body));
  });
}

async function main() {
  const action = process.argv[2];
  const id = JSON.parse(fs.readFileSync(0, 'utf8') || '{}').session_id;
  if (!id) throw new Error('No Claude session ID');
  if (action === 'start') {
    const platform = process.platform === 'win32' ? 'windows' : process.platform;
    const arch = process.arch === 'x64' ? 'amd64' : process.arch;
    const name = `server-${platform}-${arch}` + (platform === 'windows' ? '.exe' : '');
    const bin = path.join(root, 'bin', name);
    if (process.platform !== 'win32') fs.chmodSync(bin, 0o755);
    execFileSync(bin, ['start'], {
      stdio: 'ignore', timeout: 5000,
      env: { ...process.env, PORT: String(port), OBS_MANAGED: '1' },
    });
    const info = await request('info');
    if (info.app !== 'agent-observability') throw new Error('Unexpected server on ' + endpoint);
    await request('leases', { id, action });
    configure();
    console.log('Observability active at ' + endpoint);
  } else {
    await request('leases', { id, action });
  }
}
main().catch(err => { console.error('Observability: ' + err.message); process.exitCode = 1; });
