// Limit the original workspace script's static /tmp screenshot paths to this run.
const fs = require('node:fs/promises');
const path = require('node:path');
const write = fs.writeFile;
fs.writeFile = (name, ...args) => write(
  typeof name === 'string' && /^\/tmp\/(training-ui|mobile-pane|training-v2|kline|workticket)-[\w-]+\.png$/.test(name)
    ? path.join(__dirname, 'screens', path.basename(name)) : name, ...args
);
